package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/anhtn1980/opennetmanager/internal/api/gen/spec"
	api "github.com/anhtn1980/opennetmanager/internal/api/gen/system"
	handler "github.com/anhtn1980/opennetmanager/internal/api/handlers/system"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
	"github.com/anhtn1980/opennetmanager/internal/platform/settings"
	"github.com/anhtn1980/opennetmanager/internal/version"
)

func init() { RegisterHandlers("system", mountSystem) }

// systemFeatures lists the enabled feature flags. M1 enables none: discovery
// and identity arrive in later milestones.
var systemFeatures = []string{}

func mountSystem(mux Mux, d Deps) {
	problems, err := httpx.NewProblems(d.Logger)
	if err != nil {
		panic(err)
	}
	doc, err := spec.Load()
	if err != nil {
		panic(err)
	}
	apiVersion := doc.Info.Version
	// The HTTPS server loads this file after the routes are mounted, so the
	// fingerprint is read on first use. It is the operator certificate when
	// one is configured, otherwise the generated one below the data directory.
	certFile := d.Config.TLS.CertFile
	if certFile == "" {
		certFile = filepath.Join(d.Config.DataDir, "tls", "server.crt")
	}
	var fingerprint struct {
		once  sync.Once
		value *string
	}
	info := func(r *http.Request) (api.SystemInfo, error) {
		entry, err := d.Settings.GetSystem(r.Context(), settings.InstanceID)
		if err != nil {
			return api.SystemInfo{}, err
		}
		var raw string
		if err := json.Unmarshal(entry.Value, &raw); err != nil {
			return api.SystemInfo{}, fmt.Errorf("instance id: %w", err)
		}
		id, err := uuid.Parse(raw)
		if err != nil {
			return api.SystemInfo{}, fmt.Errorf("instance id: %w", err)
		}
		fingerprint.once.Do(func() {
			value, err := handler.CertificateFingerprint(certFile)
			if err != nil {
				d.Logger.Warn("TLS certificate fingerprint unavailable for system info", "error", err)
				return
			}
			fingerprint.value = &value
		})
		return api.SystemInfo{
			Version: version.Version, ApiVersion: apiVersion, InstanceId: id,
			TlsCertificateSha256: fingerprint.value, ServerTime: time.Now().UTC(), Features: systemFeatures,
		}, nil
	}
	handler.Mount(mux, handler.Handler{Info: info, Problems: problems})
}
