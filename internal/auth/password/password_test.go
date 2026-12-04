package password

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/logging"
	"github.com/anhtn1980/opennetmanager/test/canary"
)

// floor is the cheapest accepted setting; tests use it to stay fast.
var floor = Params{MemoryKiB: MinMemoryKiB, Iterations: MinIterations, Parallelism: 1}

func newHasher(t testing.TB, p Params) *Hasher {
	t.Helper()
	h, err := NewHasher(p)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestDefaultParams(t *testing.T) {
	want := Params{MemoryKiB: 65536, Iterations: 3, Parallelism: 1}
	if got := DefaultParams(); got != want {
		t.Fatalf("DefaultParams() = %+v, want %+v", got, want)
	}
	h := newHasher(t, DefaultParams())
	pw := strings.Repeat("k", 5) + "-round-trip"
	s := h.Hash(pw)
	re := regexp.MustCompile(`^\$argon2id\$v=19\$m=65536,t=3,p=1\$[A-Za-z0-9+/]{22}\$[A-Za-z0-9+/]{43}$`)
	if !re.MatchString(s) {
		t.Fatalf("unexpected PHC string form: %s", s)
	}
	if err := h.Verify(pw, s); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if h.NeedsRehash(s) {
		t.Fatal("a fresh hash needs no rehash")
	}
}

func TestPHCRoundTrip(t *testing.T) {
	h := newHasher(t, floor)
	for _, pw := range []string{"", "short", "mật khẩu rất dài 🔑", strings.Repeat("x", 300), "a$b,c=d\x00e"} {
		s := h.Hash(pw)
		if err := h.Verify(pw, s); err != nil {
			t.Errorf("Verify of the hashed value: %v", err)
		}
		if err := h.Verify(pw+"x", s); !errors.Is(err, ErrMismatch) {
			t.Errorf("Verify of another value = %v, want ErrMismatch", err)
		}
		v, err := decode(s)
		if err != nil || v.encode() != s {
			t.Errorf("decode/encode does not round trip: %v", err)
		}
	}
	if first, second := h.Hash("same"), h.Hash("same"); first == second {
		t.Error("two hashes of one password are equal; the salt is not fresh")
	}
}

// The expected key comes from the test program of the Argon2 reference
// implementation (phc-winner-argon2, argon2id, t=2, m=64 MiB, p=1), so hashes
// of other libraries verify.
func TestReferenceVector(t *testing.T) {
	encoded := strings.Join([]string{"", "argon2id", "v=19", "m=65536,t=2,p=1",
		"c29tZXNhbHQ", "CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc"}, "$")
	if err := newHasher(t, floor).Verify("password", encoded); err != nil {
		t.Fatalf("Verify: %v", err)
	}
}

func TestParameterFloor(t *testing.T) {
	cases := []struct {
		name string
		p    Params
		want error
	}{
		{"default", DefaultParams(), nil},
		{"floor", floor, nil},
		{"memory below", Params{MinMemoryKiB - 1, 3, 1}, ErrWeakParams},
		{"iterations below", Params{64 * 1024, 1, 1}, ErrWeakParams},
		{"no parallelism", Params{64 * 1024, 3, 0}, ErrWeakParams},
		{"zero", Params{}, ErrWeakParams},
		{"memory above", Params{MaxMemoryKiB + 1, 3, 1}, ErrParamsTooLarge},
		{"iterations above", Params{64 * 1024, MaxIterations + 1, 1}, ErrParamsTooLarge},
		{"parallelism above", Params{64 * 1024, 3, MaxParallelism + 1}, ErrParamsTooLarge},
	}
	for _, c := range cases {
		h, err := NewHasher(c.p)
		if !errors.Is(err, c.want) || (c.want == nil) != (h != nil) {
			t.Errorf("%s: NewHasher = %v, %v; want error %v", c.name, h != nil, err, c.want)
		}
	}
	if MinMemoryKiB != 19456 || MinIterations != 2 {
		t.Error("the floor differs from SEC-002 (m=19 MiB, t=2)")
	}
}

func TestStoredParamsAndRehash(t *testing.T) {
	old := newHasher(t, floor)
	pw := strings.Repeat("r", 14)
	stored := old.Hash(pw)
	if old.NeedsRehash(stored) {
		t.Error("NeedsRehash with unchanged parameters")
	}
	for _, p := range []Params{
		{MinMemoryKiB + 1024, MinIterations, 1},
		{MinMemoryKiB, MinIterations + 1, 1},
		{MinMemoryKiB, MinIterations, 2},
	} {
		h := newHasher(t, p)
		if err := h.Verify(pw, stored); err != nil {
			t.Errorf("%+v: the stored parameters were not used: %v", p, err)
		}
		if !h.NeedsRehash(stored) {
			t.Errorf("%+v: outdated parameters not reported", p)
		}
		// Parameters stronger or just different from the configured ones too.
		if !old.NeedsRehash(h.Hash(pw)) {
			t.Errorf("%+v: differing parameters not reported", p)
		}
	}
	short := hash{params: floor, salt: random(minSaltLen), key: random(keyLen)}
	if !old.NeedsRehash(short.encode()) {
		t.Error("short salt not reported")
	}
	for _, s := range []string{"", "garbage"} {
		if !old.NeedsRehash(s) {
			t.Errorf("NeedsRehash(%q) = false", s)
		}
	}
}

func TestInvalidStoredHash(t *testing.T) {
	h := newHasher(t, floor)
	pw := strings.Repeat("i", 13)
	good := h.Hash(pw)
	f := strings.Split(good, "$")
	with := func(i int, v string) string {
		c := slices.Clone(f)
		c[i] = v
		return strings.Join(c, "$")
	}
	// A correctly computed hash below the floor must not be accepted either.
	weak := hash{params: Params{8 * 1024, 1, 1}, salt: random(saltLen)}
	weak.key = derive(pw, weak.params, weak.salt, keyLen)
	bad := map[string]string{
		"plain text":        pw,
		"bcrypt-like":       "$2b$12$abcdefghijklmnopqrstuv",
		"argon2i":           with(1, "argon2i"),
		"version":           with(2, "v=16"),
		"below floor":       weak.encode(),
		"huge memory":       with(3, "m=4294967295,t=2,p=1"),
		"huge iterations":   with(3, "m=19456,t=4294967295,p=1"),
		"parallelism range": with(3, "m=19456,t=2,p=256"),
		"overflow":          with(3, "m=99999999999,t=2,p=1"),
		"order":             with(3, "t=2,m=19456,p=1"),
		"extra cost":        with(3, "m=19456,t=2,p=1,x=1"),
		"leading zero":      with(3, "m=019456,t=2,p=1"),
		"sign":              with(3, "m=+19456,t=2,p=1"),
		"empty salt":        with(4, ""),
		"salt alphabet":     with(4, "!!!!!!!!!!!!!!!!"),
		"padding":           good + "=",
		"empty key":         with(5, ""),
		"short key":         with(5, "AAAAAAAAAAA"),
		"long key":          with(5, strings.Repeat("A", 100)),
		"newline":           good + "\n",
		"extra field":       good + "$x",
		"truncated":         strings.Join(f[:5], "$"),
	}
	for name, s := range bad {
		err := h.Verify(pw, s)
		if !errors.Is(err, ErrInvalidHash) {
			t.Errorf("%s: Verify = %v, want ErrInvalidHash", name, err)
		}
		if !h.NeedsRehash(s) {
			t.Errorf("%s: NeedsRehash = false", name)
		}
	}
}

func TestUnknownAccount(t *testing.T) {
	h := newHasher(t, floor)
	if h.dummy.params != floor || len(h.dummy.key) != keyLen || len(h.dummy.salt) != saltLen {
		t.Fatal("the dummy hash does not cost what a real hash costs")
	}
	pw := strings.Repeat("u", 15)
	for name, err := range map[string]error{
		"VerifyUnknown": h.VerifyUnknown(pw),
		"no password":   h.Verify(pw, ""),
		"empty input":   h.Verify("", ""),
	} {
		if !errors.Is(err, ErrMismatch) {
			t.Errorf("%s = %v, want ErrMismatch", name, err)
		}
	}
}

// A coarse guard: skipping the derivation would make these paths thousands of
// times faster than a real verification. The cases take turns and the fastest
// run of each counts, to keep scheduler noise out; the bound is wide because
// the tests share the machine with other packages.
func TestUnknownAccountTiming(t *testing.T) {
	h := newHasher(t, floor)
	stored := h.Hash(strings.Repeat("t", 15))
	cases := []struct {
		name string
		run  func() error
	}{
		{"known user", func() error { return h.Verify("wrong", stored) }},
		{"unknown user", func() error { return h.VerifyUnknown("wrong") }},
		{"no password", func() error { return h.Verify("wrong", "") }},
		{"damaged hash", func() error { return h.Verify("wrong", "garbage") }},
	}
	fastest := make([]time.Duration, len(cases))
	for round := range 7 {
		for i, c := range cases {
			start := time.Now()
			_ = c.run()
			if d := time.Since(start); round == 0 || d < fastest[i] {
				fastest[i] = d
			}
		}
	}
	known := fastest[0]
	for i, c := range cases {
		t.Logf("%s: %v", c.name, fastest[i])
		if fastest[i] < known/4 || fastest[i] > known*4 {
			t.Errorf("%s takes %v, a known user %v", c.name, fastest[i], known)
		}
	}
}

// BenchmarkVerifyDefault measures the hashing part of a login (SPEC-004 §6:
// login at most 500 ms on 4 vCPU).
func BenchmarkVerifyDefault(b *testing.B) {
	h := newHasher(b, DefaultParams())
	pw := strings.Repeat("b", 16)
	stored := h.Hash(pw)
	b.ReportAllocs()
	for b.Loop() {
		if err := h.Verify(pw, stored); err != nil {
			b.Fatal(err)
		}
	}
}

func TestNothingLeaks(t *testing.T) {
	h := newHasher(t, floor)
	secrets := canary.NewSet()
	pw := secrets.Secret("password")
	username := secrets.Secret("username")
	email := secrets.Secret("email-local") + "@example.net"

	stored := h.Hash(pw)
	secrets.Add("stored-hash", stored)
	policy := Check(pw+username+email, Account{Username: username, Email: email})
	var pe *PolicyError
	if !errors.As(policy, &pe) {
		t.Fatalf("Check = %v, want a *PolicyError", policy)
	}
	_, weak := NewHasher(Params{})
	errs := []error{policy, weak, h.Verify(pw, "x"+stored), h.Verify(pw+"x", stored),
		h.Verify(pw, pw), h.VerifyUnknown(pw)}

	var out bytes.Buffer
	log := logging.New(&out, logging.Options{Level: slog.LevelDebug})
	for _, err := range errs {
		if err == nil {
			t.Fatal("expected an error")
		}
		fmt.Fprintf(&out, "%v %+v %#v\n", err, err, err)
		log.Error("check failed", "error", err, "detail", fmt.Sprintf("%+v", err))
	}
	for _, r := range pe.Reasons {
		fmt.Fprintln(&out, r, r.Message())
	}
	fmt.Fprintf(&out, "%v %+v %#v\n", h, *h, h)
	log.Info("hasher", "hasher", h, "params", h.params)
	secrets.AssertClean(t, "formatted output and log", out.Bytes())
}
