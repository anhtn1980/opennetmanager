package settings

import (
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"

	"github.com/anhtn1980/opennetmanager/internal/platform/config"
)

// Keys registered by the platform itself. Other modules register theirs in their
// own packages.
const (
	AuthViewerExport         = "auth.viewer_export"
	AuthSessionIdleMinutes   = "auth.session.idle_minutes"
	AuthSessionAbsoluteHours = "auth.session.absolute_hours"
	RetentionAuditMonths     = "retention.audit_months"
	TelemetryUpdateCheck     = "telemetry.update_check"
	InstanceID               = "instance.id"
	SetupCompleted           = "setup.completed"
	SetupTokenHash           = "setup.token_hash"
	SetupTokenExpiresAt      = "setup.token_expires_at"
)

// Audit is kept 13 months at least, configurable upward only (SPEC-001 §3.7).
// The upper bound only keeps date arithmetic on the value sane.
const (
	minAuditMonths     = 13
	defaultAuditMonths = 13
	maxAuditMonths     = 1200
)

const uuidPattern = `^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`

func init() { registerPlatform(defaultRegistry) }

func registerPlatform(r *Registry) {
	integer := func(lo, hi int) *openapi3.Schema {
		return openapi3.NewIntegerSchema().WithMin(float64(lo)).WithMax(float64(hi))
	}
	public := func(name string, schema *openapi3.Schema, def any) {
		r.Register(Key{Name: name, Schema: schema, Default: def, Writable: true})
	}

	public(AuthViewerExport, openapi3.NewBoolSchema(), false)
	// Session bounds: OQ-M1-10, ADR-017 (SEC-004).
	public(AuthSessionIdleMinutes,
		integer(int(config.MinIdleTimeout.Minutes()), int(config.MaxIdleTimeout.Minutes())), 30)
	public(AuthSessionAbsoluteHours,
		integer(int(config.MinAbsoluteTimeout.Hours()), int(config.MaxAbsoluteTimeout.Hours())), 12)
	public(RetentionAuditMonths, integer(minAuditMonths, maxAuditMonths), defaultAuditMonths)
	// Nothing phones home by default (SEC-064).
	public(TelemetryUpdateCheck, openapi3.NewBoolSchema(), false)

	r.Register(Key{
		Name: InstanceID, Schema: openapi3.NewStringSchema().WithPattern(uuidPattern), Internal: true,
		generate: func() any { return uuid.NewString() },
	})
	r.Register(Key{Name: SetupCompleted, Schema: openapi3.NewBoolSchema(), Default: false, Internal: true})
	r.Register(Key{Name: SetupTokenHash, Schema: openapi3.NewStringSchema().WithMaxLength(256), Default: "", Internal: true})
	// RFC 3339 time after which the setup token is refused; "" when there is
	// no token (Q-M1-SEC-1).
	r.Register(Key{Name: SetupTokenExpiresAt, Schema: openapi3.NewStringSchema().WithMaxLength(64), Default: "", Internal: true})
}
