package store

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// SEC-004, SEC-006: no log line made from a value of the store shows a hash.
func TestSecretTypesAreRedacted(t *testing.T) {
	d := Hash("canary-secret")
	h := PasswordHash("$argon2id$v=19$m=65536,t=3,p=1$canarysalt$canaryhash")
	values := []any{
		d, &d, h, &h,
		NewSession{IDHash: d},
		Session{IDHash: d},
		SessionPosition{IDHash: d},
		NewToken{Hash: d},
		NewUser{PasswordHash: h},
		Credentials{PasswordHash: h},
	}
	forms := []string{
		hex.EncodeToString(d[:]), strings.ToUpper(hex.EncodeToString(d[:])),
		base64.StdEncoding.EncodeToString(d[:]), base64.RawURLEncoding.EncodeToString(d[:]),
		strings.Trim(fmt.Sprintf("%d", d[:4]), "[]"),
		"canary", hex.EncodeToString([]byte("canary")),
	}
	var out bytes.Buffer
	for _, v := range values {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%x", "%q", "%d"} {
			fmt.Fprintf(&out, verb+"\n", v)
		}
		slog.New(slog.NewTextHandler(&out, nil)).Info("value", "v", v)
		slog.New(slog.NewJSONHandler(&out, nil)).Info("value", "v", v)
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(data)
	}
	for _, form := range forms {
		if i := strings.Index(out.String(), form); i >= 0 {
			t.Errorf("output shows %q near %q", form, out.String()[max(0, i-80):i])
		}
	}
	if !strings.Contains(out.String(), redacted) {
		t.Error("nothing was printed as redacted")
	}
}

func TestDigest(t *testing.T) {
	d := Hash("abc")
	// FIPS 180-2 test vector.
	if got := hex.EncodeToString(d[:]); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("digest = %s", got)
	}
	got, err := DigestFromBytes(d[:])
	if err != nil || got != d {
		t.Errorf("round trip: %v", err)
	}
	var invalid *ValidationError
	for _, b := range [][]byte{nil, d[:31], append(d[:], 0)} {
		if _, err := DigestFromBytes(b); !errors.As(err, &invalid) {
			t.Errorf("%d bytes: error = %v", len(b), err)
		}
	}
	if err := (Digest{}).check("id_hash"); !errors.As(err, &invalid) {
		t.Errorf("zero digest: error = %v", err)
	}
}

// A password passed where its hash belongs is refused.
func TestPasswordHashCheck(t *testing.T) {
	var invalid *ValidationError
	for _, bad := range []PasswordHash{"", "correct horse battery", "$2a$10$abcdefghijklmnopqrstuv", "$argon2i$v=19$x"} {
		err := bad.check()
		if !errors.As(err, &invalid) {
			t.Errorf("accepted: error = %v", err)
		} else if bad != "" && strings.Contains(err.Error(), string(bad)) {
			t.Errorf("the error repeats the value: %v", err)
		}
	}
	if err := PasswordHash("$argon2id$v=19$m=65536,t=3,p=1$c2FsdA$aGFzaA").check(); err != nil {
		t.Error(err)
	}
}

// PostgreSQL quotes rows and keys in the detail of an error.
func TestTranslateDropsDetail(t *testing.T) {
	pg := &pgconn.PgError{Code: "23505", ConstraintName: "zz_unknown", Message: "canary", Detail: "canary", Where: "canary"}
	for _, err := range []error{translate(pg), translate(fmt.Errorf("wrapped: %w", pg))} {
		var leaked *pgconn.PgError
		if errors.As(err, &leaked) || strings.Contains(err.Error(), "canary") || !strings.Contains(err.Error(), "23505") {
			t.Errorf("error = %v", err)
		}
	}
	pg.ConstraintName = "ux_app_user__username"
	if err := translate(pg); !errors.Is(err, ErrUsernameTaken) {
		t.Errorf("error = %v", err)
	}
	boom := errors.New("boom")
	if err := translate(boom); !errors.Is(err, boom) {
		t.Errorf("error = %v", err)
	}
}

func TestStorableClientValues(t *testing.T) {
	if got := userAgent(""); got != nil {
		t.Errorf("empty = %q", *got)
	}
	long := "a\x00\xff" + strings.Repeat("é", 500)
	got := userAgent(long)
	if got == nil || utf8.RuneCountInString(*got) != MaxUserAgent || !utf8.ValidString(*got) ||
		!strings.HasPrefix(*got, "aé") || strings.ContainsRune(*got, 0) {
		t.Errorf("cleaned user agent is wrong")
	}
	if got := address(netip.Addr{}); got != nil {
		t.Errorf("no address = %v", got)
	}
	if got := address(netip.MustParseAddr("fe80::1%eth0")); got.String() != "fe80::1" {
		t.Errorf("zone kept: %v", got)
	}
	if got := address(netip.MustParseAddr("::ffff:192.0.2.1")); got.String() != "192.0.2.1" {
		t.Errorf("mapped address = %v", got)
	}
}

// A zero time would count nothing as expired. It is refused before any query:
// these calls have no database.
func TestZeroTimeIsRefused(t *testing.T) {
	ctx, q, zero := context.Background(), &Queries{}, time.Time{}
	d := Hash("x")
	calls := map[string]func() error{
		"GetSession":            func() error { _, err := q.GetSession(ctx, d, zero); return err },
		"ListSessions":          func() error { _, err := q.ListSessions(ctx, uuid.Nil, zero, nil, 0); return err },
		"TouchSession":          func() error { _, err := q.TouchSession(ctx, d, zero); return err },
		"MarkStepUp":            func() error { return q.MarkStepUp(ctx, d, zero) },
		"RotateSession":         func() error { return q.RotateSession(ctx, d, Hash("y"), zero) },
		"DeleteExpiredSessions": func() error { _, err := q.DeleteExpiredSessions(ctx, zero); return err },
		"LookupToken":           func() error { _, err := q.LookupToken(ctx, d, zero); return err },
		"ListTokens":            func() error { _, err := q.ListTokens(ctx, TokenQuery{}); return err },
		"MarkTokenUsed":         func() error { _, err := q.MarkTokenUsed(ctx, uuid.Nil, zero, netip.Addr{}); return err },
	}
	for name, call := range calls {
		var invalid *ValidationError
		if err := call(); !errors.As(err, &invalid) || invalid.Field != "now" {
			t.Errorf("%s: error = %v, want a validation error of now", name, err)
		}
	}
}

func TestPageLimit(t *testing.T) {
	for in, want := range map[int]int{-1: DefaultLimit, 0: DefaultLimit, 1: 1, MaxLimit + 1: MaxLimit + 1, 10000: MaxLimit + 1} {
		if got := pageLimit(in); got != want {
			t.Errorf("pageLimit(%d) = %d, want %d", in, got, want)
		}
	}
}
