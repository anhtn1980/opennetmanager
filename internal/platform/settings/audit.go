package settings

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/anhtn1980/opennetmanager/internal/redact"
)

// ActionUpdate is the audit action of a changed setting.
const ActionUpdate = "settings.update"

// AuditEvent describes one change of a setting. Source address, correlation id
// and the kind of actor come from the context of the write.
type AuditEvent struct {
	Action string
	// Key is the target of the change.
	Key string
	// ActorUserID is the value stored in updated_by; nil means none.
	ActorUserID *uuid.UUID
	// Before and After are the redacted effective values.
	Before, After json.RawMessage
}

// AuditSink records changes (SEC-040). The wiring binds it to the audit module.
type AuditSink interface {
	// SettingChanged is called inside the transaction of the change, before the
	// commit. An error rolls the change back. If the commit then fails, the
	// record describes a change that did not happen.
	SettingChanged(ctx context.Context, e AuditEvent) error
}

// summary returns a value as it may be audited: a value under a sensitive key
// name, such as setup.token_hash, is masked.
func summary(name string, value json.RawMessage) json.RawMessage {
	redacted, ok := redact.Redact(map[string]any{name: value}).(map[string]any)
	if ok {
		if out, err := json.Marshal(redacted[name]); err == nil {
			return out
		}
	}
	return json.RawMessage(`"` + redact.Placeholder + `"`)
}
