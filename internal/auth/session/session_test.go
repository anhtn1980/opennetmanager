package session

import (
	"net/http"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/auth/store"
)

func TestIndependentDeadlines(t *testing.T) {
	created := time.Unix(1800000000, 0)
	row := store.Session{CreatedAt: created, LastSeenAt: created.Add(55 * time.Minute), ExpiresAt: created.Add(12 * time.Hour)}
	atAbsolute := created.Add(time.Hour)
	if !active(row, atAbsolute.Add(-time.Second), 2*time.Hour, time.Hour) {
		t.Fatal("fresh session expired before the absolute limit")
	}
	if active(row, atAbsolute, 2*time.Hour, time.Hour) {
		t.Fatal("idle activity extended the absolute limit")
	}
	if active(row, row.LastSeenAt.Add(10*time.Minute), 10*time.Minute, 12*time.Hour) {
		t.Fatal("idle deadline was not enforced")
	}
}

func TestCookieAndStepUp(t *testing.T) {
	c := cookie("test")
	if c.Name != CookieName || c.Path != "/" || !c.Secure || !c.HttpOnly || c.Domain != "" || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("bad cookie attributes: %#v", c)
	}
	if ClearCookie().MaxAge >= 0 {
		t.Fatal("clear cookie does not remove the cookie")
	}

	now := time.Unix(1800000000, 0)
	row := store.Session{StepUpAt: &now}
	if !StepUpValid(row, now.Add(5*time.Minute-time.Second)) || StepUpValid(row, now.Add(5*time.Minute)) || StepUpValid(row, now.Add(-time.Second)) {
		t.Fatal("step-up window boundaries are incorrect")
	}
}
