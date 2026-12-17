package app

import (
	"encoding/json"
	"fmt"
	"net/http"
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
		// The fingerprint is the one the HTTPS server loaded and presents.
		var fingerprint *string
		if d.TLSFingerprint != nil {
			if value := d.TLSFingerprint(); value != "" {
				fingerprint = &value
			}
		}
		return api.SystemInfo{
			Version: version.Version, ApiVersion: apiVersion, InstanceId: id,
			TlsCertificateSha256: fingerprint, ServerTime: time.Now().UTC(), Features: systemFeatures,
		}, nil
	}
	handler.Mount(mux, handler.Handler{Info: info, Problems: problems})
}
