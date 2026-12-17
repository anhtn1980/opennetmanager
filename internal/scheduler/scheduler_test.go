package scheduler

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
)

func TestKinds(t *testing.T) {
	if len(Kinds) != 12 {
		t.Fatalf("%d kinds, want the 12 of SPEC-001 §4.5", len(Kinds))
	}
	if !KindDiscoveryScope.Valid() || Kind("discovery").Valid() {
		t.Error("Valid does not match the list")
	}
	for _, s := range []Status{StatusSucceeded, StatusFailed, StatusCancelled, StatusTimedOut} {
		if !s.Final() {
			t.Errorf("%s is final", s)
		}
	}
	if StatusQueued.Final() || StatusRunning.Final() {
		t.Error("queued and running are not final")
	}
}

func TestCheckParams(t *testing.T) {
	word := strings.Join([]string{"Amber", "Kestrel", "Orchard", "41"}, "-")
	ok := []string{
		`{}`,
		`{"credential_id":"` + uuid.NewString() + `","credential_ids":["` + uuid.NewString() + `"]}`,
		`{"targets":["10.0.0.0/24"],"rate":50,"nested":{"use_tls":true}}`,
		`{"password_change":null,"secret_ok":false}`,
	}
	for _, p := range ok {
		if err := CheckParams(json.RawMessage(p)); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	secret := []string{
		`{"password":"` + word + `"}`,
		`{"snmp":{"community":"` + word + `"}}`,
		`{"hosts":[{"auth_key":"` + word + `"}]}`,
		`{"url":"https://admin:` + word + `@example.net/"}`,
		`{"note":"token=` + word + `"}`,
		`{"command":"snmpwalk -v2c -c ` + word + ` 10.0.0.1"}`,
		`{"command":"snmpget -v3 -u ops -A` + word + ` 10.0.0.1"}`,
		`{"lines":["snmp-server community ` + word + ` RO"]}`,
		`{"lines":["enable secret 5 ` + word + `"]}`,
		`{"lines":["username ops privilege 15 password 7 ` + word + `"]}`,
	}
	for _, p := range secret {
		if err := CheckParams(json.RawMessage(p)); !errors.Is(err, ErrSecretInParams) {
			t.Errorf("%s: got %v, want ErrSecretInParams", p, err)
		}
	}
	for _, p := range []string{`[]`, `"x"`, `{`, `{} {}`} {
		if err := CheckParams(json.RawMessage(p)); err == nil || errors.Is(err, ErrSecretInParams) {
			t.Errorf("%s: got %v, want a format error", p, err)
		}
	}
	deep := strings.Repeat(`{"a":`, 40) + `1` + strings.Repeat(`}`, 40)
	if err := CheckParams(json.RawMessage(deep)); !errors.Is(err, ErrSecretInParams) {
		t.Errorf("very deep parameters: got %v, want refused", err)
	}
}

func TestNormalize(t *testing.T) {
	site, coll := uuid.New(), uuid.New()
	r, err := NewRun{SiteID: site, CollectorID: coll, Kind: KindDiscoveryScope}.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if r.Priority != DefaultPriority || r.MaxAttempts != DefaultMaxAttempts || string(r.Params) != `{}` || r.CorrelationID == "" {
		t.Errorf("defaults not applied: %+v", r)
	}
	bad := []NewRun{
		{CollectorID: coll, Kind: KindDiscoveryScope},
		{SiteID: site, CollectorID: coll, Kind: "nope"},
		{SiteID: site, CollectorID: coll, Kind: KindDiscoveryScope, MaxAttempts: -1},
		{SiteID: site, CollectorID: coll, Kind: KindDiscoveryScope, Params: json.RawMessage(`{"secret":"x1"}`)},
	}
	for i, b := range bad {
		if _, err := b.Normalize(); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
}

func TestErrorText(t *testing.T) {
	word := strings.Join([]string{"Amber", "Kestrel", "Orchard", "41"}, "-")
	got := ErrorText("dial failed: password=" + word)
	if strings.Contains(got, word) {
		t.Errorf("not redacted: %q", got)
	}
	for _, in := range []string{
		"snmpwalk -v2c -c " + word + " 10.0.0.1: timeout",
		"snmpbulkwalk -v3 -l authPriv -u ops -a SHA -A " + word + " -x AES -X " + word + " 10.0.0.1",
		"rejected line: snmp-server community " + word + " RO",
		"rejected line: enable secret 5 " + word,
		"rejected line: snmp-server user ops g1 v3 auth sha " + word + " priv aes 128 " + word,
	} {
		if got := ErrorText(in); strings.Contains(got, word) || !strings.Contains(got, "[REDACTED]") {
			t.Errorf("CLI credential kept: %q", got)
		}
	}
	if got := ErrorText("snmp-server community [REDACTED] RO"); got != "snmp-server community [REDACTED] RO" {
		t.Errorf("placeholder changed: %q", got)
	}
	if got := ErrorText("snmpwalk 10.0.0.1: timeout after 3 retries"); got != "snmpwalk 10.0.0.1: timeout after 3 retries" {
		t.Errorf("plain error changed: %q", got)
	}
	long := strings.Repeat("é", 5000)
	got = ErrorText(long)
	if n := utf8.RuneCountInString(got); n != MaxErrorLength || !utf8.ValidString(got) {
		t.Errorf("cut to %d characters (valid %t), want %d", n, utf8.ValidString(got), MaxErrorLength)
	}
	if got := ErrorText("short"); got != "short" {
		t.Errorf("short text changed: %q", got)
	}
	if got := ErrorText("bad \xff byte"); !utf8.ValidString(got) {
		t.Errorf("invalid UTF-8 kept: %q", got)
	}
}
