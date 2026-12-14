package throttle

import (
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	initialDelay = time.Second
	maxDelay     = time.Minute
	forgetAfter  = 15 * time.Minute
	maxKeys      = 4096
)

type entry struct {
	delay         time.Duration
	until, forget time.Time
}

type bucket struct {
	state     map[string]entry
	overflow  entry
	nextSweep time.Time
}

// Limiter tracks recent failed attempts by account and address. Rejected
// attempts do not extend the delay. The caller audits both failures and
// rejected attempts, and does not disclose either key in the client error.
type Limiter struct {
	mu                  sync.Mutex
	accounts, addresses bucket
}

func (l *Limiter) RetryAfter(username string, ip netip.Addr, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	account := l.accounts.get(accountKey(username), now)
	address := l.addresses.get(addressKey(ip), now)
	return max(0, account.until.Sub(now), address.until.Sub(now))
}

func (l *Limiter) Failure(username string, ip netip.Addr, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.accounts.fail(accountKey(username), now)
	l.addresses.fail(addressKey(ip), now)
}

// Success clears the account's failure history. Address history remains
// because one valid login should not reset failures for other accounts.
func (l *Limiter) Success(username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.accounts.state, accountKey(username))
}

func accountKey(username string) string {
	// The username schema is bounded. Collapse oversized invalid names to
	// one key so they cannot grow the cache or bypass per-account backoff.
	if len(username) > 256 {
		return ""
	}
	return strings.ToLower(username)
}

func addressKey(ip netip.Addr) string { return ip.Unmap().WithZone("").String() }

func (b *bucket) get(key string, now time.Time) entry {
	e, exists := b.state[key]
	if !exists && len(b.state) >= maxKeys {
		e = b.overflow
	}
	if !now.Before(e.forget) {
		return entry{}
	}
	return e
}

func (b *bucket) fail(key string, now time.Time) {
	if b.state == nil {
		b.state = make(map[string]entry)
	}
	if !now.Before(b.nextSweep) {
		for k, e := range b.state {
			if !now.Before(e.forget) {
				delete(b.state, k)
			}
		}
		b.nextSweep = now.Add(time.Minute)
	}
	e := b.get(key, now)
	e.delay = min(maxDelay, max(initialDelay, e.delay*2))
	e.until, e.forget = now.Add(e.delay), now.Add(forgetAfter)
	if _, known := b.state[key]; !known && len(b.state) >= maxKeys {
		b.overflow = e
		return
	}
	b.state[key] = e
}
