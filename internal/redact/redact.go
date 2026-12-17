// Package redact removes secrets from data before it is logged, audited or
// returned in an error (SPEC-004 SEC-044, SPEC-001 §5). It is the single
// redaction layer shared by logging, audit and problem writers.
//
// Two mechanisms apply: key-based (the whole value under a sensitive key is
// replaced) and pattern-based (PEM private keys, onm_ API tokens, Bearer/Basic
// credentials, URL passwords and "key=value" pairs inside free text).
//
// Limitations of the pattern rules; pass structured, keyed data instead:
//   - A bare secret with no key or recognisable shape is not detected, nor is
//     device CLI syntax (snmp-server community x, snmpwalk -c x, enable secret
//     5 x): CLI covers the common forms of that, failing closed. Configuration
//     redaction must not rely on String or CLI.
//   - In text, only the first element of a list or object under a sensitive key
//     is covered, as is only the same line (not a YAML value on the next one).
//   - Tokens in a URL path, or as userinfo without ":", are kept.
//
// Limitations of Redact for values nested in maps, slices and structs: they are
// taken in their JSON form, so a nested slog.LogValuer is not resolved, []byte
// fields become base64 (key rules apply, pattern rules do not), and name/value
// pairs such as {"name":"Authorization","value":"x"} are not recognised.
package redact

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
)

// Placeholder replaces every redacted value.
const Placeholder = "[REDACTED]"

// unserializable replaces values that cannot be inspected; failing closed.
const unserializable = "[UNSERIALIZABLE]"

const maxDepth = 32

var errInvalidJSON = errors.New("redact: input is not a single valid JSON value")

// stems are matched against normalised keys (lower case, no separators). The
// word "pass" is matched separately, see hasPassWord.
var stems = []string{
	"password", "passwd", "passphrase", "community", "authkey", "privkey",
	"authpass", "privpass", "dbpass", "smtppass", "sshpass",
	"privatekey", "presharedkey", "masterkey", "apikey", "hmackey", "signingkey",
	"token", "secret", "authorization", "cookie",
	"onmsession", // the session cookie name
}

// metadata lists normalised key suffixes that contain a stem but only describe
// a secret. Extend with care: every entry is a value that is logged in clear.
var metadata = []string{
	"tokenid", "tokenids", "tokentype", "tokencount", "tokenprefix",
	"tokenexpiresat", "passwordchangedat", "passwordminlength",
	"passwordmaxlength", "secretstatus",
}

var separators = strings.NewReplacer("_", "", "-", "", ".", "", " ", "")

func normalize(key string) string { return separators.Replace(strings.ToLower(key)) }

// words and acronym split a key at separators and camel case: "smtp_pass",
// "SSHPass".
var (
	words   = regexp.MustCompile(`[A-Z]+[a-z0-9]*|[a-z0-9]+`)
	acronym = regexp.MustCompile(`([A-Z]+)([A-Z][a-z])`)
)

// hasPassWord reports whether "pass" is a whole word of key, so that
// "db_pass" matches and "bypass" or "passed" do not.
func hasPassWord(key string) bool {
	for _, w := range words.FindAllString(acronym.ReplaceAllString(key, "${1}_${2}"), -1) {
		if strings.EqualFold(w, "pass") {
			return true
		}
	}
	return false
}

// IsSensitiveKey reports whether the value stored under key must be redacted.
func IsSensitiveKey(key string) bool {
	k := normalize(key)
	if k == "pwd" || k == "psk" || hasPassWord(key) {
		return true
	}
	for _, m := range metadata {
		if strings.HasSuffix(k, m) {
			return false
		}
	}
	for _, s := range stems {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}

// Redact returns a redacted copy of v; v itself is not modified. Strings,
// errors and byte slices come back as strings (JSON byte slices as decoded
// values). Maps, slices, structs and other types come back in their JSON form
// (map[string]any, []any, ...). Booleans and nil are kept even under sensitive
// keys. Values that cannot be serialised are replaced entirely.
func Redact(v any) (out any) {
	defer func() {
		// A panicking Error or MarshalJSON method must not leak or crash.
		if recover() != nil {
			out = unserializable
		}
	}()
	return walk(v, 0)
}

// RedactJSON redacts a single JSON document and returns it re-encoded in
// compact form. Invalid input returns an error and no output.
func RedactJSON(data []byte) ([]byte, error) {
	v, err := decode(data)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(walk(v, 0)); err != nil {
		return nil, errInvalidJSON
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func decode(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, errInvalidJSON
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errInvalidJSON
	}
	return v, nil
}

func walk(v any, depth int) any {
	if depth > maxDepth {
		return unserializable
	}
	switch t := v.(type) {
	case nil, bool, json.Number, int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64, float32, float64:
		return t
	case string:
		return String(t)
	case error:
		return String(t.Error())
	case json.RawMessage:
		return walkBytes(t, depth)
	case []byte:
		return walkBytes(t, depth)
	case map[string]any:
		m := make(map[string]any, len(t))
		for k, val := range t {
			if IsSensitiveKey(k) {
				m[String(k)] = mask(val)
			} else {
				m[String(k)] = walk(val, depth+1)
			}
		}
		return m
	case []any:
		s := make([]any, len(t))
		for i, val := range t {
			s[i] = walk(val, depth+1)
		}
		return s
	default:
		data, err := json.Marshal(t)
		if err != nil {
			return unserializable
		}
		generic, err := decode(data)
		if err != nil {
			return unserializable
		}
		return walk(generic, depth+1)
	}
}

func walkBytes(b []byte, depth int) any {
	if v, err := decode(b); err == nil {
		return walk(v, depth+1)
	}
	return String(string(b))
}

// mask replaces a value found under a sensitive key.
func mask(v any) any {
	switch v.(type) {
	case nil, bool:
		return v
	}
	return Placeholder
}
