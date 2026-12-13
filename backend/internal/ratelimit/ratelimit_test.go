package ratelimit

import (
	"errors"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/august-dev/august/backend/internal/testutil"
)

func TestAllow(t *testing.T) {
	t.Parallel()
	s := testutil.NewStore(t)
	now := time.Date(2026, 12, 13, 10, 7, 0, 0, time.UTC)
	l := New(s, "test", 3, 10*time.Minute)
	l.now = func() time.Time { return now }
	other := New(s, "other", 3, 10*time.Minute)
	other.now = l.now

	var wg sync.WaitGroup
	errs := make(chan error, 5)
	for range 5 { // concurrent hits must be counted exactly
		wg.Go(func() {
			errs <- l.Allow(t.Context(), "k")
		})
	}
	wg.Wait()
	close(errs)
	limited := 0
	for err := range errs {
		if errors.Is(err, ErrLimited) {
			limited++
		} else if err != nil {
			t.Fatal(err)
		}
	}
	if limited != 2 {
		t.Errorf("%d of 5 hits limited, want 2", limited)
	}
	if err := l.Allow(t.Context(), "k"); !errors.Is(err, ErrLimited) || RetryAfter(err) != 3*time.Minute {
		t.Errorf("Allow = %v; want ErrLimited, retry after 3m", err)
	}
	if err := l.Allow(t.Context(), "another key"); err != nil {
		t.Errorf("another key: %v", err)
	}
	if err := other.Allow(t.Context(), "k"); err != nil {
		t.Errorf("another limiter shares counts: %v", err)
	}
	now = now.Add(3 * time.Minute) // the next window
	if err := l.Allow(t.Context(), "k"); err != nil {
		t.Errorf("next window: %v", err)
	}
}

func TestIPKey(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"203.0.113.9":             "203.0.113.9",
		"::ffff:203.0.113.9":      "203.0.113.9",
		"2001:db8:1:2:3:4:5:6":    "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff::1234": "2001:db8:1:2::/64",
	} {
		if got := IPKey(netip.MustParseAddr(in)); got != want {
			t.Errorf("IPKey(%s) = %s, want %s", in, got, want)
		}
	}
}
