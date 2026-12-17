package httpx

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
)

// Field errors are built from the failing keyword and schema only. The texts of
// the validation library quote request values and are never used (SEC-023).

const (
	maxFieldErrors = 50
	maxNameLength  = 64
)

func schemaOptions() []openapi3.SchemaValidationOption {
	// RFC 9562 layout: the stores issue version 7 ids, which the older RFC 4122
	// pattern (versions 1 to 5) rejects.
	uuid := openapi3.NewRegexpFormatValidator(openapi3.FormatOfStringForUUIDOfRFC9562)
	// The library formats the text of every schema error while it builds the
	// error tree, with the schema and the value indented. For a small, deeply
	// nested body that is gigabytes (SEC-018). The texts are never read here, so
	// they are replaced; an empty replacement would restore the default.
	short := func(*openapi3.SchemaError) string { return "schema error" }
	return []openapi3.SchemaValidationOption{
		openapi3.WithStringFormatValidator("uuid", uuid),
		openapi3.SetSchemaErrorMessageCustomizer(short),
	}
}

var pointerEscape = strings.NewReplacer("~", "~0", "/", "~1")

// requestProblem classifies an error of openapi3filter.ValidateRequest. It
// returns nil when the only failure is a missing required If-Match, which is
// answered later with precondition-required.
func requestProblem(err error, op *operation) *Problem {
	var params, body []FieldError
	for _, e := range flatten(err) {
		var re *openapi3filter.RequestError
		switch {
		case !errors.As(e, &re):
			return &Problem{Code: CodeInvalidRequest}
		case re.Parameter != nil:
			p := re.Parameter
			missing := errors.Is(re.Err, openapi3filter.ErrInvalidRequired)
			if missing && op.ifMatch && p.In == openapi3.ParameterInHeader && p.Name == headerIfMatch {
				continue
			}
			code := "type"
			switch {
			case missing:
				code = "required"
			case errors.Is(re.Err, openapi3filter.ErrInvalidEmptyValue):
				code = "empty"
			default:
				if found := schemaFields(re.Err, op); len(found) > 0 {
					code = found[0].Code
				}
			}
			params = append(params, parameterError(p.In, p.Name, code))
		case errors.Is(re.Err, openapi3filter.ErrInvalidRequired):
			return &Problem{Code: CodeInvalidRequest, Detail: "A request body is required."}
		default:
			found := schemaFields(re.Err, op)
			if len(found) == 0 {
				return &Problem{Code: CodeInvalidRequest}
			}
			body = append(body, found...)
		}
	}
	switch {
	case len(params) > 0:
		return &Problem{Code: CodeInvalidRequest, Errors: sortFields(params)}
	case len(body) > 0:
		return &Problem{Code: CodeValidationFailed, Errors: sortFields(body)}
	}
	return nil
}

func flatten(err error) []error {
	many, ok := err.(openapi3.MultiError) //nolint:errorlint // walks the tree level by level
	if !ok {
		return []error{err}
	}
	var out []error
	for _, e := range many {
		out = append(out, flatten(e)...)
	}
	return out
}

// schemaFields turns the schema errors below err into field errors.
func schemaFields(err error, op *operation) []FieldError {
	var out []FieldError
	var walk func(error)
	walk = func(e error) {
		if len(out) >= maxFieldErrors {
			return
		}
		switch e := e.(type) { //nolint:errorlint // walks the tree level by level
		case openapi3.MultiError:
			for _, sub := range e {
				walk(sub)
			}
		case *openapi3.SchemaError:
			// The branches of oneOf and anyOf would only add noise.
			if e.Origin != nil && e.SchemaField != "oneOf" && e.SchemaField != "anyOf" {
				before := len(out)
				walk(e.Origin)
				if len(out) > before {
					return
				}
			}
			out = append(out, leafFields(e, op)...)
		default:
			if u := errors.Unwrap(e); u != nil {
				walk(u)
			}
		}
	}
	walk(err)
	return out
}

func leafFields(e *openapi3.SchemaError, op *operation) []FieldError {
	at := e.JSONPointer()
	object, _ := e.Value.(map[string]any)
	var out []FieldError
	add := func(code, message string, extra ...string) {
		p := pointer(op, append(slices.Clone(at), extra...))
		out = append(out, FieldError{Pointer: p, Code: code, Message: message})
	}
	switch {
	case e.SchemaField == "required" && e.Schema != nil && object != nil:
		// One engine points at the object, the other at the missing member.
		if n := len(at); n > 0 && slices.Contains(e.Schema.Required, at[n-1]) {
			if _, present := object[at[n-1]]; !present {
				at = at[:n-1]
			}
		}
		for _, name := range e.Schema.Required {
			if _, present := object[name]; !present {
				add("required", "is required", name)
			}
		}
	case (e.SchemaField == "properties" || e.SchemaField == "additionalProperties") && e.Schema != nil && object != nil:
		var unknown []string
		for name := range object {
			if e.Schema.Properties[name] == nil {
				unknown = append(unknown, name)
			}
		}
		slices.Sort(unknown)
		for _, name := range unknown[:min(len(unknown), maxFieldErrors)] {
			add("unknown_member", "is not a member of this object", name)
		}
	}
	if len(out) == 0 {
		code := snake(e.SchemaField)
		switch code {
		case "":
			code = "invalid"
		case "nullable":
			code = "type"
		}
		add(code, message(code, e.Schema))
	}
	return out
}

func message(code string, s *openapi3.Schema) string {
	if s != nil {
		if code == "min_length" {
			return "must be at least " + strconv.FormatUint(s.MinLength, 10) + " characters"
		}
		if code == "max_length" && s.MaxLength != nil {
			return "must be at most " + strconv.FormatUint(*s.MaxLength, 10) + " characters"
		}
	}
	switch code {
	case "type":
		return "has the wrong type"
	case "enum":
		return "is not one of the allowed values"
	case "pattern", "format":
		return "does not have the expected form"
	}
	return "does not satisfy the " + code + " rule"
}

// pointer renders an RFC 6901 pointer. For an operation with secrets it stops
// before a segment that is request content: a name the schema does not declare,
// unless it is an index into a declared array.
func pointer(op *operation, segments []string) string {
	var b strings.Builder
	parent := "" // the root of the body
	for _, s := range segments {
		if op.secret && !op.names[s] {
			if _, err := strconv.Atoi(s); err != nil || !op.arrays[parent] {
				break
			}
		}
		parent = s
		b.WriteString("/" + pointerEscape.Replace(truncate(s)))
	}
	return b.String()
}

func parameterError(in, name, code string) FieldError {
	return FieldError{Pointer: "#/" + in + "/" + truncate(name), Code: code}
}

func truncate(s string) string {
	if len(s) > maxNameLength {
		s = strings.ToValidUTF8(s[:maxNameLength], "")
	}
	return s
}

// sortFields orders, de-duplicates and bounds a list of field errors.
func sortFields(f []FieldError) []FieldError {
	slices.SortFunc(f, func(a, b FieldError) int {
		return cmp.Or(cmp.Compare(a.Pointer, b.Pointer), cmp.Compare(a.Code, b.Code))
	})
	f = slices.Compact(f)
	return f[:min(len(f), maxFieldErrors)]
}

// snake turns a schema keyword such as maxLength into max_length.
func snake(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsUpper(r) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
