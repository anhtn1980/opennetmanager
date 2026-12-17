package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	openapi "github.com/oapi-codegen/runtime/types"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/audit"
	handler "github.com/anhtn1980/opennetmanager/internal/api/handlers/audit"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
)

func init() { RegisterHandlers("audit", mountAudit) }

// auditRows is the part of the driver's rows used here.
type auditRows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

type auditOperations struct {
	read   func(ctx context.Context, sql string, args ...any) ([]api.AuditRecord, error)
	cursor *httpx.CursorCodec
}

func mountAudit(mux Mux, d Deps) {
	problems, err := httpx.NewProblems(d.Logger)
	if err != nil {
		panic(err)
	}
	a := auditOperations{cursor: httpx.NewRandomCursorCodec(), read: func(ctx context.Context, sql string, args ...any) ([]api.AuditRecord, error) {
		rows, err := d.App.Query(ctx, sql, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		return scanAudit(rows)
	}}
	api.HandlerWithOptions(handler.Handler{Problems: problems, Operations: handler.Operations{List: a.list, Get: a.get}},
		api.StdHTTPServerOptions{BaseRouter: mux, ErrorHandlerFunc: problems.BindError})
}

// The audit module has no read API yet; this read-only query is the whole of
// it. Hashes are hex-encoded and addresses are host text, as the contract
// shows them.
const auditSelect = `SELECT id, seq, occurred_at, actor_type, actor_id, actor_name, action, target_type, target_id,
	site_id, outcome, correlation_id, host(client_ip), details, encode(hash, 'hex'), encode(prev_hash, 'hex')
	FROM onm.audit_record`

type auditCursor struct {
	Seq int64 `json:"s"`
}

func scanAudit(rows auditRows) ([]api.AuditRecord, error) {
	var out []api.AuditRecord
	for rows.Next() {
		var (
			rec        api.AuditRecord
			actorType  string
			outcome    string
			details    []byte
			actorID    *uuid.UUID
			targetID   *uuid.UUID
			siteID     *uuid.UUID
			clientIP   *string
			prevHash   *string
			actorName  *string
			targetType *string
			corr       *string
		)
		if err := rows.Scan(&rec.Id, &rec.Seq, &rec.OccurredAt, &actorType, &actorID, &actorName, &rec.Action, &targetType,
			&targetID, &siteID, &outcome, &corr, &clientIP, &details, &rec.Hash, &prevHash); err != nil {
			return nil, err
		}
		rec.ActorType, rec.Outcome = api.AuditRecordActorType(actorType), api.AuditRecordOutcome(outcome)
		rec.ActorId, rec.TargetId, rec.SiteId = actorID, targetID, siteID
		rec.ActorName, rec.TargetType, rec.CorrelationId, rec.ClientIp, rec.PrevHash = actorName, targetType, corr, clientIP, prevHash
		rec.Details = map[string]any{}
		if err := json.Unmarshal(details, &rec.Details); err != nil {
			return nil, fmt.Errorf("audit record %d details: %w", rec.Seq, err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (a auditOperations) list(r *http.Request, params api.ListAuditRecordsParams) (api.AuditRecordPage, error) {
	limit, err := httpx.ParseLimit(r.URL.Query())
	if err != nil {
		return api.AuditRecordPage{}, err
	}
	var (
		where []string
		args  []any
	)
	add := func(clause string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(clause, len(args)))
	}
	if params.Since != nil {
		add("occurred_at >= $%d", *params.Since)
	}
	if params.Until != nil {
		add("occurred_at < $%d", *params.Until)
	}
	if params.ActorId != nil {
		add("actor_id = $%d", *params.ActorId)
	}
	if params.Action != nil {
		// An action that ends in a dot is a prefix (`identity.`).
		if strings.HasSuffix(*params.Action, ".") {
			add("starts_with(action, $%d)", *params.Action)
		} else {
			add("action = $%d", *params.Action)
		}
	}
	if params.TargetType != nil {
		add("target_type = $%d", *params.TargetType)
	}
	if params.TargetId != nil {
		add("target_id = $%d", *params.TargetId)
	}
	if params.Outcome != nil {
		add("outcome = $%d", string(*params.Outcome))
	}
	if params.CorrelationId != nil {
		add("correlation_id = $%d", *params.CorrelationId)
	}
	if params.SiteId != nil {
		add("site_id = $%d", *params.SiteId)
	}
	scope := httpx.CursorScope(r)
	if params.Cursor != nil {
		var from auditCursor
		if err := a.cursor.Decode(scope, *params.Cursor, &from); err != nil {
			return api.AuditRecordPage{}, err
		}
		add("seq < $%d", from.Seq)
	}
	sql := auditSelect
	if len(where) > 0 {
		sql += " WHERE " + strings.Join(where, " AND ")
	}
	args = append(args, limit+1)
	sql += fmt.Sprintf(" ORDER BY seq DESC LIMIT $%d", len(args))
	records, err := a.read(r.Context(), sql, args...)
	if err != nil {
		return api.AuditRecordPage{}, err
	}
	out := api.AuditRecordPage{Items: records, Page: api.PageInfo{Limit: limit}}
	if out.Items == nil {
		out.Items = []api.AuditRecord{}
	}
	if len(records) > limit {
		next, err := a.cursor.Encode(scope, auditCursor{Seq: records[limit-1].Seq})
		if err != nil {
			return api.AuditRecordPage{}, err
		}
		out.Page.NextCursor = &next
		out.Items = records[:limit]
	}
	return out, nil
}

func (a auditOperations) get(r *http.Request, id openapi.UUID) (api.AuditRecord, error) {
	records, err := a.read(r.Context(), auditSelect+" WHERE id = $1", id)
	if err != nil {
		return api.AuditRecord{}, err
	}
	if len(records) != 1 {
		if len(records) > 1 {
			return api.AuditRecord{}, errors.New("audit record id is not unique")
		}
		return api.AuditRecord{}, &httpx.Problem{Code: httpx.CodeNotFound}
	}
	return records[0], nil
}
