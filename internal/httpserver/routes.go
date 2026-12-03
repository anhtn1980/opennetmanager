package httpserver

import (
	"bytes"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"path"
	"strings"
	"time"
)

// isAPI reports whether the request belongs to the API handler. Both the raw
// and the cleaned path count, so that no spelling of an API path reaches the UI.
func isAPI(r *http.Request) bool {
	match := func(p string) bool {
		return p == "/api" || strings.HasPrefix(p, "/api/") || p == "/health" || p == "/ready"
	}
	return match(r.URL.Path) || match(path.Clean("/"+r.URL.Path))
}

// dispatch sends API requests to the API handler and everything else to the UI.
func (s *Server) dispatch() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case !isAPI(r):
			s.serveUI(w, r)
		case s.opts.API != nil:
			s.opts.API.ServeHTTP(w, r)
		default:
			s.opts.Problem.WriteProblem(w, r, http.StatusNotFound, CodeNotFound)
		}
	})
}

// assetPrefix is where Vite puts files with a content hash in their name.
const assetPrefix = "assets/"

const (
	cacheHashed = "public, max-age=31536000, immutable"
	cacheOther  = "no-cache"
)

// contentTypes fixes the types of web assets; the system MIME table differs
// between hosts, and nosniff makes browsers rely on the type.
var contentTypes = map[string]string{
	".css":         "text/css; charset=utf-8",
	".html":        "text/html; charset=utf-8",
	".ico":         "image/x-icon",
	".js":          "text/javascript; charset=utf-8",
	".json":        "application/json",
	".map":         "application/json",
	".png":         "image/png",
	".svg":         "image/svg+xml",
	".txt":         "text/plain; charset=utf-8",
	".webmanifest": "application/manifest+json",
	".woff2":       "font/woff2",
}

// serveUI serves a file of the UI, or index.html for client-side routes. A
// missing hashed asset is a 404, never index.html. Dot files are not served.
func (s *Server) serveUI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	data, ok := s.readUI(name)
	if !ok && !strings.HasPrefix(name, assetPrefix) {
		name = "index.html"
		data, ok = s.readUI(name)
	}
	if !ok {
		s.opts.Problem.WriteProblem(w, r, http.StatusNotFound, CodeNotFound)
		return
	}
	ext := path.Ext(name)
	contentType := contentTypes[ext]
	if contentType == "" {
		contentType = mime.TypeByExtension(ext)
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	if strings.HasPrefix(name, assetPrefix) {
		w.Header().Set("Cache-Control", cacheHashed)
	} else {
		w.Header().Set("Cache-Control", cacheOther)
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

func (s *Server) readUI(name string) ([]byte, bool) {
	if s.opts.UI == nil || name == "" || strings.HasPrefix(name, ".") || strings.Contains(name, "/.") {
		return nil, false
	}
	data, err := fs.ReadFile(s.opts.UI, name) // fails for directories and invalid names
	return data, err == nil
}

// redirectHandler sends every request to the same host and URL over HTTPS. It
// never serves content (SEC-016). The redirect is temporary and not stored, so
// that a wrong target does not outlive its correction in browser caches.
func redirectHandler(port string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Pattern = routeRedirect
		w.Header().Set("Connection", "close")
		w.Header().Set("Cache-Control", "no-store")
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		} else {
			host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
		}
		if !validHost(host) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch {
		case port != "443":
			host = net.JoinHostPort(host, port)
		case strings.Contains(host, ":"):
			host = "[" + host + "]"
		}
		target := r.URL.EscapedPath()
		if !strings.HasPrefix(target, "/") {
			target = "/"
		}
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		w.Header().Set("Location", "https://"+host+target)
		w.WriteHeader(http.StatusTemporaryRedirect)
	})
}

// validHost accepts host names and IP addresses only.
func validHost(h string) bool {
	if h == "" || len(h) > 253 {
		return false
	}
	if strings.Contains(h, ":") {
		return net.ParseIP(h) != nil
	}
	return strings.IndexFunc(h, func(c rune) bool {
		return (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') &&
			c != '.' && c != '-' && c != '_'
	}) < 0
}
