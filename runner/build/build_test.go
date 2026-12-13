package build

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/detect"
	"github.com/august-dev/august/runner/sandbox"
	"github.com/august-dev/august/runner/sandbox/docker"
	"github.com/august-dev/august/runner/sandbox/docker/dockertest"
	"github.com/august-dev/august/runner/sandbox/sandboxtest"
)

// checkout writes files into a directory and prepares it for building as
// the runner would: detected, resolved with file (an august.yml, or nil)
// and turned into a Request.
func checkout(t *testing.T, files map[string]string, file *config.Config) Request {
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
	}, nil)
	app := buildAndStart(t, s, req)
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

// TestPreset builds a Node app with no Dockerfile from its preset and
// checks the app serves on the detected port.
func TestPreset(t *testing.T) {
	t.Parallel()
	s := sandboxtest.NewSandbox(t, provider(t), sandbox.Spec{})
	req := checkout(t, map[string]string{
		"package.json":      `{"name":"app","scripts":{"start":"node server.js"}}`,
		"package-lock.json": `{"name":"app","lockfileVersion":3,"requires":true,"packages":{"":{"name":"app"}}}`,
		"server.js":         `require("http").createServer((_, r) => r.end("hello from the preset")).listen(process.env.PORT)`,
	}, &config.Config{Version: config.Version, App: config.App{Port: 3000}})
	if req.Dockerfile != detect.PresetDockerfile {
		t.Fatalf("dockerfile = %q, want the generated one", req.Dockerfile)
	}
	app := buildAndStart(t, s, req)
	probe := `for i in $(seq 50); do node -e 'fetch("http://localhost:3000").then(r=>r.text()).then(t=>{console.log(t);process.exit(0)}).catch(()=>process.exit(1))' && exit 0; sleep 0.2; done; exit 1`
	if code, out, _ := sandboxtest.Sh(t, s, app, probe); code != 0 || strings.TrimSpace(out) != "hello from the preset" {
		t.Errorf("preset app: %d %q", code, out)
	}
}
