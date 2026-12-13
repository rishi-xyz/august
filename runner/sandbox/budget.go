package sandbox

import (
	"fmt"
	"sync"
)

// DefaultShare is the fraction of the sandbox's limits a container reserves
// for each limit its spec leaves at zero.
const DefaultShare = 0.25

// Budget splits a sandbox's limits between its containers, so that the sum
// of the containers' caps never exceeds the sandbox's. Providers reserve a
// container's limits before starting it and release them when it is gone.
// It is safe for concurrent use.
type Budget struct {
	mu    sync.Mutex
	total Limits
	used  Limits
	held  map[string]Limits
}

// NewBudget returns an empty budget of total.
func NewBudget(total Limits) *Budget {
	return &Budget{total: total, held: map[string]Limits{}}
}

// Reserve resolves want (zero fields take DefaultShare of the total) and
// holds it for the container name. It fails with ErrOverBudget if the
// rest of the budget is too small, and with ErrInvalid if name already
// holds a reservation.
func (b *Budget) Reserve(name string, want Limits) (Limits, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.held[name]; ok {
		return Limits{}, invalid("container %s already exists", name)
	}
	got := Limits{
		CPUs:        orShare(want.CPUs, b.total.CPUs),
		MemoryBytes: orShare(want.MemoryBytes, b.total.MemoryBytes),
		DiskBytes:   orShare(want.DiskBytes, b.total.DiskBytes),
		PIDs:        orShare(want.PIDs, b.total.PIDs),
	}
	next := Limits{
		CPUs:        b.used.CPUs + got.CPUs,
		MemoryBytes: b.used.MemoryBytes + got.MemoryBytes,
		DiskBytes:   b.used.DiskBytes + got.DiskBytes,
		PIDs:        b.used.PIDs + got.PIDs,
	}
	if next.CPUs > b.total.CPUs+1e-9 || next.MemoryBytes > b.total.MemoryBytes ||
		next.DiskBytes > b.total.DiskBytes || next.PIDs > b.total.PIDs {
		return Limits{}, fmt.Errorf("%w: container %s wants %+v, %+v of %+v is left", ErrOverBudget, name, got, b.remaining(), b.total)
	}
	b.used, b.held[name] = next, got
	return got, nil
}

// Release returns name's reservation to the budget; unknown names are ignored.
func (b *Budget) Release(name string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	l, ok := b.held[name]
	if !ok {
		return
	}
	delete(b.held, name)
	b.used = Limits{
		CPUs:        b.used.CPUs - l.CPUs,
		MemoryBytes: b.used.MemoryBytes - l.MemoryBytes,
		DiskBytes:   b.used.DiskBytes - l.DiskBytes,
		PIDs:        b.used.PIDs - l.PIDs,
	}
}

// Remaining is what is left to reserve.
func (b *Budget) Remaining() Limits {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.remaining()
}

func (b *Budget) remaining() Limits {
	return Limits{
		CPUs:        b.total.CPUs - b.used.CPUs,
		MemoryBytes: b.total.MemoryBytes - b.used.MemoryBytes,
		DiskBytes:   b.total.DiskBytes - b.used.DiskBytes,
		PIDs:        b.total.PIDs - b.used.PIDs,
	}
}

// orShare returns want, or DefaultShare of total when want is zero.
func orShare[T float64 | int64](want, total T) T {
	if want != 0 {
		return want
	}
	return T(float64(total) * DefaultShare)
}
