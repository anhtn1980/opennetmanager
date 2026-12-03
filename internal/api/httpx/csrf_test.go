package httpx

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// SEC-005: credential × method × header × origin.
func TestCSRFMatrix(t *testing.T) {
	p, _ := newProblems(t)
	credentials := map[string]struct {
		cookie, bearer bool
	}{
		"cookie": {cookie: true}, "bearer": {bearer: true}, "both": {cookie: true, bearer: true}, "none": {},
	}
	headers := map[string][]string{"header": {"1"}, "absent": nil, "zero": {"0"}, "twice": {"1", "1"}}
	origins := map[string]struct {
		origin, site string
		same         bool
	}{
		"origin":            {origin: "https://onm.example.net", same: true},
		"origin port":       {origin: "https://ONM.example.net:443", same: true},
		"fetch site":        {site: "same-origin", same: true},
		"both":              {origin: "https://onm.example.net", site: "same-origin", same: true},
		"neither":           {},
		"foreign":           {origin: "https://evil.example.net"},
		"other port":        {origin: "https://onm.example.net:8443"},
		"http on tls":       {origin: "http://onm.example.net"},
		"null":              {origin: "null"},
		"with path":         {origin: "https://onm.example.net/x"},
		"same-site":         {site: "same-site"},
		"cross-site":        {site: "cross-site"},
		"none":              {site: "none"},
		"foreign but site":  {origin: "https://evil.example.net", site: "same-origin"},
		"origin cross-site": {origin: "https://onm.example.net", site: "cross-site"},
	}
	methods := []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}
	h := p.CSRF(CSRFOptions{})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))

	for cname, c := range credentials {
		for _, method := range methods {
			for hname, values := range headers {
				for oname, o := range origins {
					r := httptest.NewRequest(method, "https://onm.example.net/api/v1/sites", nil)
					r.TLS = &tls.ConnectionState{}
					if c.cookie {
						r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "s"})
					}
					if c.bearer {
						r.Header.Set("Authorization", "Bearer onm_test")
					}
					for _, v := range values {
						r.Header.Add(HeaderCSRF, v)
					}
					if o.origin != "" {
						r.Header.Set("Origin", o.origin)
					}
					if o.site != "" {
						r.Header.Set("Sec-Fetch-Site", o.site)
					}
					safe := method == "GET" || method == "HEAD"
					want := http.StatusNoContent
					if c.cookie && !safe && (hname != "header" || !o.same) {
						want = http.StatusForbidden
					}
					w := httptest.NewRecorder()
					h.ServeHTTP(w, r)
					if w.Code != want {
						t.Errorf("%s: status %d, want %d", fmt.Sprint(cname, " ", method, " ", hname, " ", oname), w.Code, want)
					}
					if w.Code == http.StatusForbidden && method != "HEAD" && decodeProblem(t, w).Code != CodeCSRFCheckFailed {
						t.Errorf("body %s", w.Body)
					}
				}
			}
		}
	}
}

func TestCSRFOptions(t *testing.T) {
	p, _ := newProblems(t)
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	status := func(opts CSRFOptions, target, origin string) int {
		r := httptest.NewRequest("POST", target, nil)
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "s"})
		r.Header.Set(HeaderCSRF, "1")
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		p.CSRF(opts)(ok).ServeHTTP(w, r)
		return w.Code
	}
	proxied := CSRFOptions{Origins: []string{"https://public.example.net"}}
	if got := status(proxied, "http://backend:8080/x", "https://public.example.net"); got != 204 {
		t.Errorf("configured origin: %d", got)
	}
	// A proxy that keeps Host may have terminated TLS.
	if got := status(CSRFOptions{}, "http://onm.example.net/x", "https://onm.example.net"); got != 204 {
		t.Errorf("terminated TLS: %d", got)
	}
	if got := status(CSRFOptions{}, "http://[2001:db8::1]/x", "http://[2001:db8::1]:80"); got != 204 {
		t.Errorf("IPv6: %d", got)
	}
	bearerWins := CSRFOptions{CookieAuthenticated: func(r *http.Request) bool { return r.Header.Get("Authorization") == "" }}
	r := httptest.NewRequest("POST", "/x", nil)
	r.Header.Set("Authorization", "Bearer onm_test")
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "s"})
	w := httptest.NewRecorder()
	p.CSRF(bearerWins)(ok).ServeHTTP(w, r)
	if w.Code != 204 {
		t.Errorf("classifier: %d", w.Code)
	}
}
