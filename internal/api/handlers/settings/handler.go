// Package settings binds the settings contract (SPEC-005 §4.4) to the
// application. Internal keys are neither listed nor readable nor writable.
package settings

import (
	"encoding/json"
	"net/http"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/settings"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
)

// Operations binds the HTTP contract to the settings service.
type Operations struct {
	List   func(*http.Request, api.ListSettingsParams) (api.SettingList, error)
	Get    func(*http.Request, string) (api.Setting, string, error)
	Update func(*http.Request, string, json.RawMessage) (api.Setting, string, error)
}

// Handler implements the generated server interface.
type Handler struct {
	Operations
	Problems *httpx.Problems
}

var _ api.ServerInterface = Handler{}

func (h Handler) respond(w http.ResponseWriter, r *http.Request, body any, etag string, err error) {
	if err != nil {
		h.Problems.Fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if etag != "" {
		httpx.SetETag(w.Header(), etag)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(body)
}

func (h Handler) ListSettings(w http.ResponseWriter, r *http.Request, params api.ListSettingsParams) {
	list, err := h.List(r, params)
	h.respond(w, r, list, "", err)
}

func (h Handler) GetSetting(w http.ResponseWriter, r *http.Request, key string) {
	setting, etag, err := h.Get(r, key)
	h.respond(w, r, setting, etag, err)
}

func (h Handler) UpdateSetting(w http.ResponseWriter, r *http.Request, key string, _ api.UpdateSettingParams) {
	// The value is passed on as JSON, so that the key's schema judges it
	// exactly as sent.
	var body struct {
		Value json.RawMessage `json:"value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Value) == 0 {
		h.Problems.Write(w, r, &httpx.Problem{Code: httpx.CodeInvalidRequest})
		return
	}
	setting, etag, err := h.Update(r, key, body.Value)
	h.respond(w, r, setting, etag, err)
}
