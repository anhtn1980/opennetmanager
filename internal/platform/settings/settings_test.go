package settings

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/jackc/pgx/v5/pgxpool"
)

// offline returns a service without a database whose cache says that the table
// is empty. Anything that reaches the pool panics.
func offline() *Service {
	r := NewRegistry()
	registerPlatform(r)
	r.Register(Key{Name: "test.fixed", Schema: openapi3.NewBoolSchema(), Default: true})
	s := newService(nil, nil, WithRegistry(r))
	for _, d := range r.all() {
		s.cache[d.Name] = nil
	}
	return s
}

var publicKeys = []string{
	AuthSessionAbsoluteHours, AuthSessionIdleMinutes, AuthViewerExport,
	RetentionAuditMonths, TelemetryUpdateCheck,
}

var internalKeys = []string{InstanceID, SetupCompleted, SetupTokenHash, SetupTokenExpiresAt}

func TestDefaults(t *testing.T) {
	ctx, s := context.Background(), offline()
	want := map[string]string{
		AuthViewerExport: "false", AuthSessionIdleMinutes: "30", AuthSessionAbsoluteHours: "12",
		RetentionAuditMonths: "13", TelemetryUpdateCheck: "false",
		SetupCompleted: "false", SetupTokenHash: `""`,
	}
	for name, value := range want {
		e, err := s.GetSystem(ctx, name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if string(e.Value) != value || string(e.Default) != value || e.UpdatedAt != nil || e.UpdatedBy != nil {
			t.Errorf("%s = %s (default %s, updated %v), want the default %s", name, e.Value, e.Default, e.UpdatedAt, value)
		}
		if !json.Valid(e.Schema) {
			t.Errorf("%s: schema %q is not JSON", name, e.Schema)
		}
	}
	if n, err := Value[int](ctx, s, AuthSessionIdleMinutes); err != nil || n != 30 {
		t.Errorf("Value = %d, %v; want 30", n, err)
	}
	if _, err := s.GetSystem(ctx, InstanceID); err == nil {
		t.Error("a missing instance.id was reported as a value")
	}
}

func TestPlatformKeysInDefaultRegistry(t *testing.T) {
	for _, name := range slices.Concat(publicKeys, internalKeys) {
		d, ok := defaultRegistry.lookup(name)
		if !ok {
			t.Errorf("%s is not registered", name)
			continue
		}
		internal := slices.Contains(internalKeys, name)
		if d.Internal != internal || d.Writable == internal {
			t.Errorf("%s: internal %t, writable %t", name, d.Internal, d.Writable)
		}
	}
}

func TestValidation(t *testing.T) {
	s := offline()
	cases := []struct {
		name  string
		value any
		ok    bool
	}{
		{AuthViewerExport, true, true},
		{AuthViewerExport, "true", false},
		{AuthViewerExport, 1, false},
		{AuthViewerExport, nil, false},
		{AuthViewerExport, json.RawMessage(`{`), false},
		{AuthViewerExport, make(chan int), false},
		{AuthSessionIdleMinutes, 4, false},
		{AuthSessionIdleMinutes, 5, true},
		{AuthSessionIdleMinutes, 120, true},
		{AuthSessionIdleMinutes, 121, false},
		{AuthSessionIdleMinutes, 30.5, false},
		{AuthSessionIdleMinutes, "30", false},
		{AuthSessionAbsoluteHours, 0, false},
		{AuthSessionAbsoluteHours, 1, true},
		{AuthSessionAbsoluteHours, 24, true},
		{AuthSessionAbsoluteHours, 25, false},
		{RetentionAuditMonths, 12, false},
		{RetentionAuditMonths, 13, true},
		{RetentionAuditMonths, 1200, true},
		{RetentionAuditMonths, 1201, false},
		{TelemetryUpdateCheck, "yes", false},
		{InstanceID, "not-a-uuid", false},
		{InstanceID, "0198c000-0000-7000-8000-000000000001", true},
		{SetupTokenHash, strings.Repeat("a", 257), false},
	}
	for _, c := range cases {
		d, _ := s.registry.lookup(c.name)
		_, err := d.encode(c.value)
		if c.ok && err != nil {
			t.Errorf("%s = %v: %v", c.name, c.value, err)
		}
		if !c.ok && !errors.Is(err, ErrInvalidValue) {
			t.Errorf("%s = %v: error = %v, want ErrInvalidValue", c.name, c.value, err)
		}
	}
}

func TestValidationErrorDoesNotRepeatValue(t *testing.T) {
	_, err := offline().Set(context.Background(), nil, AuthViewerExport, "canary-value")
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.Key != AuthViewerExport || strings.Contains(err.Error(), "canary") {
		t.Errorf("error = %v", err)
	}
}

func TestEncodeNormalises(t *testing.T) {
	d, _ := offline().registry.lookup(AuthSessionIdleMinutes)
	got, err := d.encode(json.RawMessage(" 3.0e1 "))
	if err != nil || string(got) != "30" {
		t.Errorf("encode = %s, %v; want 30", got, err)
	}
}

func TestInternalKeysHidden(t *testing.T) {
	ctx, s := context.Background(), offline()
	list, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range list {
		names = append(names, e.Name)
	}
	if want := slices.Concat(publicKeys, []string{"test.fixed"}); !slices.Equal(names, want) {
		t.Errorf("List = %v, want %v", names, want)
	}
	for _, name := range slices.Concat(internalKeys, []string{"no.such_key"}) {
		if _, err := s.Get(ctx, name); !errors.Is(err, ErrUnknownKey) {
			t.Errorf("Get(%s): %v, want ErrUnknownKey", name, err)
		}
		if _, err := s.Set(ctx, nil, name, true); !errors.Is(err, ErrUnknownKey) {
			t.Errorf("Set(%s): %v, want ErrUnknownKey", name, err)
		}
	}
}

func TestReadOnly(t *testing.T) {
	ctx, s := context.Background(), offline()
	if _, err := s.Set(ctx, nil, "test.fixed", false); !errors.Is(err, ErrReadOnly) {
		t.Errorf("Set on a read-only key: %v", err)
	}
	if _, err := s.SetSystem(ctx, nil, InstanceID, "0198c000-0000-7000-8000-000000000001"); !errors.Is(err, ErrReadOnly) {
		t.Errorf("SetSystem on a generated key: %v", err)
	}
}

func TestStoredValueOutsideSchemaIsAnError(t *testing.T) {
	ctx, s := context.Background(), offline()
	s.cache[RetentionAuditMonths] = &row{value: []byte("1")}
	if _, err := s.Get(ctx, RetentionAuditMonths); !errors.Is(err, ErrInvalidValue) {
		t.Errorf("Get: %v, want ErrInvalidValue", err)
	}
}

func TestEntryIsACopy(t *testing.T) {
	ctx, s := context.Background(), offline()
	first, err := s.Get(ctx, AuthViewerExport)
	if err != nil {
		t.Fatal(err)
	}
	first.Default[0], first.Schema[0] = 'x', 'x'
	second, err := s.Get(ctx, AuthViewerExport)
	if err != nil || string(second.Default) != "false" || !json.Valid(second.Schema) {
		t.Errorf("second read = %s, %s, %v", second.Default, second.Schema, err)
	}
}

func TestRegisterPanics(t *testing.T) {
	ok := Key{Name: "test.a", Schema: openapi3.NewBoolSchema(), Default: false}
	r := NewRegistry()
	r.Register(ok)
	bad := map[string]func(*Key){
		"duplicate":         func(k *Key) { k.Name = "test.a" },
		"no dot":            func(k *Key) { k.Name = "test" },
		"upper case":        func(k *Key) { k.Name = "Test.b" },
		"too long":          func(k *Key) { k.Name = "test." + strings.Repeat("a", maxName) },
		"no schema":         func(k *Key) { k.Schema = nil },
		"wrong default":     func(k *Key) { k.Default = 1 },
		"no default":        func(k *Key) { k.Default = nil },
		"writable internal": func(k *Key) { k.Internal, k.Writable = true, true },
	}
	for name, change := range bad {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			k := ok
			k.Name = "test.b"
			change(&k)
			r.Register(k)
		}()
	}
}

func TestAuditSummaryMasksSensitiveKeys(t *testing.T) {
	if got := summary(SetupTokenHash, json.RawMessage(`"canary-hash"`)); strings.Contains(string(got), "canary") {
		t.Errorf("summary = %s", got)
	}
	if got := summary(RetentionAuditMonths, json.RawMessage("24")); string(got) != "24" {
		t.Errorf("summary = %s, want 24", got)
	}
	if got := summary(AuthSessionIdleMinutes, json.RawMessage("45")); string(got) != "45" {
		t.Errorf("summary = %s, want 45", got)
	}
}

func TestNewRequiresPoolAndSink(t *testing.T) {
	if _, err := New(context.Background(), nil, nil); err == nil {
		t.Error("New without pool and sink succeeded")
	}
}

func TestDeploymentDefaults(t *testing.T) {
	ctx := context.Background()
	s := offline()
	original := s.registry
	WithDeploymentDefaults(45, 8, true)(s)
	if err := s.applyDeploymentDefaults(); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		AuthSessionIdleMinutes:   "45",
		AuthSessionAbsoluteHours: "8",
		TelemetryUpdateCheck:     "true",
	}
	for name, value := range want {
		e, err := s.Get(ctx, name)
		if err != nil || string(e.Value) != value || string(e.Default) != value || e.UpdatedAt != nil || e.UpdatedBy != nil {
			t.Fatalf("%s = %+v, %v; want fallback %s", name, e, err, value)
		}
	}
	s.cache[TelemetryUpdateCheck] = &row{value: []byte("false")}
	value, err := Value[bool](ctx, s, TelemetryUpdateCheck)
	if err != nil || value {
		t.Fatalf("stored false = %t, %v", value, err)
	}
	s.cache[TelemetryUpdateCheck] = &row{value: []byte("123")}
	if _, err := Value[bool](ctx, s, TelemetryUpdateCheck); !errors.Is(err, ErrInvalidValue) {
		t.Fatalf("invalid stored value returned %v", err)
	}
	other := newService(nil, nil, WithRegistry(original))
	other.cache[AuthSessionIdleMinutes] = nil
	if value, err := Value[int](ctx, other, AuthSessionIdleMinutes); err != nil || value != 30 {
		t.Fatalf("shared registry idle minutes = %d, %v; want 30", value, err)
	}
	WithDeploymentDefaults(4, 8, true)(other)
	if err := other.applyDeploymentDefaults(); !errors.Is(err, ErrInvalidValue) {
		t.Fatalf("invalid deployment defaults returned %v", err)
	}
}

func TestDeploymentDefaultsReadError(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, "postgres://test@localhost/test")
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()
	s := newService(pool, nil, WithDeploymentDefaults(45, 8, true))
	if err := s.applyDeploymentDefaults(); err != nil {
		t.Fatal(err)
	}
	if value, err := Value[bool](ctx, s, TelemetryUpdateCheck); err == nil || value {
		t.Fatalf("database read failure = %t, %v; want false and an error", value, err)
	}
}
