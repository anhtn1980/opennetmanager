package session

import (
	"context"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/platform/settings"
)

// FromSettings reads the effective settings, including deployment fallbacks.
func FromSettings(source *settings.Service) Timeouts {
	return func(ctx context.Context) (time.Duration, time.Duration, error) {
		idle, err := settings.Value[int](ctx, source, settings.AuthSessionIdleMinutes)
		if err != nil {
			return 0, 0, err
		}
		absolute, err := settings.Value[int](ctx, source, settings.AuthSessionAbsoluteHours)
		if err != nil {
			return 0, 0, err
		}
		return time.Duration(idle) * time.Minute, time.Duration(absolute) * time.Hour, nil
	}
}
