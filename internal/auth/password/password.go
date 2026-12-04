// Package password hashes and checks user passwords (SPEC-004 SEC-002):
// Argon2id in the PHC string format with the cost parameters stored in every
// hash, plus the password policy and its offline common-password list.
//
// Neither passwords nor stored hashes appear in the errors of this package, and
// it writes no logs.
//
// Passwords are hashed as the bytes received: no Unicode normalisation is
// applied.
//
// Each Hash or Verify call allocates the configured memory (64 MiB by default)
// and nothing here limits how many run at once; callers that accept
// unauthenticated input must bound that (login throttling, SEC-003).
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Params are the Argon2id cost parameters.
type Params struct {
	MemoryKiB   uint32
	Iterations  uint32
	Parallelism uint8
}

// Limits of Params. The minima are the OWASP floor of SEC-002; the maxima stop
// a wrong setting or a damaged stored hash from exhausting the host.
const (
	MinMemoryKiB   = 19 * 1024
	MinIterations  = 2
	MaxMemoryKiB   = 1024 * 1024
	MaxIterations  = 16
	MaxParallelism = 16
)

// DefaultParams returns the SEC-002 defaults: m=64 MiB, t=3, p=1.
func DefaultParams() Params {
	return Params{MemoryKiB: 64 * 1024, Iterations: 3, Parallelism: 1}
}

// Lengths in bytes: those of new hashes, and the range accepted when reading.
const (
	saltLen    = 16
	keyLen     = 32
	minSaltLen = 8
	minKeyLen  = 16
	maxFieldLn = 64
)

var (
	// ErrWeakParams reports cost parameters below the SEC-002 floor.
	ErrWeakParams = errors.New("password: argon2id parameters below the minimum")
	// ErrParamsTooLarge reports cost parameters above the supported maxima.
	ErrParamsTooLarge = errors.New("password: argon2id parameters above the maximum")
	// ErrMismatch reports a password that does not match, or an account
	// without a password.
	ErrMismatch = errors.New("password: password does not match")
	// ErrInvalidHash reports a stored hash that is malformed, of another
	// algorithm or version, or outside the accepted parameters.
	ErrInvalidHash = errors.New("password: invalid password hash")
)

func (p Params) validate() error {
	switch {
	case p.MemoryKiB < MinMemoryKiB || p.Iterations < MinIterations || p.Parallelism < 1:
		return ErrWeakParams
	case p.MemoryKiB > MaxMemoryKiB || p.Iterations > MaxIterations || p.Parallelism > MaxParallelism:
		return ErrParamsTooLarge
	}
	return nil
}

// Hasher creates and verifies password hashes. It is safe for concurrent use.
type Hasher struct {
	params Params
	dummy  hash // stands in for the hash of an account that has none
}

// hash is a decoded PHC string.
type hash struct {
	params    Params
	salt, key []byte
}

// NewHasher returns a Hasher that creates hashes with p. It rejects parameters
// below the floor (ErrWeakParams) or above the maxima (ErrParamsTooLarge).
func NewHasher(p Params) (*Hasher, error) {
	if err := p.validate(); err != nil {
		return nil, fmt.Errorf("%w (m=%d KiB, t=%d, p=%d)", err, p.MemoryKiB, p.Iterations, p.Parallelism)
	}
	return &Hasher{params: p, dummy: hash{params: p, salt: random(saltLen), key: random(keyLen)}}, nil
}

// Hash returns the PHC string of password with a fresh salt. It does not apply
// the policy; call Check first when a password is being set.
func (h *Hasher) Hash(password string) string {
	v := hash{params: h.params, salt: random(saltLen)}
	v.key = derive(password, v.params, v.salt, keyLen)
	return v.encode()
}

// Verify checks password against a stored PHC string, using the parameters in
// that string. It returns nil on a match, ErrMismatch otherwise and
// ErrInvalidHash if the string cannot be used. An empty string (no password
// set) is a mismatch. Whatever the stored value, one key derivation is done, so
// the response time does not single these cases out.
func (h *Hasher) Verify(password, encoded string) error {
	v, err := decode(encoded)
	if err != nil {
		mismatch := h.VerifyUnknown(password)
		if encoded == "" {
			return mismatch
		}
		return err
	}
	return v.compare(password)
}

// VerifyUnknown does the work of verifying a password for a user that does not
// exist, so that timing does not reveal which accounts exist (SEC-003). It
// always returns ErrMismatch. The time equals that of verifying a hash created
// with the current parameters; see NeedsRehash for older ones.
func (h *Hasher) VerifyUnknown(password string) error {
	// The comparison result is discarded: nothing may match the dummy.
	_ = h.dummy.compare(password)
	return ErrMismatch
}

// NeedsRehash reports whether a stored hash differs from what Hash produces
// now (parameters or lengths), or cannot be read. Call it after a successful
// Verify and store a new Hash if true.
func (h *Hasher) NeedsRehash(encoded string) bool {
	v, err := decode(encoded)
	return err != nil || v.params != h.params || len(v.salt) != saltLen || len(v.key) != keyLen
}

func (v hash) compare(password string) error {
	got := derive(password, v.params, v.salt, len(v.key))
	if subtle.ConstantTimeCompare(got, v.key) != 1 {
		return ErrMismatch
	}
	return nil
}

func derive(password string, p Params, salt []byte, n int) []byte {
	return argon2.IDKey([]byte(password), salt, p.Iterations, p.MemoryKiB, p.Parallelism, uint32(n))
}

func random(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails since Go 1.24
	return b
}

var b64 = base64.RawStdEncoding.Strict()

const paramsFormat = "m=%d,t=%d,p=%d"

// encode writes $argon2id$v=19$m=...,t=...,p=...$salt$key.
func (v hash) encode() string {
	return fmt.Sprintf("$argon2id$v=%d$"+paramsFormat+"$%s$%s", argon2.Version,
		v.params.MemoryKiB, v.params.Iterations, v.params.Parallelism,
		b64.EncodeToString(v.salt), b64.EncodeToString(v.key))
}

// decode reads a PHC string in exactly the form encode writes.
func decode(s string) (hash, error) {
	f := strings.Split(s, "$")
	if len(f) != 6 || f[0] != "" || f[1] != "argon2id" || f[2] != "v="+strconv.Itoa(argon2.Version) ||
		strings.ContainsAny(s, "\r\n") { // base64 would skip these
		return hash{}, ErrInvalidHash
	}
	costs := strings.Split(f[3], ",")
	if len(costs) != 3 {
		return hash{}, ErrInvalidHash
	}
	var n [3]uint64
	for i, prefix := range []string{"m=", "t=", "p="} {
		digits, ok := strings.CutPrefix(costs[i], prefix)
		bits := 32
		if prefix == "p=" {
			bits = 8
		}
		var err error
		n[i], err = strconv.ParseUint(digits, 10, bits)
		if !ok || err != nil || strconv.FormatUint(n[i], 10) != digits {
			return hash{}, ErrInvalidHash
		}
	}
	v := hash{params: Params{MemoryKiB: uint32(n[0]), Iterations: uint32(n[1]), Parallelism: uint8(n[2])}}
	var errSalt, errKey error
	v.salt, errSalt = b64.DecodeString(f[4])
	v.key, errKey = b64.DecodeString(f[5])
	if errSalt != nil || errKey != nil || v.params.validate() != nil ||
		len(v.salt) < minSaltLen || len(v.salt) > maxFieldLn ||
		len(v.key) < minKeyLen || len(v.key) > maxFieldLn {
		return hash{}, ErrInvalidHash
	}
	return v, nil
}
