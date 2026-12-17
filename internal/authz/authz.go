package authz

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/anhtn1980/opennetmanager/internal/api/gen/spec"
)

const (
	permissionExtension = "x-onm-permission"
	stepUpExtension     = "x-onm-step-up"
	catalogueExtension  = "x-onm-permission-catalogue"
)

// Decision is the outcome of a permission check. Denial values are OpenAPI
// problem codes.
type Decision string

const (
	Allow              Decision = ""
	NotFound           Decision = "not-found"
	Unauthenticated    Decision = "unauthenticated"
	PermissionDenied   Decision = "permission-denied"
	StepUpRequired     Decision = "step-up-required"
	StepUpNotAvailable Decision = "step-up-not-available"
)

// Subject contains the authorization facts of an authenticated principal.
type Subject struct {
	Roles     []string
	Scopes    []string
	IsToken   bool
	SteppedUp bool
}

type permission struct {
	Roles []string
}

type rule struct {
	permission string
	stepUp     bool
}

// Table contains the authorization rules from the embedded API contract.
type Table struct {
	catalogue map[string]permission
	routes    map[string]rule
}

// Load builds the table from the embedded OpenAPI contract.
func Load() (*Table, error) {
	doc, err := spec.Load()
	if err != nil {
		return nil, fmt.Errorf("load OpenAPI authorization rules: %w", err)
	}
	return fromSpec(doc)
}

func fromSpec(doc *openapi3.T) (*Table, error) {
	raw, err := json.Marshal(doc.Extensions[catalogueExtension])
	if err != nil {
		return nil, fmt.Errorf("read permission catalogue: %w", err)
	}
	catalogue := make(map[string]permission)
	if err := json.Unmarshal(raw, &catalogue); err != nil {
		return nil, fmt.Errorf("read permission catalogue: %w", err)
	}
	for _, name := range []string{"public", "self", "stream.subscribe", "export"} {
		if _, ok := catalogue[name]; !ok {
			return nil, fmt.Errorf("permission catalogue is missing %q", name)
		}
	}
	for name, entry := range catalogue {
		if name == "" || len(entry.Roles) == 0 || (name == "public" && !slices.Equal(entry.Roles, []string{"anonymous"})) {
			return nil, fmt.Errorf("permission %q has invalid roles", name)
		}
		if name == "public" {
			continue
		}
		for _, role := range entry.Roles {
			switch role {
			case "viewer", "operator", "admin":
			default:
				return nil, fmt.Errorf("permission %q has invalid role %q", name, role)
			}
		}
	}

	routes := make(map[string]rule)
	for path, item := range doc.Paths.Map() {
		for method, operation := range item.Operations() {
			pattern := method + " " + path
			name, ok := operation.Extensions[permissionExtension].(string)
			if _, exists := catalogue[name]; !ok || !exists {
				return nil, fmt.Errorf("operation %s has missing or unknown permission %q", pattern, name)
			}
			stepUp, ok := operation.Extensions[stepUpExtension].(bool)
			if !ok || (stepUp && name == "public") {
				return nil, fmt.Errorf("operation %s has invalid step-up metadata", pattern)
			}
			routes[pattern] = rule{permission: name, stepUp: stepUp}
		}
	}
	if len(routes) == 0 {
		return nil, fmt.Errorf("OpenAPI authorization table has no routes")
	}
	return &Table{catalogue: catalogue, routes: routes}, nil
}

// Check checks the contract permission before evaluating time-sensitive
// step-up. viewerExport is consulted only when a viewer would otherwise lack
// an export permission.
func (t *Table) Check(ctx context.Context, pattern string, subject *Subject, viewerExport func(context.Context) (bool, error)) (Decision, error) {
	r, ok := t.routes[pattern]
	if !ok {
		return NotFound, nil
	}
	if r.permission == "public" {
		return Allow, nil
	}
	if subject == nil {
		return Unauthenticated, nil
	}
	permitted, err := t.hasPermission(ctx, r.permission, *subject, viewerExport)
	if err != nil || !permitted {
		return PermissionDenied, err
	}
	if !r.stepUp {
		return Allow, nil
	}
	if subject.IsToken {
		return StepUpNotAvailable, nil
	}
	if !subject.SteppedUp {
		return StepUpRequired, nil
	}
	return Allow, nil
}

// EffectivePermissions returns the permission set advertised for a principal.
// Operation-specific step-up still applies when a permission is exercised.
func (t *Table) EffectivePermissions(ctx context.Context, subject Subject, viewerExport func(context.Context) (bool, error)) ([]string, error) {
	out := make([]string, 0, len(t.catalogue))
	for _, name := range slices.Sorted(maps.Keys(t.catalogue)) {
		if name == "public" {
			continue
		}
		ok, err := t.hasPermission(ctx, name, subject, viewerExport)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, name)
		}
	}
	return out, nil
}

func (t *Table) hasPermission(ctx context.Context, name string, subject Subject, viewerExport func(context.Context) (bool, error)) (bool, error) {
	if subject.IsToken && name != "self" && !slices.Contains(subject.Scopes, name) {
		return false, nil
	}
	if name == "self" || name == "stream.subscribe" {
		return true, nil
	}
	for _, role := range subject.Roles {
		if slices.Contains(t.catalogue[name].Roles, role) {
			return true, nil
		}
	}
	if name == "export" && slices.Contains(subject.Roles, "viewer") {
		enabled, err := viewerExport(ctx)
		if err != nil {
			return false, fmt.Errorf("read viewer export setting: %w", err)
		}
		return enabled, nil
	}
	return false, nil
}
