package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoopbackTarget(t *testing.T) {
	for addr, want := range map[string]string{
		":8443":          "127.0.0.1:8443",
		"0.0.0.0:8443":   "127.0.0.1:8443",
		"[::]:8443":      "[::1]:8443",
		"127.0.0.1:9000": "127.0.0.1:9000",
		"[::1]:9000":     "[::1]:9000",
	} {
		got, err := loopbackTarget(addr)
		if err != nil || got != want {
			t.Errorf("loopbackTarget(%q) = %q, %v; want %q", addr, got, err, want)
		}
	}
	for _, addr := range []string{"192.0.2.1:8443", "example.com:8443", "8443", ""} {
		if _, err := loopbackTarget(addr); err == nil {
			t.Errorf("loopbackTarget(%q) accepted a non-loopback address", addr)
		}
	}
}

func TestHealthcheck(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "https://")

	var stderr bytes.Buffer
	if code := runHealthcheck(context.Background(), []string{"-addr", addr}, nil, &stderr); code != 0 {
		t.Fatalf("healthy server: exit %d, stderr %q", code, stderr.String())
	}
	status = http.StatusServiceUnavailable
	stderr.Reset()
	if code := runHealthcheck(context.Background(), []string{"-addr", addr}, nil, &stderr); code != 1 || !strings.Contains(stderr.String(), "503") {
		t.Fatalf("unhealthy server: exit %d, stderr %q", code, stderr.String())
	}
	t.Setenv(envListenHTTPS, addr)
	status = http.StatusOK
	if code := runHealthcheck(context.Background(), nil, nil, &stderr); code != 0 {
		t.Fatalf("address from the environment: exit %d", code)
	}
	if code := runHealthcheck(context.Background(), []string{"-addr", "192.0.2.1:8443"}, nil, &stderr); code != 2 {
		t.Fatalf("non-loopback address: exit %d, want 2", code)
	}
}
