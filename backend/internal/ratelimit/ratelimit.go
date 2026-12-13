// Package ratelimit counts requests per key in fixed windows stored in
// Postgres, so every API replica shares one count (rate_limits table).
package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/august-dev/august/backend/internal/store"
)

// ErrLimited means the key used up its window; the error is a *LimitError.
var ErrLimited = errors.New("rate limit exceeded")

// LimitError says how long until the key may try again.
type LimitError struct {
	RetryAfter time.Duration
}

// Error describes the limit.
func (e *LimitError) Error() string { return fmt.Sprintf("%v; retry in %v", ErrLimited, e.RetryAfter) }

// Is makes errors.Is(err, ErrLimited) true.
func (e *LimitError) Is(target error) bool { return target == ErrLimited }

// RetryAfter returns how long a limited caller must wait, or 0 if err is not a limit.
func RetryAfter(err error) time.Duration {
	if e, ok := errors.AsType[*LimitError](err); ok {
		return e.RetryAfter
	}
	return 0
}

// Limiter allows Max hits per key in each Window.
type Limiter struct {
	store *store.Store
	name  string
	max   int32
	win   time.Duration
	now   func() time.Time
}

// New returns a Limiter. name prefixes every key, so limiters do not share counts.
func New(s *store.Store, name string, maxHits int32, window time.Duration) *Limiter {
	return &Limiter{store: s, name: name, max: maxHits, win: window, now: time.Now}
}

// Allow counts one hit for key. Over the limit it returns a *LimitError
// with the time left in the window.
func (l *Limiter) Allow(ctx context.Context, key string) error {
	now := l.now()
	start := now.Truncate(l.win)
	hits, err := l.store.HitRateLimit(ctx, store.HitRateLimitParams{Key: l.name + ":" + key, WindowStart: start})
	if err != nil {
		return fmt.Errorf("rate limit %s: %w", l.name, err)
	}
	if hits > l.max {
		return &LimitError{RetryAfter: start.Add(l.win).Sub(now)}
	}
	return nil
}

// IPKey is the key for a client address: the address for IPv4, its /64 for
// IPv6, since one host usually controls a whole /64.
func IPKey(a netip.Addr) string {
	a = a.Unmap()
	if a.Is6() {
		p, err := a.Prefix(64)
		if err == nil {
			return p.String()
		}
	}
	return a.String()
}
