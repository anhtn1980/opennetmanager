package httpx

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
)

// Page size bounds of SPEC-005 D9.
const (
	DefaultLimit = 50
	MaxLimit     = 200
)

const (
	cursorVersion   = 1
	cursorMACSize   = 16
	cursorKeySize   = 32
	maxCursorLength = 512 // the Cursor parameter of the contract
)

// ParseLimit reads the limit query parameter. The error is a *Problem.
func ParseLimit(q url.Values) (int, error) {
	values, ok := q["limit"]
	if !ok {
		return DefaultLimit, nil
	}
	if len(values) == 1 {
		if n, err := strconv.Atoi(values[0]); err == nil && n >= 1 && n <= MaxLimit {
			return n, nil
		}
	}
	return 0, &Problem{Code: CodeInvalidRequest, Errors: []FieldError{{
		Pointer: "#/query/limit", Code: "range", Message: "must be an integer from 1 to 200",
	}}}
}

// CursorCodec makes the opaque cursors of list operations. A cursor is a
// version byte, the JSON position and a truncated HMAC-SHA-256. The MAC also
// covers a scope, so a cursor cannot be used with another list or other
// filters. The position is not encrypted: never put secrets in it.
type CursorCodec struct{ key []byte }

// NewCursorCodec uses key, at least 32 random bytes. Cursors stay valid as long
// as the key does.
func NewCursorCodec(key []byte) (*CursorCodec, error) {
	if len(key) < cursorKeySize {
		return nil, errors.New("httpx: the cursor key needs at least 32 bytes")
	}
	return &CursorCodec{key: slices.Clone(key)}, nil
}

// NewRandomCursorCodec uses a key that lives as long as the process; a restart
// invalidates open cursors.
func NewRandomCursorCodec() *CursorCodec {
	key := make([]byte, cursorKeySize)
	_, _ = rand.Read(key) // never fails since Go 1.24
	return &CursorCodec{key: key}
}

// CursorScope identifies a listing: the path and every query parameter except
// limit and cursor.
func CursorScope(r *http.Request) string {
	q := r.URL.Query()
	q.Del("limit")
	q.Del("cursor")
	return r.URL.EscapedPath() + "?" + q.Encode()
}

func (c *CursorCodec) mac(scope string, data []byte) []byte {
	m := hmac.New(sha256.New, c.key)
	m.Write([]byte("onm-cursor\x00"))
	m.Write(binary.BigEndian.AppendUint64(nil, uint64(len(scope))))
	m.Write([]byte(scope))
	m.Write(data)
	return m.Sum(nil)[:cursorMACSize]
}

// Encode makes a cursor for position within scope.
func (c *CursorCodec) Encode(scope string, position any) (string, error) {
	payload, err := json.Marshal(position)
	if err != nil {
		return "", fmt.Errorf("httpx: encode cursor: %w", err)
	}
	data := append([]byte{cursorVersion}, payload...)
	out := base64.RawURLEncoding.EncodeToString(append(data, c.mac(scope, data)...))
	if len(out) > maxCursorLength {
		return "", errors.New("httpx: cursor position is too large")
	}
	return out, nil
}

// Decode checks cursor against scope and fills position. Any failure is an
// invalid-request *Problem.
func (c *CursorCodec) Decode(scope, cursor string, position any) error {
	invalid := &Problem{Code: CodeInvalidRequest, Errors: []FieldError{{
		Pointer: "#/query/cursor", Code: "cursor", Message: "is not a cursor of this listing",
	}}}
	if len(cursor) > maxCursorLength {
		return invalid
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(cursor)
	if err != nil || len(raw) <= 1+cursorMACSize {
		return invalid
	}
	data, sum := raw[:len(raw)-cursorMACSize], raw[len(raw)-cursorMACSize:]
	if data[0] != cursorVersion || !hmac.Equal(sum, c.mac(scope, data)) {
		return invalid
	}
	if err := json.Unmarshal(data[1:], position); err != nil {
		return invalid
	}
	return nil
}
