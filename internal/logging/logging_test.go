package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/anhtn1980/opennetmanager/internal/logging"
	"github.com/anhtn1980/opennetmanager/test/canary"
)

// lines decodes the buffer, requiring exactly one JSON object per line.
func lines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("not a JSON line: %q: %v", l, err)
		}
		out = append(out, m)
	}
	return out
}

func fullContext() context.Context {
	ctx := logging.WithCorrelationID(context.Background(), "corr-1")
	ctx = logging.WithRequestID(ctx, "req-1")
	return logging.WithComponent(ctx, "api")
}

func TestContextAttributesStayTopLevel(t *testing.T) {
	var buf bytes.Buffer
	log := logging.New(&buf, logging.Options{Component: "default"})
	child := log.With("a", 1).WithGroup("g").With("b", 2)
	child.InfoContext(fullContext(), "grouped", "c", 3)
	child.Info("no context", "c", 4)
	log.Debug("below level")

	got := lines(t, &buf)
	if len(got) != 2 {
		t.Fatalf("got %d lines", len(got))
	}
	for k, want := range map[string]any{"correlation_id": "corr-1", "request_id": "req-1", "component": "api", "a": 1.0, "level": "INFO"} {
		if got[0][k] != want {
			t.Errorf("%s = %v, want %v", k, got[0][k], want)
		}
	}
	if g := got[0]["g"].(map[string]any); g["b"] != 2.0 || g["c"] != 3.0 || len(g) != 2 {
		t.Errorf("group = %v", g)
	}
	if got[1]["component"] != "default" || got[1]["correlation_id"] != nil {
		t.Errorf("without context: %v", got[1])
	}
}

type lazy struct{ v slog.Value }

func (l lazy) LogValue() slog.Value { return l.v }

type account struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

func TestNoSecretLeaks(t *testing.T) {
	c := canary.NewSet()
	var buf bytes.Buffer
	log := logging.New(&buf, logging.Options{Level: slog.LevelDebug})
	ctx := fullContext()
	wrapped := fmt.Errorf("poll: %w", fmt.Errorf("auth failed community=%s", c.Secret("wrapped")))

	log.InfoContext(ctx, "fields",
		"password", c.Secret("password"), "community", c.Secret("community"),
		"authKey", c.Secret("authKey"), "privKey", c.Secret("privKey"),
		"token", c.APIToken(), "secret", []byte(c.Secret("bytes")),
		"Authorization", "Bearer "+c.Secret("bearer"), "cookie", c.Secret("cookie"),
		"setup_token", c.Secret("setup"), "note", c.PrivateKeyPEM(), "value", c.APIToken())
	log.Error("wrapped", "error", wrapped, "joined", errors.Join(wrapped))
	log.Info("password="+c.Secret("message"), "obj", account{"ops", c.Secret("struct")},
		"map", map[string]any{"token": c.Secret("map")})
	log.Info("groups",
		slog.Group("req", slog.String("password", c.Secret("group")), slog.Group("h", "cookie", c.Secret("deep"))),
		slog.Group("authorization", "value", c.Secret("groupname")),
		"lazy", lazy{slog.GroupValue(slog.String("token", c.Secret("lazy")))},
		"lazyString", lazy{slog.StringValue("secret=" + c.Secret("lazystring"))})
	log.With("password", c.Secret("with")).WithGroup("cookie").InfoContext(ctx, "derived", "v", c.Secret("withgroup"))
	// A context value is untrusted too.
	log.InfoContext(logging.WithRequestID(ctx, "token="+c.Secret("ctx")), "ctx")

	c.AssertClean(t, "log", buf.Bytes())
	if got := lines(t, &buf); len(got) != 6 {
		t.Errorf("got %d lines", len(got))
	}
}

func TestLogInjection(t *testing.T) {
	var buf bytes.Buffer
	log := logging.New(&buf, logging.Options{})
	evil := "sw1\r\n{\"level\":\"ERROR\",\"msg\":\"forged\"}\x1b[2J\x1b]0;x\x07\u2028"
	log.Info("device seen", "sysName", evil, evil, "key")

	raw := strings.TrimSuffix(buf.String(), "\n")
	if strings.ContainsAny(raw, "\r\n\x1b\x07\u2028") {
		t.Fatalf("raw control character in %q", raw)
	}
	got := lines(t, &buf)
	if len(got) != 1 || got[0]["msg"] != "device seen" || got[0]["sysName"] != evil || got[0][evil] != "key" {
		t.Errorf("value did not stay inside its string: %v", got)
	}
}

func panicWith(log *slog.Logger, ctx context.Context, v any) (id string) {
	defer func() { id = logging.LogPanic(ctx, log, recover()) }()
	panic(v)
}

func TestLogPanic(t *testing.T) {
	c := canary.NewSet()
	var buf bytes.Buffer
	log := logging.New(&buf, logging.Options{})
	var foreign bytes.Buffer
	plain := slog.New(slog.NewJSONHandler(&foreign, nil))

	ids := []string{
		panicWith(log, context.Background(), "connect: password="+c.Secret("string")),
		panicWith(log, fullContext(), fmt.Errorf("token=%s", c.Secret("error"))),
		panicWith(log, context.Background(), account{"ops", c.Secret("struct")}),
		panicWith(plain, context.Background(), map[string]any{"community": c.Secret("foreign")}),
		panicWith(plain, fullContext(), "secret="+c.Secret("foreign2")),
	}
	c.AssertClean(t, "log", buf.Bytes())
	c.AssertClean(t, "foreign logger", foreign.Bytes())

	got := append(lines(t, &buf), lines(t, &foreign)...)
	if len(got) != len(ids) {
		t.Fatalf("got %d lines", len(got))
	}
	for i, m := range got {
		if ids[i] == "" || m["correlation_id"] != ids[i] {
			t.Errorf("line %d: id %q, logged %v", i, ids[i], m["correlation_id"])
		}
		if s, _ := m["stack"].(string); !strings.Contains(s, "panicWith") || !strings.Contains(s, "logging_test.go:") {
			t.Errorf("line %d: unusable stack %q", i, s)
		}
	}
	if ids[1] != "corr-1" || ids[0] == ids[2] || len(ids[0]) != 32 {
		t.Errorf("ids = %v", ids)
	}
}
