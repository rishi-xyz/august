package build

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/august-dev/august/runner/repo"
	"github.com/august-dev/august/runner/sandbox"
	"github.com/august-dev/august/runner/sandbox/docker"
	"github.com/august-dev/august/runner/sandbox/docker/dockertest"
	"github.com/august-dev/august/runner/sandbox/sandboxtest"
)

// checkout writes files into a directory and returns it as a build context.
func checkout(t *testing.T, files map[string]string) Request {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	rc := repo.Tar(root, "ctx", builderUID, builderUID)
	t.Cleanup(func() { _ = rc.Close() })
	return Request{Context: rc, Dockerfile: "Dockerfile"}
}

func provider(t *testing.T) sandbox.Provider {
	t.Helper()
	p, err := docker.New(t.Context(), docker.Options{EgressImage: dockertest.RunnerImage(t)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return p
}

// TestDockerfile builds an image in the sandbox and runs it. It needs the
// internet: the base image comes from Docker Hub through the build proxy.
func TestDockerfile(t *testing.T) {
	t.Parallel()
	s := sandboxtest.NewSandbox(t, provider(t), sandbox.Spec{})
	req := checkout(t, map[string]string{
		"msg.txt": "built in the sandbox\n",
		"Dockerfile": "FROM busybox:1.37.0\nCOPY msg.txt /msg\n" +
			"RUN ! wget -q -T 5 -O /dev/null http://example.org/ && echo blocked > /egress\n" +
			"CMD [\"sleep\", \"3600\"]\n",
	})
	ref, err := Dockerfile(t.Context(), s, req)
	if err != nil {
		var be *Error
		if errors.As(err, &be) {
			t.Fatalf("%v\n%s", err, be.Log)
		}
		t.Fatal(err)
	}
	app, err := s.Start(t.Context(), sandbox.ContainerSpec{Name: "app", Role: sandbox.RoleApp, Image: ref})
	if err != nil {
		t.Fatal(err)
	}
	if code, out, _ := sandboxtest.Sh(t, s, app, "cat /msg /egress"); code != 0 || out != "built in the sandbox\nblocked\n" {
		t.Errorf("built image: %d %q; want the copied file and a build step that could not reach example.org", code, out)
	}
	if code, _, _ := sandboxtest.Sh(t, s, app, "wget -q -T 5 -O /dev/null http://registry-1.docker.io/v2/"); code == 0 {
		t.Error("the app reached a registry after the build")
	}
}

func TestDockerfileFailure(t *testing.T) {
	t.Parallel()
	s := sandboxtest.NewSandbox(t, provider(t), sandbox.Spec{})
	req := checkout(t, map[string]string{"Dockerfile": "FROM busybox:1.37.0\nRUN echo about to fail && exit 3\n"})
	_, err := Dockerfile(t.Context(), s, req)
	var be *Error
	if !errors.As(err, &be) {
		t.Fatalf("err = %v, want *Error", err)
	}
	b := be.Blocker("Dockerfile")
	if b.Step != "build" || !strings.Contains(b.Logs, "about to fail") || !strings.Contains(b.Detail, "exit code: 3") {
		t.Errorf("blocker = %+v", b)
	}
	req.Dockerfile = "../outside/Dockerfile"
	if _, err := Dockerfile(t.Context(), s, req); !errors.As(err, &be) {
		t.Errorf("a Dockerfile outside the repository: %v", err)
	}
}

func TestCappedKeepsTheEnd(t *testing.T) {
	t.Parallel()
	c := &capped{max: 10}
	for range 100 {
		_, _ = c.Write([]byte("abcdefghij"))
	}
	_, _ = c.Write([]byte("END"))
	if got := c.String(); len(got) != 10 || !strings.HasSuffix(got, "END") {
		t.Errorf("capped = %q", got)
	}
}
