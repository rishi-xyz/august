package detect

import (
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/august-dev/august/runner/config"
)

func files(m map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, body := range m {
		fsys[name] = &fstest.MapFile{Data: []byte(body)}
	}
	return fsys
}

func TestDetect(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		files    map[string]string
		build    config.Build
		port     int
		start    string
		services []string
		setup    []string
	}{
		{
			name: "next with prisma on postgres, pnpm",
			files: map[string]string{
				"package.json":         `{"scripts":{"dev":"next dev","start":"next start"},"dependencies":{"next":"15","@prisma/client":"6","nodemailer":"6"}}`,
				"pnpm-lock.yaml":       "",
				"prisma/schema.prisma": "datasource db {\n  provider = \"postgresql\"\n}",
			},
			build: config.Build{Preset: "node"}, port: 3000, start: "pnpm run start",
			services: []string{"mailpit", "postgres"}, setup: []string{"pnpm exec prisma migrate deploy"},
		},
		{
			name:  "vite with only a dev script, npm",
			files: map[string]string{"package.json": `{"scripts":{"dev":"vite"},"devDependencies":{"vite":"7","ioredis":"5"}}`},
			build: config.Build{Preset: "node"}, port: 5173, start: "npm run dev", services: []string{"redis"},
		},
		{
			name:  "django with psycopg",
			files: map[string]string{"manage.py": "", "requirements.txt": "Django==5.2\npsycopg[binary]==3.2\n"},
			build: config.Build{Preset: "python"}, port: 8000, start: "python manage.py runserver 0.0.0.0:8000",
			services: []string{"postgres"}, setup: []string{"python manage.py migrate --noinput"},
		},
		{
			name:  "rails with pg",
			files: map[string]string{"Gemfile": "gem \"rails\", \"~> 8.0\"\ngem \"pg\"\n"},
			build: config.Build{Preset: "ruby"}, port: 3000, start: "bin/rails server -b 0.0.0.0 -p 3000",
			services: []string{"postgres"}, setup: []string{"bin/rails db:prepare"},
		},
		{
			name:  "go service with a Dockerfile",
			files: map[string]string{"go.mod": "module x\nrequire github.com/jackc/pgx/v5 v5.7.0\n", "Dockerfile": "FROM golang\nexpose 9090\n"},
			build: config.Build{Dockerfile: "Dockerfile"}, port: 9090, services: []string{"postgres"},
		},
		{
			name: "compose picks the built service with ports",
			files: map[string]string{
				"package.json":       `{"dependencies":{"express":"5"}}`,
				"docker-compose.yml": "services:\n  db:\n    image: postgres\n    ports: [\"5432:5432\"]\n  web:\n    build: .\n    ports: [\"8080:3000/tcp\"]\n",
			},
			build: config.Build{Compose: "docker-compose.yml", Service: "web"}, port: 3000,
		},
		{name: "nothing recognizable", files: map[string]string{"README.md": "hi"}},
		{name: "broken package.json", files: map[string]string{"package.json": "{"}, build: config.Build{Preset: "node"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := Detect(files(tt.files))
			c := r.Config
			if c.App.Build != tt.build || c.App.Port != tt.port || c.App.Start != tt.start {
				t.Errorf("app = %+v", c.App)
			}
			got := make([]string, 0, len(c.Services))
			for s := range c.Services {
				got = append(got, s)
			}
			slices.Sort(got)
			if !slices.Equal(got, tt.services) && (len(got) != 0 || len(tt.services) != 0) {
				t.Errorf("services = %v, want %v", got, tt.services)
			}
			if !slices.Equal(c.Setup, tt.setup) {
				t.Errorf("setup = %v, want %v", c.Setup, tt.setup)
			}
			for _, reason := range r.Reasons {
				if reason.Evidence == "" {
					t.Errorf("reason without evidence: %+v", reason)
				}
			}
		})
	}
}

func TestResolve(t *testing.T) {
	t.Parallel()
	detected := Detect(files(map[string]string{
		"package.json": `{"scripts":{"start":"next start"},"dependencies":{"next":"15","redis":"4"}}`,
	}))
	file := &config.Config{
		Version:  1,
		App:      config.App{Port: 4000, Env: map[string]string{"NODE_ENV": "test"}},
		Services: map[string]config.Service{"postgres": {Version: "16"}},
	}
	c, reasons := Resolve(detected, file)
	if c.App.Port != 4000 || c.App.Start != "npm run start" || c.App.Build.Preset != "node" || c.App.Env["NODE_ENV"] != "test" {
		t.Errorf("app = %+v", c.App)
	}
	if _, ok := c.Services["redis"]; ok || c.Services["postgres"].Version != "16" {
		t.Errorf("services = %v, want the file's section only", c.Services)
	}
	if c.App.Health.Path != "/" || time.Duration(c.App.Health.Timeout) != DefaultHealthTimeout || time.Duration(c.Limits.Timeout) != DefaultRunTimeout {
		t.Errorf("defaults = %+v %+v", c.App.Health, c.Limits)
	}
	for _, r := range reasons {
		if r.Field == "app.port" || r.Field == "services.redis" {
			t.Errorf("a reason for a value the file overrode: %+v", r)
		}
	}
	if c2, _ := Resolve(detected, nil); c2.App.Port != 3000 {
		t.Errorf("without a file, port = %d", c2.App.Port)
	}
}

// TestDetectedConfigValidates checks that detection never produces a config
// that august.yml validation would reject.
func TestDetectedConfigValidates(t *testing.T) {
	t.Parallel()
	c, _ := Resolve(Detect(files(map[string]string{"manage.py": "", "requirements.txt": "django\nredis\n"})), nil)
	if ps := c.Validate(); len(ps) > 0 {
		t.Errorf("detected config is invalid: %v", ps)
	}
}
