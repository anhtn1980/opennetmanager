package throttle

import (
	"net/netip"
	"testing"
	"time"
)

func TestBackoffIsCappedAndExpires(t *testing.T) {
	var l Limiter
	now := time.Unix(1800000000, 0)
	ip := netip.MustParseAddr("192.0.2.1")
	other := netip.MustParseAddr("192.0.2.2")
	for i := 0; i < 10; i++ {
		l.Failure("Admin", ip, now)
		want := min(maxDelay, initialDelay<<i)
		if got := l.RetryAfter("admin", other, now); got != want {
			t.Fatalf("account delay %s, want %s", got, want)
		}
		if got := l.RetryAfter("other", ip, now); got != want {
			t.Fatalf("address delay %s, want %s", got, want)
		}
		now = now.Add(want)
	}
	if got := l.RetryAfter("admin", ip, now); got != 0 {
		t.Fatalf("retry still blocked: %s", got)
	}
	l.Success("admin")
	l.Failure("admin", other, now.Add(forgetAfter))
	if got := l.RetryAfter("admin", other, now.Add(forgetAfter)); got != initialDelay {
		t.Fatalf("delay after expiration: %s", got)
	}
}
