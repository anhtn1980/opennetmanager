package app

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/platform/config"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
	"github.com/anhtn1980/opennetmanager/internal/platform/settings"
)

// Deps contains the shared dependencies supplied by the composition root.
type Deps struct {
	Config *config.Config
	Logger *slog.Logger

	App *pgxpool.Pool

	Audit    *audit.Writer
	Settings *settings.Service
	Metrics  *metrics.Registry

	// TLSFingerprint returns the fingerprint of the certificate the HTTPS
	// server presents, or "" before the server exists. Nil when there is none.
	TLSFingerprint func() string
}

// StartupDeps supplies configuration needed for privileged startup checks.
type StartupDeps struct {
	Deps
	MasterKey config.MasterKey
}

// BackgroundDeps provides the partition manager and the maintenance pool
// (onm_maint, ADR-018) to background tasks. Ordinary HTTP handlers receive
// only Deps.
type BackgroundDeps struct {
	Deps
	Partitions *partman.Manager
	Maint      *pgxpool.Pool
}

type settingsAudit struct {
	sink audit.Sink
}

func (a settingsAudit) SettingChanged(ctx context.Context, tx pgx.Tx, event settings.AuditEvent) error {
	details, err := json.Marshal(struct {
		Key    string          `json:"key"`
		Before json.RawMessage `json:"before"`
		After  json.RawMessage `json:"after"`
	}{
		Key: event.Key, Before: event.Before, After: event.After,
	})
	if err != nil {
		return err
	}
	actor := "system"
	if event.ActorUserID != nil {
		actor = "user"
	}
	return a.sink.WriteTx(ctx, tx, audit.Record{
		ActorType: actor, ActorID: event.ActorUserID,
		Action: event.Action, TargetType: "setting", Outcome: "success", Details: details,
	})
}
