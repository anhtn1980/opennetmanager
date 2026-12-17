// Package system serves the system information operation (CARD-M1-32).
//
// Liveness and readiness are answered by the composition root before the
// security chain (SEC-001), so this package never serves them.
package system

import (
	"crypto/sha256"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/system"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
)

// InfoPattern is the only route this package registers.
const InfoPattern = "GET /api/v1/system/info"

// Handler binds getSystemInfo to the application. The embedded Unimplemented
// value only satisfies the generated interface: the liveness and readiness
// routes are reserved by the composition root and never reach this handler.
type Handler struct {
	api.Unimplemented
	Info     func(*http.Request) (api.SystemInfo, error)
	Problems *httpx.Problems
}

var _ api.ServerInterface = Handler{}

// GetSystemInfo writes the server version and instance information.
func (h Handler) GetSystemInfo(w http.ResponseWriter, r *http.Request) {
	info, err := h.Info(r)
	if err != nil {
		h.Problems.Fail(w, r, err)
		return
	}
	if info.Features == nil {
		info.Features = []string{}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(info)
}

// Mux is the part of the application mux that Mount uses.
type Mux interface {
	HandleFunc(string, func(http.ResponseWriter, *http.Request))
}

// Mount registers getSystemInfo only.
func Mount(mux Mux, h Handler) {
	wrapper := api.ServerInterfaceWrapper{Handler: h, ErrorHandlerFunc: h.Problems.BindError}
	mux.HandleFunc(InfoPattern, wrapper.GetSystemInfo)
}

// CertificateFingerprint returns the SHA-256 fingerprint of the first
// certificate in a PEM file, formatted as SystemInfo.tls_certificate_sha256
// (colon-separated upper-case hex, SEC-016). It is the leaf the HTTPS server
// presents. Errors never contain the file name, because a path setting may hold
// pasted key material by mistake.
func CertificateFingerprint(file string) (string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		var pathErr *os.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err
		}
		return "", fmt.Errorf("read the TLS certificate: %w", err)
	}
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			return "", errors.New("the TLS certificate file holds no certificate")
		}
		if block.Type == "CERTIFICATE" {
			return Fingerprint(block.Bytes), nil
		}
	}
}

// Fingerprint formats the SHA-256 of a DER certificate as AA:BB:...
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return strings.ReplaceAll(fmt.Sprintf("% X", sum[:]), " ", ":")
}
