package setup

import (
	"bytes"
	"io/fs"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrations"
)

func TestDigestIsFixedLengthAndNotTheToken(t *testing.T) {
	a, b := digest("first-token-value-123"), digest("other")
	if len(a) != len(b) || !strings.HasPrefix(a, hashPrefix) || strings.Contains(a, "first-token") {
		t.Fatalf("digest %q / %q", a, b)
	}
	if digest("first-token-value-123") != a {
		t.Fatal("digest is not deterministic")
	}
}

func TestNoticeGoesToTheConsoleOnly(t *testing.T) {
	var console bytes.Buffer
	s := &Service{opts: Options{Console: &console}}
	if err := s.notice("TOKEN-VALUE", time.Date(2026, 12, 19, 6, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	out := console.String()
	if !strings.Contains(out, "Setup token: TOKEN-VALUE\n") || strings.Contains(out, "{") {
		t.Fatalf("notice is not a plain console block: %q", out)
	}
	if !strings.Contains(out, "Expires:     2026-12-19T06:00:00Z\n") || !strings.Contains(out, "Restart the server to get a new token") {
		t.Fatalf("notice does not give the expiry and how to renew: %q", out)
	}
}

func TestNewRequiresDependencies(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Fatal("New accepted missing dependencies")
	}
}

// TestNoDefaultCredentials scans every migration: no user is ever created by
// a migration or seed, so no default credentials exist (SEC-007). The
// repository holds no other seed data.
func TestNoDefaultCredentials(t *testing.T) {
	insertUser := regexp.MustCompile(`(?i)insert\s+into\s+(onm\.)?(app_user|user_role|api_token|session)\b`)
	hash := regexp.MustCompile(`(?i)\$argon2|\$2[aby]\$|password_hash\s*=|default.{0,20}password`)
	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("migrations: %v %v", files, err)
	}
	for _, name := range files {
		data, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		if m := insertUser.Find(data); m != nil {
			t.Errorf("%s creates an account: %q", name, m)
		}
		if m := hash.Find(data); m != nil {
			t.Errorf("%s holds a credential: %q", name, m)
		}
	}
}
