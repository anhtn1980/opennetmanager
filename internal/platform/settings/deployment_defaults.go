package settings

import (
	"fmt"
)

// WithDeploymentDefaults supplies the resolved configuration fallbacks for
// ADR-022. It leaves the shared registry and existing database rows intact.
func WithDeploymentDefaults(idleMinutes, absoluteHours int, updateCheck bool) Option {
	return func(s *Service) {
		s.deploymentDefaults = map[string]any{
			AuthSessionIdleMinutes:   idleMinutes,
			AuthSessionAbsoluteHours: absoluteHours,
			TelemetryUpdateCheck:     updateCheck,
		}
	}
}

func (s *Service) applyDeploymentDefaults() error {
	if len(s.deploymentDefaults) == 0 {
		return nil
	}
	registry := NewRegistry()
	for _, d := range s.registry.all() {
		registry.keys[d.Name] = d
	}
	for _, name := range []string{AuthSessionIdleMinutes, AuthSessionAbsoluteHours, TelemetryUpdateCheck} {
		d, ok := registry.lookup(name)
		if !ok {
			return fmt.Errorf("%w: %s", ErrUnknownKey, name)
		}
		key := d.Key
		key.Default = s.deploymentDefaults[name]
		override, err := define(key)
		if err != nil {
			return fmt.Errorf("setting %s: %w", name, err)
		}
		registry.keys[name] = override
	}
	s.registry = registry
	return nil
}
