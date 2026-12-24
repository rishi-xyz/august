package repo

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// TestDockerIgnore: what the build would skip is not copied to it, and what
// it cannot do without always is.
func TestDockerIgnore(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, dir, dockerfile, files string
		ignore                       map[string]string
		more                         []string
		want                         string
	}{
		{
			name: "no ignore file", dockerfile: "Dockerfile", files: "Dockerfile a/node_modules/x b",
			want: "Dockerfile a/node_modules/x b",
		},
		{
			name: "directories, wildcards and the build's own files", dockerfile: "docker/Dockerfile",
			files:  "docker/Dockerfile docker/other node_modules/x/y web/node_modules/z web/.env web/a",
			ignore: map[string]string{".dockerignore": "# c\nnode_modules\n**/.env*\ndocker\n.dockerignore\n"},
			want:   ".dockerignore docker/Dockerfile web/a web/node_modules/z",
		},
		{
			name: "exceptions", dockerfile: "Dockerfile", files: "Dockerfile dist/a dist/keep/b src/c",
			ignore: map[string]string{".dockerignore": "*\n!dist/keep\n"},
			want:   ".dockerignore Dockerfile dist/keep/b",
		},
		{
			name: "a Dockerfile's own ignore file wins", dockerfile: "Dockerfile", files: "Dockerfile a b",
			ignore: map[string]string{".dockerignore": "a\n", "Dockerfile.dockerignore": "b\n"},
			want:   ".dockerignore Dockerfile Dockerfile.dockerignore a",
		},
		{
			name: "a context below the root", dir: "web", dockerfile: "web/Dockerfile", files: "a web/Dockerfile web/a web/b",
			ignore: map[string]string{"web/.dockerignore": "a\n"},
			want:   "a web/.dockerignore web/Dockerfile web/b",
		},
		{
			name: "a preset's own patterns", dockerfile: ".august.Dockerfile", files: "a web/node_modules/x node_modules/y",
			more: []string{"**/node_modules"}, want: "a",
		},
		{
			name: "a wrong pattern is left to the build", dockerfile: "Dockerfile", files: "Dockerfile a",
			ignore: map[string]string{".dockerignore": "a\n[\n"}, want: ".dockerignore Dockerfile a",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for f := range strings.FieldsSeq(tt.files) {
				write(t, dir, f, f)
			}
			for f, body := range tt.ignore {
				write(t, dir, f, body)
			}
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = root.Close() }()
			var got []string
			for name := range headers(t, Tar(root, "", 1, 1, nil, DockerIgnore(root, tt.dir, tt.dockerfile, tt.more...))) {
				if !strings.HasSuffix(name, "/") {
					got = append(got, name)
				}
			}
			slices.Sort(got)
			if g := strings.Join(got, " "); g != tt.want {
				t.Errorf("archived %q, want %q", g, tt.want)
			}
		})
	}
}
