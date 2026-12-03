package httpx

import (
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// CSRF names of the contract (SPEC-005 D16, D17).
const (
	HeaderCSRF        = "X-ONM-Request"
	SessionCookieName = "__Host-onm_session"
)

// HasSessionCookie reports whether r carries the session cookie.
func HasSessionCookie(r *http.Request) bool {
	return len(r.CookiesNamed(SessionCookieName)) > 0
}

// CSRFOptions configures the CSRF check.
type CSRFOptions struct {
	// CookieAuthenticated reports whether the cookie is the credential of the
	// request. Nil means HasSessionCookie, so that a request with both a cookie
	// and a bearer token is checked. An implementation may exempt a request
	// only if authentication will never fall back to its cookie.
	CookieAuthenticated func(*http.Request) bool
	// Origins are further origins ("https://onm.example.net") that count as the
	// server's own, for a reverse proxy that rewrites Host.
	Origins []string
}

// CSRF refuses cookie-authenticated requests other than GET and HEAD unless
// they carry X-ONM-Request: 1 and show that they are same-origin (SEC-005).
// GET handlers must therefore never change state.
func (p *Problems) CSRF(opts CSRFOptions) func(http.Handler) http.Handler {
	cookie := opts.CookieAuthenticated
	if cookie == nil {
		cookie = HasSessionCookie
	}
	origins := slices.Clone(opts.Origins)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead && cookie(r) && !sameOriginRequest(r, origins) {
				p.Write(w, r, &Problem{Code: CodeCSRFCheckFailed})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// sameOriginRequest requires the custom header and at least one of Origin and
// Sec-Fetch-Site; each one that is present must say same-origin.
func sameOriginRequest(r *http.Request, extra []string) bool {
	if v := r.Header.Values(HeaderCSRF); len(v) != 1 || v[0] != "1" {
		return false
	}
	site := r.Header.Values("Sec-Fetch-Site")
	origin := r.Header.Values("Origin")
	if len(site) == 0 && len(origin) == 0 {
		return false
	}
	if len(site) > 0 && (len(site) != 1 || site[0] != "same-origin") {
		return false
	}
	return len(origin) == 0 || len(origin) == 1 && ownOrigin(r, origin[0], extra)
}

func ownOrigin(r *http.Request, origin string, extra []string) bool {
	if slices.ContainsFunc(extra, func(o string) bool { return strings.EqualFold(o, origin) }) {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	// Without TLS on this connection, a proxy in front may have terminated it.
	if u.Scheme != "https" && (u.Scheme != "http" || r.TLS != nil) {
		return false
	}
	return strings.EqualFold(hostPort(u.Host, u.Scheme), hostPort(r.Host, u.Scheme))
}

// hostPort adds the default port of scheme if host has none.
func hostPort(host, scheme string) string {
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host
	}
	port := "443"
	if scheme == "http" {
		port = "80"
	}
	return net.JoinHostPort(strings.Trim(host, "[]"), port)
}
