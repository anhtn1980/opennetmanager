// Package settings is the typed registry and service over the onm.setting table
// (SPEC-001 §4.1).
//
// A module registers its keys in one of its own files:
//
//	func init() {
//		settings.Register(settings.Key{
//			Name:     "discovery.example_limit",
//			Schema:   openapi3.NewIntegerSchema().WithMin(1).WithMax(10),
//			Default:  5,
//			Writable: true,
//		})
//	}
//
// Settings never hold secrets; secrets live in the vault.
//
// Get, List and Set are the API view: they do not see Internal keys. Server code
// uses GetSystem, SetSystem, Update and Value, which reach every key.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/getkin/kin-openapi/openapi3"
)

// Key describes one setting.
type Key struct {
	// Name is the dotted key, for example "auth.viewer_export".
	Name string
	// Schema validates every value. It must not be changed after Register.
	Schema *openapi3.Schema
	// Default applies while the table has no row for the key.
	Default any
	// Writable allows Set, the API write path.
	Writable bool
	// Internal hides the key from Get, List and Set.
	Internal bool

	// generate marks a value that New creates once and nothing changes later.
	generate func() any
}

// definition is a registered key with its derived, immutable JSON forms.
type definition struct {
	Key
	schemaJSON  json.RawMessage
	defaultJSON json.RawMessage // nil for generated keys
}

// namePattern and maxName are those of the Setting schema in api/openapi.yaml.
var namePattern = regexp.MustCompile(`^[a-z0-9_]+(\.[a-z0-9_]+)+$`)

const maxName = 128

// Registry holds key definitions. Modules use the default one through Register.
type Registry struct {
	mu   sync.RWMutex
	keys map[string]*definition
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{keys: map[string]*definition{}} }

var defaultRegistry = NewRegistry()

// Register adds a key to the default registry. Call it from init, so that the
// key exists before New. It panics on a programming error, see Registry.Register.
func Register(k Key) { defaultRegistry.Register(k) }

// Register adds a key. It panics if the name is malformed or taken, the schema is
// missing, the default does not satisfy the schema, or an Internal key is
// Writable.
func (r *Registry) Register(k Key) {
	d, err := define(k)
	if err != nil {
		panic(fmt.Sprintf("settings: register %q: %v", k.Name, err))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.keys[k.Name]; ok {
		panic(fmt.Sprintf("settings: register %q: already registered", k.Name))
	}
	r.keys[k.Name] = d
}

func define(k Key) (*definition, error) {
	if len(k.Name) > maxName || !namePattern.MatchString(k.Name) {
		return nil, errors.New("malformed name")
	}
	if k.Schema == nil {
		return nil, errors.New("no schema")
	}
	if k.Internal && k.Writable {
		return nil, errors.New("an internal key cannot be writable")
	}
	schema, err := json.Marshal(k.Schema)
	if err != nil {
		return nil, fmt.Errorf("schema: %w", err)
	}
	d := &definition{Key: k, schemaJSON: schema}
	if k.generate != nil {
		return d, nil
	}
	if d.defaultJSON, err = d.encode(k.Default); err != nil {
		return nil, fmt.Errorf("default: %w", err)
	}
	return d, nil
}

func (r *Registry) lookup(name string) (*definition, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	d, ok := r.keys[name]
	return d, ok
}

// all returns the definitions sorted by name.
func (r *Registry) all() []*definition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*definition, 0, len(r.keys))
	for _, d := range r.keys {
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b *definition) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// ErrInvalidValue matches every *ValidationError.
var ErrInvalidValue = errors.New("invalid setting value")

// ValidationError reports a value that does not satisfy the schema of its key.
// It does not repeat the value.
type ValidationError struct {
	Key    string
	Reason string
}

func (e *ValidationError) Error() string { return fmt.Sprintf("setting %s: %s", e.Key, e.Reason) }

// Is makes errors.Is(err, ErrInvalidValue) true.
func (e *ValidationError) Is(target error) bool { return target == ErrInvalidValue }

// encode validates v, a Go value or a json.RawMessage, and returns its
// normalised JSON form.
func (d *definition) encode(v any) (json.RawMessage, error) {
	invalid := func(reason string) error { return &ValidationError{Key: d.Name, Reason: reason} }
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, invalid("not a JSON value")
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil, invalid("not a JSON value")
	}
	if generic == nil {
		return nil, invalid("must not be null")
	}
	if err := d.Schema.VisitJSON(generic); err != nil {
		var se *openapi3.SchemaError
		if errors.As(err, &se) && se.Reason != "" {
			return nil, invalid(se.Reason)
		}
		return nil, invalid("does not match the schema")
	}
	out, err := json.Marshal(generic)
	if err != nil {
		return nil, invalid("not a JSON value")
	}
	return out, nil
}
