// Package audit binds the read-only audit contract (SPEC-005 §4.4) to the
// application. There is no write path (SEC-041).
package audit

import (
	"encoding/json"
	"net/http"

	openapi "github.com/oapi-codegen/runtime/types"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/audit"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
)

// Operations binds the HTTP contract to the audit reader.
type Operations struct {
	List func(*http.Request, api.ListAuditRecordsParams) (api.AuditRecordPage, error)
	Get  func(*http.Request, openapi.UUID) (api.AuditRecord, error)
}

// Handler implements the generated server interface.
type Handler struct {
	Operations
	Problems *httpx.Problems
}

var _ api.ServerInterface = Handler{}

func (h Handler) respond(w http.ResponseWriter, r *http.Request, body any, err error) {
	if err != nil {
		h.Problems.Fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(body)
}

func (h Handler) ListAuditRecords(w http.ResponseWriter, r *http.Request, params api.ListAuditRecordsParams) {
	page, err := h.List(r, params)
	h.respond(w, r, page, err)
}

func (h Handler) GetAuditRecord(w http.ResponseWriter, r *http.Request, id openapi.UUID) {
	record, err := h.Get(r, id)
	h.respond(w, r, record, err)
}
