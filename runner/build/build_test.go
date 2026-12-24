package build

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/detect"
	"github.com/august-dev/august/runner/sandbox"
	"github.com/august-dev/august/runner/sandbox/sandboxtest"
	"github.com/august-dev/august/runner/testbox"
)

// checkout writes files into a directory and prepares it for building as
// the runner would: detected, resolved with file (an august.yml, or nil)
// and turned into a Request.
func checkout(t *testing.T, files map[string]string, file *config.Config) Request {
	t.Helper()
	root := testbox.Checkout(t, files)
	c, _ := detect.Resolve(detect.Detect(root.FS()), file)
	req, err := Prepare(root, c)
	if err != nil {
		t.Fatal(err)
	}
	if rc, ok := req.Context.(io.Closer); ok {
		t.Cleanup(func() { _ = rc.Close() })
	}
	return req
}

// buildAndStart builds req and starts the image as the app, failing the
// test with BuildKit's log on a build error.
func buildAndStart(t *testing.T, s sandbox.Sandbox, req Request) sandbox.Container {
	t.Helper()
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
	return app
}

// TestDockerfile builds an image in the sandbox and runs it. It needs the
// internet: the base image comes from Docker Hub through the build proxy.
func TestDockerfile(t *testing.T) {
	t.Parallel()
	s := testbox.New(t, sandbox.Spec{})
	req := checkout(t, map[string]string{
		"msg.txt": "built in the sandbox\n",
		"Dockerfile": "FROM busybox:1.37.0\nCOPY msg.txt /msg\n" +
			"RUN wget -q -T 20 -O /dev/null http://dl-cdn.alpinelinux.org/alpine/ && echo registry > /egress\n" +
			"RUN ! wget -T 5 -O /dev/null http://example.org/ 2> /log && grep -q ' 403 ' /log && echo blocked >> /egress\n" +
			"CMD [\"sleep\", \"3600\"]\n",
	}, nil)
	app := buildAndStart(t, s, req)
	if code, out, _ := sandboxtest.Sh(t, s, app, "cat /msg /egress"); code != 0 || out != "built in the sandbox\nregistry\nblocked\n" {
		t.Errorf("built image: %d %q; want the copied file, a build step that reached a registry, and one the proxy kept from example.org", code, out)
	}
	if code, _, _ := sandboxtest.Sh(t, s, app, "wget -q -T 5 -O /dev/null http://registry-1.docker.io/v2/"); code == 0 {
		t.Error("the app reached a registry after the build")
	}
}

func TestDockerfileFailure(t *testing.T) {
	t.Parallel()
	s := testbox.New(t, sandbox.Spec{})
	req := checkout(t, map[string]string{"Dockerfile": "FROM busybox:1.37.0\nRUN echo about to fail && exit 3\n"}, nil)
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

// TestBlockerDiskFull: a full disk is not blamed on the Dockerfile.
func TestBlockerDiskFull(t *testing.T) {
	t.Parallel()
	b := (&Error{Reason: "failed to solve: mkdir /home/user/new-1: no space left on device"}).Blocker("Dockerfile")
	if !strings.Contains(b.Title, "disk filled up") || strings.Contains(b.SuggestedFix, "Dockerfile") {
		t.Errorf("blocker = %+v", b)
	}
}

// TestPull pulls an image through the builder: it runs under the sandbox's
// own name, and a reference that could inject build steps is refused.
func TestPull(t *testing.T) {
	t.Parallel()
	s := testbox.New(t, sandbox.Spec{})
	ref, err := Pull(t.Context(), s, "busybox:1.37.0")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ref, "august-run-") {
		t.Errorf("ref = %s, want a sandbox-scoped name", ref)
	}
	c, err := s.Start(t.Context(), sandbox.ContainerSpec{Name: "pulled", Role: sandbox.RoleService, Image: ref, Cmd: []string{"sleep", "60"}})
	if err != nil || c.ID == "" {
		t.Fatalf("start the pulled image: %v", err)
	}
	var be *Error
	if _, err := Pull(t.Context(), s, "busybox\nRUN echo injected"); !errors.As(err, &be) {
		t.Errorf("an image with a newline: %v", err)
	}
}
