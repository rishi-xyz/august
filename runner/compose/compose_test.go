package compose

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

const example = `
services:
  web:
    build:
      context: ./app
      dockerfile: docker/Dockerfile
      args: [NODE_ENV=test]
    command: npm run start
    environment:
      DATABASE_URL: postgres://u:${DB_PASSWORD:-secret}@db:5432/app
      LITERAL: $$HOME
    ports: ["3000:3000"]
    volumes: [".:/app"]
    depends_on:
      db: { condition: service_healthy }
      cache: { condition: service_started }
  db:
    image: postgres:16
    environment: [POSTGRES_PASSWORD=secret]
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U u"]
      interval: 2s
      retries: 5
  cache:
    image: redis:7
    command: ["redis-server", "--save", ""]
  debug:
    image: busybox
    profiles: [debug]
`

func parseExample(t *testing.T) *File {
	t.Helper()
	f, err := Parse([]byte(example), "deploy", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestParse(t *testing.T) {
	t.Parallel()
	f := parseExample(t)
	web := f.Services["web"]
	if web.Build == nil || web.Build.Context != "deploy/app" || web.Build.Dockerfile != "docker/Dockerfile" || web.Build.Args["NODE_ENV"] != "test" {
		t.Errorf("web.build = %+v", web.Build)
	}
	if !slices.Equal(web.Command, []string{"npm", "run", "start"}) || web.Ports[0] != "3000:3000" {
		t.Errorf("web = %+v", web)
	}
	if got := web.Environment["DATABASE_URL"]; got != "postgres://u:secret@db:5432/app" {
		t.Errorf("interpolated default = %q", got)
	}
	if got := web.Environment["LITERAL"]; got != "$HOME" {
		t.Errorf("$$ = %q", got)
	}
	want := []Dependency{{Service: "cache"}, {Service: "db", Healthy: true}}
	if !reflect.DeepEqual(web.DependsOn, want) {
		t.Errorf("depends_on = %+v", web.DependsOn)
	}
}

func TestParseOtherServices(t *testing.T) {
	t.Parallel()
	f := parseExample(t)
	db := f.Services["db"]
	if h := db.Healthcheck; h == nil || !slices.Equal(h.Test, []string{"sh", "-c", "pg_isready -U u"}) || h.Interval != 2*time.Second || h.Retries != 5 {
		t.Errorf("db.healthcheck = %+v", db.Healthcheck)
	}
	if db.Environment["POSTGRES_PASSWORD"] != "secret" || !slices.Equal(f.Services["cache"].Command, []string{"redis-server", "--save", ""}) {
		t.Errorf("db or cache = %+v %+v", db, f.Services["cache"])
	}
	if _, ok := f.Services["debug"]; ok {
		t.Error("a service with profiles was kept")
	}
	if !slices.Contains(f.Ignored, "web.volumes") {
		t.Errorf("ignored = %v", f.Ignored)
	}
	order, _ := f.Order()
	if !slices.Equal(order, []string{"cache", "db", "web"}) {
		t.Errorf("order = %v", order)
	}
}

func TestParseInterpolatesFromEnv(t *testing.T) {
	t.Parallel()
	f, err := Parse([]byte("services:\n  aa:\n    image: app:${TAG}\n    environment: {X: \"${MISSING-d}\", Y: \"${EMPTY:-e}\", Z: \"${EMPTY-z}\"}\n"), ".", map[string]string{"TAG": "1", "EMPTY": ""})
	if err != nil {
		t.Fatal(err)
	}
	a := f.Services["aa"]
	if a.Image != "app:1" || a.Environment["X"] != "d" || a.Environment["Y"] != "e" || a.Environment["Z"] != "" {
		t.Errorf("a = %+v", a)
	}
}

func TestParseRefuses(t *testing.T) {
	t.Parallel()
	for yaml, want := range map[string]string{
		"services:\n  aa:\n    build: ../outside\n":                                                         "inside the repository",
		"services:\n  aa:\n    build: https://github.com/x/y.git\n":                                         "remote context",
		"services:\n  aa:\n    build: {context: ., dockerfile: ../../Dockerfile}\n":                         "inside the repository",
		"services:\n  aa:\n    image: x\n    depends_on: [bb]\n":                                            `"bb", which is not a service`,
		"services:\n  aa:\n    image: x\n    depends_on: [bb]\n  bb:\n    image: x\n    depends_on: [aa]\n": "cycle",
		"services:\n  My_App:\n    image: x\n":                                                              "host names",
		"services:\n  aa:\n    environment: {}\n":                                                           "image or a build",
		"services: {}\n": "no services",
		"services:\n  aa:\n    image: x\n    healthcheck: {test: [\"BOGUS\"]}\n": "test must be",
	} {
		if _, err := Parse([]byte(yaml), ".", nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) = %v, want %q", yaml, err, want)
		}
	}
}
