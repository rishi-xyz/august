package sandbox

import (
	"errors"
	"testing"
	"time"
)

func TestSpecDefaultsAndValidate(t *testing.T) {
	t.Parallel()
	ok := Spec{RunID: "0190a6a0-0000-7000-8000-000000000001", Egress: []string{"api.stripe.com", "*.example.com"}}.WithDefaults()
	if ok.Limits != DefaultLimits || ok.TTL != DefaultTTL || len(ok.ScanEgress) != 1 || ok.ScanEgress[0] != "api.osv.dev" {
		t.Errorf("defaults = %+v", ok)
	}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid spec: %v", err)
	}
	bad := map[string]func(*Spec){
		"run ID with capitals": func(s *Spec) { s.RunID = "Run" },
		"zero memory":          func(s *Spec) { s.Limits.MemoryBytes = 0 },
		"TTL too long":         func(s *Spec) { s.TTL = MaxTTL + time.Second },
		"unknown runtime":      func(s *Spec) { s.Runtime = "kata" },
		"metadata IP":          func(s *Spec) { s.Egress = []string{"169.254.169.254"} },
		"IPv6 literal":         func(s *Spec) { s.Egress = []string{"[::1]"} },
		"host with port":       func(s *Spec) { s.Egress = []string{"example.com:443"} },
		"bare wildcard":        func(s *Spec) { s.Egress = []string{"*"} },
		"inner wildcard":       func(s *Spec) { s.Egress = []string{"a.*.example.com"} },
		"single label":         func(s *Spec) { s.Egress = []string{"localhost"} },
		"label with space":     func(s *Spec) { s.Labels = map[string]string{"a b": "x"} },
		"scan egress IP":       func(s *Spec) { s.ScanEgress = []string{"10.0.0.1"} },
	}
	for name, mutate := range bad {
		s := ok.WithDefaults()
		mutate(&s)
		if err := s.Validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: Validate = %v, want ErrInvalid", name, err)
		}
	}
	// WithDefaults copies, so mutating the copy left ok alone.
	if len(ok.Egress) != 2 || ok.Labels != nil {
		t.Errorf("WithDefaults aliased the original: %+v", ok)
	}
}

func TestContainerSpecValidate(t *testing.T) {
	t.Parallel()
	ok := ContainerSpec{Name: "app", Role: RoleApp, Image: "node:24", Env: map[string]string{"PORT": "3000"}}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid: %v", err)
	}
	bad := map[string]func(*ContainerSpec){
		"name with underscore": func(c *ContainerSpec) { c.Name = "my_app" },
		"name ends in dash":    func(c *ContainerSpec) { c.Name = "app-" },
		"one-letter name":      func(c *ContainerSpec) { c.Name = "a" },
		"unknown role":         func(c *ContainerSpec) { c.Role = "root" },
		"no image":             func(c *ContainerSpec) { c.Image = " " },
		"negative CPUs":        func(c *ContainerSpec) { c.Limits.CPUs = -1 },
		"env name with =":      func(c *ContainerSpec) { c.Env = map[string]string{"A=B": "c"} },
	}
	for name, mutate := range bad {
		c := ok
		mutate(&c)
		if err := c.Validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: Validate = %v, want ErrInvalid", name, err)
		}
	}
}

func TestBudget(t *testing.T) {
	t.Parallel()
	b := NewBudget(Limits{CPUs: 4, MemoryBytes: 8 * GiB, DiskBytes: 20 * GiB, PIDs: 4096})
	app, err := b.Reserve("app", Limits{CPUs: 2, MemoryBytes: 4 * GiB})
	if err != nil {
		t.Fatal(err)
	}
	if want := (Limits{CPUs: 2, MemoryBytes: 4 * GiB, DiskBytes: 5 * GiB, PIDs: 1024}); app != want {
		t.Errorf("app limits = %+v, want %+v (zero fields take a quarter)", app, want)
	}
	if _, err := b.Reserve("app", Limits{}); !errors.Is(err, ErrInvalid) {
		t.Errorf("same name twice: %v", err)
	}
	if _, err := b.Reserve("db", Limits{}); err != nil {
		t.Fatal(err)
	}
	// 3 CPUs used; the agent asks for 2.
	if _, err := b.Reserve("agent", Limits{CPUs: 2}); !errors.Is(err, ErrOverBudget) {
		t.Errorf("over budget: %v", err)
	}
	b.Release("db")
	b.Release("unknown")
	if _, err := b.Reserve("agent", Limits{CPUs: 2}); err != nil {
		t.Errorf("after release: %v", err)
	}
	if r := b.Remaining(); r.CPUs != 0 || r.MemoryBytes != 2*GiB {
		t.Errorf("remaining = %+v", r)
	}
}
