package httpserver

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anhtn1980/opennetmanager/internal/logging"
)

func TestSecurityHeaders(t *testing.T) {
	s := newServer(t, testOptions(t, &syncBuffer{}))
	big := strings.Repeat("a", int(DefaultBodyLimit)+1)
	for _, c := range []struct {
		method, path, body string
		status             int
		cache              string
	}{
		{"GET", "/health", "", 200, "no-store"},
		{"GET", "/api/v1/devices/7", "", 200, "no-store"},
		{"GET", "/", "", 200, cacheOther},
		{"GET", "/api/v1/nothing", "", 404, "no-store"},
		{"GET", "/assets/gone.js", "", 404, ""},
		{"POST", "/api/v1/echo", big, 413, "no-store"},
		{"GET", "/api/v1/panic", "", 500, "no-store"},
		{"DELETE", "/", "", 405, ""},
		{"OPTIONS", "*", "", 405, ""},
	} {
		w := serve(s, httptest.NewRequest(c.method, c.path, strings.NewReader(c.body)))
		if w.Code != c.status {
			t.Errorf("%s %s: status %d, want %d", c.method, c.path, w.Code, c.status)
		}
		for name, want := range map[string]string{
			"Content-Security-Policy":   "default-src 'self'; frame-ancestors 'none'",
			"X-Content-Type-Options":    "nosniff",
			"Referrer-Policy":           "no-referrer",
			"Cache-Control":             c.cache,
			"Strict-Transport-Security": "", // generated certificate
		} {
			if got := w.Header().Get(name); got != want {
				t.Errorf("%s %s: %s = %q, want %q", c.method, c.path, name, got, want)
			}
		}
		if w.Header().Get(HeaderCorrelationID) == "" {
			t.Errorf("%s %s: no correlation id", c.method, c.path)
		}
	}
}

// countingReader yields size bytes and counts how many were taken.
type countingReader struct{ size, read int }

func (r *countingReader) Read(p []byte) (int, error) {
	n := min(len(p), r.size-r.read)
	if n == 0 {
		return 0, io.EOF
	}
	r.read += n
	return n, nil
}

func TestBodyLimit(t *testing.T) {
	o := testOptions(t, &syncBuffer{})
	o.BodyLimit = func(r *http.Request) int64 {
		if r.URL.Path == "/api/v1/small" {
			return 10
		}
		if r.Header.Get("X-Large") != "" {
			return 4 * DefaultBodyLimit
		}
		return 0
	}
	s := newServer(t, o)
	const huge = 64 << 20
	for _, c := range []struct {
		name, path      string
		size            int
		declared, large bool
		status          int
		maxRead         int
	}{
		{"at the limit", "/api/v1/echo", int(DefaultBodyLimit), true, false, 200, int(DefaultBodyLimit)},
		{"declared too large", "/api/v1/echo", huge, true, false, 413, 0},
		{"unknown length", "/api/v1/echo", huge, false, false, 413, int(DefaultBodyLimit) + 64<<10},
		{"handler writes nothing", "/api/v1/silent", huge, false, false, 413, int(DefaultBodyLimit) + 64<<10},
		{"raised limit", "/api/v1/echo", 2 * int(DefaultBodyLimit), true, true, 200, 2 * int(DefaultBodyLimit)},
		{"lowered limit", "/api/v1/small", 11, true, false, 413, 0},
	} {
		body := &countingReader{size: c.size}
		r := httptest.NewRequest("POST", c.path, body)
		if c.declared {
			r.ContentLength = int64(c.size)
		}
		if c.large {
			r.Header.Set("X-Large", "1")
		}
		w := serve(s, r)
		if w.Code != c.status || body.read > c.maxRead {
			t.Errorf("%s: status %d read %d, want %d and at most %d", c.name, w.Code, body.read, c.status, c.maxRead)
		}
		if c.status == 413 {
			if !strings.Contains(w.Body.String(), CodePayloadTooLarge) {
				t.Errorf("%s: body %q", c.name, w.Body)
			}
			if w.Header().Get("Set-Cookie") != "" {
				t.Errorf("%s: handler headers kept", c.name)
			}
		}
	}
}

// Over a real connection a declared oversize body is refused before it is sent.
func TestBodyLimitOverTLS(t *testing.T) {
	o := testOptions(t, &syncBuffer{})
	s := newServer(t, o)
	start(t, s)
	client := trusting(t, o.DataDir)
	client.Transport.(*http.Transport).ExpectContinueTimeout = client.Timeout
	body := &countingReader{size: 64 << 20}
	req, err := http.NewRequest("POST", "https://"+s.HTTPSAddr().String()+"/api/v1/echo", body)
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = int64(body.size)
	req.Header.Set("Expect", "100-continue")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge || body.read != 0 {
		t.Errorf("status %d, client sent %d bytes", resp.StatusCode, body.read)
	}
}

func TestCorrelationID(t *testing.T) {
	var inContext string
	o := testOptions(t, &syncBuffer{})
	o.API = http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { inContext = logging.CorrelationID(r.Context()) })
	s := newServer(t, o)
	for _, c := range []struct {
		name string
		in   []string
		echo bool
	}{
		{"absent", nil, false},
		{"uuid", []string{"4f1c2d3e-0000-4000-8000-000000000001"}, true},
		{"dots and underscores", []string{"trace.A_1"}, true},
		{"64 characters", []string{strings.Repeat("a", 64)}, true},
		{"65 characters", []string{strings.Repeat("a", 65)}, false},
		{"empty", []string{""}, false},
		{"space", []string{"a b"}, false},
		{"quote", []string{`a"b`}, false},
		{"non-ASCII", []string{"é"}, false},
		{"twice", []string{"one", "two"}, false},
	} {
		r := httptest.NewRequest("GET", "/api/v1/x", nil)
		for _, v := range c.in {
			r.Header.Add(HeaderCorrelationID, v)
		}
		got := serve(s, r).Header().Get(HeaderCorrelationID)
		if got != inContext || !validCorrelationID(got) {
			t.Errorf("%s: header %q, context %q", c.name, got, inContext)
		}
		if echoed := len(c.in) > 0 && got == c.in[0]; echoed != c.echo {
			t.Errorf("%s: echoed = %v (%q)", c.name, echoed, got)
		}
	}
}

func TestPanicRecovery(t *testing.T) {
	logs := &syncBuffer{}
	s := newServer(t, testOptions(t, logs))
	r := httptest.NewRequest("GET", "/api/v1/panic", nil)
	r.Header.Set(HeaderCorrelationID, "panic-1")
	w := serve(s, r)
	if w.Code != 500 || w.Body.String() != `{"type":"urn:onm:problem:internal-error"}` || w.Header().Get("Set-Cookie") != "" {
		t.Errorf("%d %q %v", w.Code, w.Body, w.Header())
	}
	out := logs.String()
	for _, want := range []string{"panic recovered", `"correlation_id":"panic-1"`, `"status":500`, `"route":"/api/v1/panic"`} {
		if !strings.Contains(out, want) {
			t.Errorf("log lacks %s: %s", want, out)
		}
	}
	if strings.Contains(out, "hunter2") {
		t.Errorf("secret logged: %s", out)
	}
}

func TestPanicAfterResponseStartedAborts(t *testing.T) {
	o := testOptions(t, &syncBuffer{})
	s := newServer(t, o)
	start(t, s)
	resp, err := trusting(t, o.DataDir).Get("https://" + s.HTTPSAddr().String() + "/api/v1/panic-late")
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if _, err := io.ReadAll(resp.Body); err == nil {
		t.Error("truncated response looks complete")
	}
}

func TestAccessLog(t *testing.T) {
	for _, c := range []struct {
		method, url, route, status string
	}{
		{"GET", "/api/v1/devices/s3cr3t-id?token=s3cr3t", `"route":"/api/v1/devices/{deviceId}"`, `"status":200`},
		{"GET", "/api/v1/s3cr3t", `"route":"unmatched"`, `"status":404`},
		{"GET", "/devices/s3cr3t?x=s3cr3t", `"route":"ui"`, `"status":200`},
		{"s3cr3t", "/health", `"method":"other"`, `"status":405`},
	} {
		logs := &syncBuffer{}
		s := newServer(t, testOptions(t, logs))
		serve(s, httptest.NewRequest(c.method, c.url, nil))
		out := logs.String()
		for _, want := range []string{`"msg":"http request"`, c.route, c.status, `"duration_ms":`, `"correlation_id":`} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: log lacks %s: %s", c.url, want, out)
			}
		}
		if strings.Contains(out, "s3cr3t") {
			t.Errorf("%s: path or query logged: %s", c.url, out)
		}
	}
	logs := &syncBuffer{}
	o := testOptions(t, logs)
	o.Route = func(*http.Request) string { return "/api/v1/custom/{id}" }
	serve(newServer(t, o), httptest.NewRequest("GET", "/api/v1/custom/1", nil))
	if !strings.Contains(logs.String(), `"route":"/api/v1/custom/{id}"`) {
		t.Errorf("custom route: %s", logs)
	}
}

func TestUI(t *testing.T) {
	s := newServer(t, testOptions(t, &syncBuffer{}))
	index := string(testUI["index.html"].Data)
	for _, c := range []struct {
		path, body, contentType, cache string
		status                         int
	}{
		{"/", index, "text/html; charset=utf-8", cacheOther, 200},
		{"/index.html", index, "text/html; charset=utf-8", cacheOther, 200},
		{"/devices/192.0.2.1", index, "text/html; charset=utf-8", cacheOther, 200},
		{"/assets/app-1a2b.js", "export{}", "text/javascript; charset=utf-8", cacheHashed, 200},
		{"/favicon.svg", "<svg/>", "image/svg+xml", cacheOther, 200},
		{"/.gitkeep", index, "text/html; charset=utf-8", cacheOther, 200},
		{"/../../etc/passwd", index, "text/html; charset=utf-8", cacheOther, 200},
		{"/assets/missing.js", "", "", "", 404},
		{"/assets", index, "text/html; charset=utf-8", cacheOther, 200},
		{"/api", "", "", "", 404},
		{"/api/", "", "", "", 404},
		{"/api/v1/nothing", "", "", "", 404},
		{"//api/v1/nothing", "", "", "", 0},
		{"/api/../index.html", "", "", "", 0},
		{"/x/../api/v1/nothing", "", "", "", 0},
		{"/ready", "", "", "", 404},
	} {
		w := serve(s, httptest.NewRequest("GET", "https://example.net"+c.path, nil))
		if c.status == 0 { // answered by the API mux, possibly with a redirect
			if strings.Contains(w.Body.String(), index) {
				t.Errorf("%s: served index.html", c.path)
			}
			continue
		}
		if w.Code != c.status {
			t.Errorf("%s: status %d, want %d", c.path, w.Code, c.status)
		}
		if c.status != 200 {
			if strings.Contains(w.Body.String(), index) {
				t.Errorf("%s: served index.html", c.path)
			}
			continue
		}
		h := w.Header()
		if w.Body.String() != c.body || h.Get("Content-Type") != c.contentType || h.Get("Cache-Control") != c.cache {
			t.Errorf("%s: %q %q %q", c.path, w.Body, h.Get("Content-Type"), h.Get("Cache-Control"))
		}
	}
}

func TestWithoutAPIOrUI(t *testing.T) {
	o := testOptions(t, &syncBuffer{})
	o.API, o.UI = nil, nil
	s := newServer(t, o)
	for _, p := range []string{"/", "/api/v1/x", "/health"} {
		if w := serve(s, httptest.NewRequest("GET", p, nil)); w.Code != 404 || !strings.Contains(w.Body.String(), CodeNotFound) {
			t.Errorf("%s: %d %q", p, w.Code, w.Body)
		}
	}
}
