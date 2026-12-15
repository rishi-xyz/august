package detect

import (
	"encoding/json"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/august-dev/august/runner/compose"
	"github.com/august-dev/august/runner/config"
)

// devcontainerFiles are where a dev container is defined, in the order the
// Dev Containers spec looks.
var devcontainerFiles = []string{".devcontainer/devcontainer.json", ".devcontainer.json"}

// devcontainer is the part of devcontainer.json detection reads. It
// describes an editing environment, so only what also holds for a test run
// is used: the port the app is reached on, and the databases beside it. Its
// image or Dockerfile is not the app (the code is mounted, nothing starts
// it), and postCreateCommand installs dependencies, which the build already
// did and which would fail in a sandbox without egress.
type devcontainer struct {
	// ForwardPorts are numbers, or "service:port" strings for other containers.
	ForwardPorts      []any           `json:"forwardPorts"`
	DockerComposeFile json.RawMessage `json:"dockerComposeFile"` // a path or a list
	Service           string          `json:"service"`
}

// devcontainer fills in what the repository's own files left unknown.
func (d *detector) devcontainer() {
	for _, name := range devcontainerFiles {
		b := d.read(name)
		if b == nil {
			continue
		}
		var dc devcontainer
		if !parseJSON(jsonc(b), &dc) {
			return
		}
		if d.r.Config.App.Port == 0 {
			if port := firstPort(dc.ForwardPorts); port != 0 {
				d.r.Config.App.Port = port
				d.set("app.port", strconv.Itoa(port), "forwardPorts in "+name)
			}
		}
		for _, file := range composeFiles(dc.DockerComposeFile) {
			d.devServices(path.Join(path.Dir(name), file), dc.Service)
		}
		return
	}
}

// devServices adds the preset services that the dev container's compose
// file runs beside the editing container (self).
func (d *detector) devServices(file, self string) {
	b := d.read(file)
	if b == nil {
		return
	}
	f, err := compose.Parse(b, path.Dir(file), nil)
	if err != nil {
		return
	}
	for name, s := range f.Services {
		if kind := imageKind(s.Image); name != self && kind != "" {
			d.service(kind, "image "+s.Image+" in "+file)
		}
	}
}

// imageKind is the preset service an image runs, or "": "postgres:16" and
// "docker.io/library/postgres" are postgres, "axllent/mailpit" is mailpit.
func imageKind(image string) string {
	name, _, _ := strings.Cut(image, "@")
	if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		name = name[:i]
	}
	kind := path.Base(name)
	if kind == "oidc" || !slices.Contains(config.ServiceKind, kind) {
		return "" // oidc is August's own mock, never an image
	}
	return kind
}

// firstPort is the first numeric forwarded port.
func firstPort(ports []any) int {
	for _, p := range ports {
		if n, ok := p.(float64); ok && n >= 1 && n <= 65535 && n == float64(int(n)) {
			return int(n)
		}
	}
	return 0
}

// composeFiles reads dockerComposeFile: one path or a list.
func composeFiles(raw json.RawMessage) []string {
	var one string
	if json.Unmarshal(raw, &one) == nil && one != "" {
		return []string{one}
	}
	var many []string
	_ = json.Unmarshal(raw, &many) // anything else: no files
	return many
}

// jsonc turns JSON with comments and trailing commas (devcontainer.json's
// dialect) into JSON.
func jsonc(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		switch c := b[i]; {
		case c == '"':
			end := stringEnd(b, i)
			out = append(out, b[i:end]...)
			i = end - 1
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			for i < len(b) && b[i] != '\n' {
				i++
			}
			i--
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			end := strings.Index(string(b[i+2:]), "*/")
			if end < 0 {
				return out
			}
			i += end + 3
		case c == ']' || c == '}':
			out = trimComma(out)
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}

// stringEnd is the index just past the JSON string starting at b[start].
func stringEnd(b []byte, start int) int {
	for i := start + 1; i < len(b); i++ {
		switch b[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(b)
}

// trimComma drops a trailing comma (and the space after it) before a
// closing bracket.
func trimComma(out []byte) []byte {
	j := len(out)
	for j > 0 && strings.ContainsRune(" \t\r\n", rune(out[j-1])) {
		j--
	}
	if j > 0 && out[j-1] == ',' {
		return append(out[:j-1], out[j:]...)
	}
	return out
}
