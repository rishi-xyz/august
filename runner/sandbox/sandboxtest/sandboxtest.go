// Package sandboxtest is the conformance suite every sandbox provider must
// pass: the behavior the rest of August relies on, whichever provider runs
// the sandbox.
package sandboxtest

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/august-dev/august/runner/sandbox"
)

// Image is the small image the suite runs; it needs sh, cat, wget and httpd.
const Image = "busybox:1.37.0"

// Run runs the suite against p.
func Run(t *testing.T, p sandbox.Provider) {
	t.Helper()
	tests := map[string]func(*testing.T, sandbox.Provider){
		"exec":           testExec,
		"wait":           testWait,
		"exec timeout":   testExecTimeout,
		"network":        testNetwork,
		"no egress":      testNoEgress,
		"copy":           testCopy,
		"logs":           testLogs,
		"budget":         testBudget,
		"destroy":        testDestroy,
		"remove":         testRemove,
		"sweep":          testSweep,
		"invalid specs":  testInvalid,
		"foreign handle": testForeignContainer,
	}
	for name, fn := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fn(t, p)
		})
	}
}

// NewSandbox creates a sandbox with a fresh run ID, destroyed after the test.
func NewSandbox(t *testing.T, p sandbox.Provider, spec sandbox.Spec) sandbox.Sandbox {
	t.Helper()
	spec.RunID = "t-" + strings.ToLower(rand.Text())[:16]
	s, err := Waiting(p).Create(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Destroy(context.WithoutCancel(t.Context())); err != nil {
			t.Errorf("destroy: %v", err)
		}
	})
	return s
}

// capacityWait is how long Waiting waits for room. On a machine without the
// tests' images, other packages hold their networks while they download them.
const capacityWait = 5 * time.Minute

// Waiting wraps p so that Create waits while the host is at capacity:
// test packages run in parallel and can fill the host, as a busy runner
// would, and the runner requeues.
func Waiting(p sandbox.Provider) sandbox.Provider { return waiting{p} }

type waiting struct{ sandbox.Provider }

func (w waiting) Create(ctx context.Context, spec sandbox.Spec) (sandbox.Sandbox, error) {
	s, err := w.Provider.Create(ctx, spec)
	for deadline := time.Now().Add(capacityWait); errors.Is(err, sandbox.ErrCapacity) && time.Now().Before(deadline); {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
		s, err = w.Provider.Create(ctx, spec)
	}
	return s, err
}

// Sleeper starts a container from Image that runs until the sandbox ends.
func Sleeper(t *testing.T, s sandbox.Sandbox, name string) sandbox.Container {
	t.Helper()
	c, err := s.Start(t.Context(), sandbox.ContainerSpec{Name: name, Role: sandbox.RoleService, Image: Image, Cmd: []string{"sleep", "3600"}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Sh runs script with sh -c and returns its exit code, stdout and stderr.
func Sh(t *testing.T, s sandbox.Sandbox, c sandbox.Container, script string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	res, err := s.Exec(t.Context(), c, sandbox.ExecSpec{Cmd: []string{"sh", "-c", script}, Stdout: &out, Stderr: &errOut})
	if err != nil {
		t.Fatalf("exec %q: %v", script, err)
	}
	return res.ExitCode, out.String(), errOut.String()
}

// testWait checks that Wait returns the exit code, also of a container that
// already exited, and that Destroy ends a wait.
func testWait(t *testing.T, p sandbox.Provider) {
	s := NewSandbox(t, p, sandbox.Spec{})
	c, err := s.Start(t.Context(), sandbox.ContainerSpec{Name: "job", Role: sandbox.RoleApp, Image: Image, Cmd: []string{"sh", "-c", "exit 7"}})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if code, err := s.Wait(t.Context(), c); err != nil || code != 7 {
			t.Errorf("Wait = %d, %v; want 7", code, err)
		}
	}
	long := Sleeper(t, s, "long")
	// Destroy kills the container, so the wait may end with an exit code
	// or an error: either way, it must end.
	done := make(chan struct{})
	go func() { _, _ = s.Wait(t.Context(), long); close(done) }()
	time.Sleep(200 * time.Millisecond)
	if err := s.Destroy(t.Context()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Error("Destroy did not end a Wait")
	}
}

func testExec(t *testing.T, p sandbox.Provider) {
	s := NewSandbox(t, p, sandbox.Spec{})
	c := Sleeper(t, s, "box")
	if code, out, errOut := Sh(t, s, c, `echo "from $(pwd)"; echo oops >&2; exit 3`); code != 3 || out != "from /\n" || errOut != "oops\n" {
		t.Errorf("exec = %d %q %q, want 3, stdout and stderr apart", code, out, errOut)
	}
	var buf bytes.Buffer
	res, err := s.Exec(t.Context(), c, sandbox.ExecSpec{
		Cmd: []string{"sh", "-c", `echo "$GREETING from $(pwd)"; cat`}, Env: map[string]string{"GREETING": "hi"},
		WorkDir: "/tmp", Stdin: strings.NewReader("piped"), Stdout: &buf,
	})
	if err != nil || res.ExitCode != 0 || buf.String() != "hi from /tmp\npiped" {
		t.Errorf("exec with env, dir and stdin = %+v %q %v", res, buf.String(), err)
	}
}

func testExecTimeout(t *testing.T, p sandbox.Provider) {
	s := NewSandbox(t, p, sandbox.Spec{})
	c := Sleeper(t, s, "box")
	start := time.Now()
	res, err := s.Exec(t.Context(), c, sandbox.ExecSpec{Cmd: []string{"sleep", "30"}, Timeout: 500 * time.Millisecond})
	if err != nil || !res.TimedOut || time.Since(start) > 10*time.Second {
		t.Errorf("exec past its timeout = %+v, %v after %s", res, err, time.Since(start))
	}
}

// testNetwork checks that containers reach each other by name, and by the
// name browsers use.
func testNetwork(t *testing.T, p sandbox.Provider) {
	s := NewSandbox(t, p, sandbox.Spec{})
	web, err := s.Start(t.Context(), sandbox.ContainerSpec{
		Name: "web", Role: sandbox.RoleApp, Image: Image,
		Cmd: []string{"sh", "-c", "mkdir -p /www && echo hello > /www/index.html && httpd -f -p 8080 -h /www"},
	})
	if err != nil {
		t.Fatal(err)
	}
	agent := Sleeper(t, s, "agent")
	var out string
	for range 50 {
		var code int
		if code, out, _ = Sh(t, s, agent, "wget -q -T 2 -O - http://web:8080/"); code == 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if out != "hello\n" {
		t.Errorf("agent fetched %q from web, want hello", out)
	}
	if _, out, _ = Sh(t, s, agent, "wget -q -T 5 -O - http://"+web.Host()+":8080/"); out != "hello\n" {
		t.Errorf("agent fetched %q from %s, want hello", out, web.Host())
	}
}

// testNoEgress checks that a sandbox with no allowlist reaches nothing outside.
func testNoEgress(t *testing.T, p sandbox.Provider) {
	s := NewSandbox(t, p, sandbox.Spec{})
	c := Sleeper(t, s, "box")
	for _, target := range []string{"http://1.1.1.1/", "http://169.254.169.254/", "http://example.com/"} {
		if code, out, _ := Sh(t, s, c, "wget -q -T 3 -O - "+target); code == 0 {
			t.Errorf("reached %s from a sandbox without egress (%d bytes)", target, len(out))
		}
	}
}

func testCopy(t *testing.T, p sandbox.Provider) {
	s := NewSandbox(t, p, sandbox.Spec{})
	c := Sleeper(t, s, "box")
	var in bytes.Buffer
	tw := tar.NewWriter(&in)
	body := "copied in\n"
	if err := tw.WriteHeader(&tar.Header{Name: "note.txt", Mode: 0o644, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write([]byte(body))
	_ = tw.Close()
	if err := s.CopyIn(t.Context(), c, "/tmp", &in); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := Sh(t, s, c, "cat /tmp/note.txt && echo made > /tmp/out.txt"); code != 0 || out != body {
		t.Fatalf("file after CopyIn: %d %q", code, out)
	}
	rc, err := s.CopyOut(t.Context(), c, "/tmp/out.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	tr := tar.NewReader(rc)
	h, err := tr.Next()
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(tr)
	if h.Name != "out.txt" || string(got) != "made\n" {
		t.Errorf("CopyOut = %s %q", h.Name, got)
	}
}

func testLogs(t *testing.T, p sandbox.Provider) {
	s := NewSandbox(t, p, sandbox.Spec{})
	c, err := s.Start(t.Context(), sandbox.ContainerSpec{
		Name: "talker", Role: sandbox.RoleApp, Image: Image, Cmd: []string{"sh", "-c", "echo out; echo err >&2; sleep 3600"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got string
	for range 50 {
		rc, err := s.Logs(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		if got = string(b); strings.Contains(got, "out") && strings.Contains(got, "err") {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Errorf("logs = %q, want out and err", got)
}

func testBudget(t *testing.T, p sandbox.Provider) {
	s := NewSandbox(t, p, sandbox.Spec{Limits: sandbox.Limits{CPUs: 1, MemoryBytes: sandbox.GiB, DiskBytes: sandbox.GiB, PIDs: 256}})
	if _, err := s.Start(t.Context(), sandbox.ContainerSpec{
		Name: "big", Role: sandbox.RoleApp, Image: Image, Cmd: []string{"sleep", "3600"}, Limits: sandbox.Limits{CPUs: 1, MemoryBytes: sandbox.GiB},
	}); err != nil {
		t.Fatal(err)
	}
	_, err := s.Start(t.Context(), sandbox.ContainerSpec{Name: "more", Role: sandbox.RoleService, Image: Image, Cmd: []string{"sleep", "3600"}})
	if !errors.Is(err, sandbox.ErrOverBudget) {
		t.Errorf("start past the budget: %v, want ErrOverBudget", err)
	}
}

func testDestroy(t *testing.T, p sandbox.Provider) {
	s := NewSandbox(t, p, sandbox.Spec{})
	c := Sleeper(t, s, "box")
	if err := s.Destroy(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := s.Destroy(t.Context()); err != nil {
		t.Errorf("second Destroy: %v", err)
	}
	if _, err := s.Exec(t.Context(), c, sandbox.ExecSpec{Cmd: []string{"true"}}); !errors.Is(err, sandbox.ErrDestroyed) {
		t.Errorf("exec after destroy: %v", err)
	}
	if _, err := s.Start(t.Context(), sandbox.ContainerSpec{Name: "late", Role: sandbox.RoleApp, Image: Image}); !errors.Is(err, sandbox.ErrDestroyed) {
		t.Errorf("start after destroy: %v", err)
	}
}

// testRemove checks that a removed container is gone and its budget back.
func testRemove(t *testing.T, p sandbox.Provider) {
	s := NewSandbox(t, p, sandbox.Spec{Limits: sandbox.Limits{CPUs: 1, MemoryBytes: sandbox.GiB, DiskBytes: sandbox.GiB, PIDs: 256}})
	all := sandbox.Limits{CPUs: 1, MemoryBytes: sandbox.GiB, PIDs: 256}
	c, err := s.Start(t.Context(), sandbox.ContainerSpec{Name: "first", Role: sandbox.RoleApp, Image: Image, Cmd: []string{"sleep", "3600"}, Limits: all})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Exec(t.Context(), c, sandbox.ExecSpec{Cmd: []string{"true"}}); !errors.Is(err, sandbox.ErrInvalid) {
		t.Errorf("exec in a removed container: %v, want ErrInvalid", err)
	}
	if _, err := s.Start(t.Context(), sandbox.ContainerSpec{Name: "first", Role: sandbox.RoleApp, Image: Image, Cmd: []string{"sleep", "3600"}, Limits: all}); err != nil {
		t.Errorf("start with the removed container's budget and name: %v", err)
	}
}

// testSweep checks that an expired sandbox is destroyed by Sweep, as after
// a runner crash, and a live one is left alone.
func testSweep(t *testing.T, p sandbox.Provider) {
	expired := NewSandbox(t, p, sandbox.Spec{TTL: time.Second})
	c := Sleeper(t, expired, "box")
	live := NewSandbox(t, p, sandbox.Spec{})
	other := Sleeper(t, live, "box")
	time.Sleep(2 * time.Second)
	if _, err := p.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err := expired.Exec(t.Context(), c, sandbox.ExecSpec{Cmd: []string{"true"}, Stderr: &buf}); err == nil {
		t.Error("exec in a swept sandbox succeeded")
	}
	if code, _, _ := Sh(t, live, other, "true"); code != 0 {
		t.Error("Sweep broke a live sandbox")
	}
}

func testInvalid(t *testing.T, p sandbox.Provider) {
	if _, err := p.Create(t.Context(), sandbox.Spec{RunID: "Bad ID"}); !errors.Is(err, sandbox.ErrInvalid) {
		t.Errorf("bad run ID: %v", err)
	}
	s := NewSandbox(t, p, sandbox.Spec{})
	if _, err := s.Start(t.Context(), sandbox.ContainerSpec{Name: "x_y", Role: sandbox.RoleApp, Image: Image}); !errors.Is(err, sandbox.ErrInvalid) {
		t.Errorf("bad container name: %v", err)
	}
}

// testForeignContainer checks that a sandbox refuses another's container.
func testForeignContainer(t *testing.T, p sandbox.Provider) {
	a, b := NewSandbox(t, p, sandbox.Spec{}), NewSandbox(t, p, sandbox.Spec{})
	c := Sleeper(t, a, "box")
	if _, err := b.Exec(t.Context(), c, sandbox.ExecSpec{Cmd: []string{"true"}}); !errors.Is(err, sandbox.ErrInvalid) {
		t.Errorf("exec of another sandbox's container: %v, want ErrInvalid", err)
	}
}
