package app

import (
	"errors"
	"testing"
	"time"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/setup"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
	"github.com/anhtn1980/opennetmanager/internal/auth/password"
	"github.com/anhtn1980/opennetmanager/internal/auth/setup"
	"github.com/anhtn1980/opennetmanager/internal/auth/store"
)

func TestSetupRegistered(t *testing.T) {
	if _, ok := defaults.mounts["setup"]; !ok {
		t.Fatal("the setup handlers are not registered")
	}
	// The token is printed by a background hook, never by a startup check,
	// because startup checks also run for readiness.
	if _, ok := defaults.backgrounds["setup"]; !ok {
		t.Fatal("the setup start hook is not registered")
	}
	if _, ok := defaults.checks["setup"]; ok {
		t.Fatal("setup must not print from a startup check")
	}
}

func TestSetupProblem(t *testing.T) {
	code := func(err error) httpx.Code {
		var p *httpx.Problem
		if !errors.As(err, &p) {
			return ""
		}
		return p.Code
	}
	cases := map[string]struct {
		err  error
		want httpx.Code
	}{
		"completed":    {setup.ErrCompleted, httpx.CodeSetupCompleted},
		"token":        {setup.ErrTokenInvalid, httpx.CodeSetupTokenInvalid},
		"policy":       {&password.PolicyError{Reasons: []password.Reason{password.ReasonContainsUsername}}, httpx.CodePasswordPolicy},
		"invalid":      {&store.ValidationError{Field: "username", Reason: "taken"}, httpx.CodeValidationFailed},
		"audit failed": {errors.Join(setup.ErrTokenInvalid, errors.New("audit down")), ""},
		"other":        {errors.New("boom"), ""},
	}
	for name, c := range cases {
		if got := code(setupProblem(c.err)); got != c.want {
			t.Errorf("%s: code %q, want %q", name, got, c.want)
		}
	}
	var p *httpx.Problem
	if !errors.As(setupProblem(&setup.ThrottledError{RetryAfter: 1500 * time.Millisecond}), &p) ||
		p.Code != httpx.CodeRateLimited || p.Extensions["retry_after_seconds"] != 2 {
		t.Fatalf("throttled problem %+v", p)
	}
}

func TestSiteChanges(t *testing.T) {
	str := func(s string) *string { return &s }
	site := func(name, tz *string) api.SetupRequest {
		return api.SetupRequest{Site: &struct {
			Name     *string `json:"name,omitempty"`
			Timezone *string `json:"timezone,omitempty"`
		}{Name: name, Timezone: tz}}
	}
	if c, err := siteChanges(api.SetupRequest{}); c != nil || err != nil {
		t.Fatalf("no site: %v, %v", c, err)
	}
	if c, err := siteChanges(site(str("Head office"), str("Asia/Ho_Chi_Minh"))); err != nil || *c.Name != "Head office" {
		t.Fatalf("valid site: %v, %v", c, err)
	}
	for _, bad := range []api.SetupRequest{site(str("a\x00b"), nil), site(nil, str("Mars/Olympus")), site(nil, str("Local")), site(nil, str(""))} {
		if _, err := siteChanges(bad); err == nil {
			t.Errorf("accepted %+v", *bad.Site)
		}
	}
}
