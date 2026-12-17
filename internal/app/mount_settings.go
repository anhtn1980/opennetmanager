package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/settings"
	handler "github.com/anhtn1980/opennetmanager/internal/api/handlers/settings"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
	"github.com/anhtn1980/opennetmanager/internal/platform/settings"
)

func init() { RegisterHandlers("settings", mountSettings) }

func mountSettings(mux Mux, d Deps) {
	problems, err := httpx.NewProblems(d.Logger)
	if err != nil {
		panic(err)
	}
	s := settingsOperations{service: d.Settings}
	api.HandlerWithOptions(handler.Handler{Problems: problems, Operations: handler.Operations{
		List: s.list, Get: s.get, Update: s.update,
	}}, api.StdHTTPServerOptions{BaseRouter: mux, ErrorHandlerFunc: problems.BindError})
}

type settingsOperations struct {
	service *settings.Service
}

// settingETag is the version of a setting: the time of its last change, or
// zero while it holds its default.
func settingETag(e settings.Entry) string {
	var version int64
	if e.UpdatedAt != nil {
		version = e.UpdatedAt.UnixMicro()
	}
	return httpx.VersionETag(version)
}

func apiSetting(e settings.Entry) (api.Setting, error) {
	out := api.Setting{Key: e.Name, UpdatedAt: e.UpdatedAt, UpdatedBy: e.UpdatedBy}
	if err := json.Unmarshal(e.Value, &out.Value); err != nil {
		return api.Setting{}, err
	}
	if e.Default != nil {
		if err := json.Unmarshal(e.Default, &out.Default); err != nil {
			return api.Setting{}, err
		}
	}
	schema := map[string]any{}
	if len(e.Schema) > 0 {
		if err := json.Unmarshal(e.Schema, &schema); err != nil {
			return api.Setting{}, err
		}
	}
	out.ValueSchema = &schema
	return out, nil
}

// settingsProblem maps the errors of the settings service to the contract.
// Internal keys answer as unknown ones.
func settingsProblem(err error) error {
	var invalid *settings.ValidationError
	switch {
	case errors.Is(err, settings.ErrUnknownKey):
		return &httpx.Problem{Code: httpx.CodeNotFound}
	case errors.Is(err, settings.ErrReadOnly):
		return &httpx.Problem{Code: httpx.CodeValidationFailed, Errors: []httpx.FieldError{{Pointer: "#/body/value", Code: "read-only", Message: "this setting cannot be changed"}}}
	case errors.As(err, &invalid):
		return &httpx.Problem{Code: httpx.CodeValidationFailed, Errors: []httpx.FieldError{{Pointer: "#/body/value", Code: "invalid", Message: invalid.Reason}}}
	}
	return err
}

func (s settingsOperations) list(r *http.Request, params api.ListSettingsParams) (api.SettingList, error) {
	entries, err := s.service.List(r.Context())
	if err != nil {
		return api.SettingList{}, err
	}
	out := api.SettingList{Items: make([]api.Setting, 0, len(entries))}
	for _, e := range entries {
		if params.Prefix != nil && !strings.HasPrefix(e.Name, *params.Prefix) {
			continue
		}
		item, err := apiSetting(e)
		if err != nil {
			return api.SettingList{}, err
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (s settingsOperations) get(r *http.Request, key string) (api.Setting, string, error) {
	e, err := s.service.Get(r.Context(), key)
	if err != nil {
		return api.Setting{}, "", settingsProblem(err)
	}
	out, err := apiSetting(e)
	return out, settingETag(e), err
}

func (s settingsOperations) update(r *http.Request, key string, value json.RawMessage) (api.Setting, string, error) {
	p, err := authPrincipal(r)
	if err != nil {
		return api.Setting{}, "", err
	}
	// The If-Match check runs inside the write, against the stored state
	// (#76 finding 8).
	ifMatch := func(current settings.Entry) error { return httpx.CheckIfMatch(r.Header, settingETag(current)) }
	e, err := s.service.Set(r.Context(), &p.UserID, key, value, ifMatch)
	if err != nil {
		return api.Setting{}, "", settingsProblem(err)
	}
	out, err := apiSetting(e)
	return out, settingETag(e), err
}
