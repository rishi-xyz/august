// Package apitest holds test helpers for the API contract, api/openapi.yaml,
// shared by the backend and runner modules.
package apitest

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"go.yaml.in/yaml/v4"
)

// load decodes api/openapi.yaml into v.
func load(t testing.TB, v any) {
	t.Helper()
	_, self, _, _ := runtime.Caller(0)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(self), "..", "..", "api", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}

// Enum returns the enum values of components.schemas[schema] in
// api/openapi.yaml, in order. Drift tests compare Go and SQL enums with it.
func Enum(t testing.TB, schema string) []string {
	t.Helper()
	var spec struct {
		Components struct {
			Schemas map[string]struct {
				Enum []string `yaml:"enum"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	load(t, &spec)
	values := spec.Components.Schemas[schema].Enum
	if len(values) == 0 {
		t.Fatalf("OpenAPI schema %s has no enum", schema)
	}
	return values
}

// Param is an operation's parameter as api/openapi.yaml declares it.
type Param struct {
	Name     string `yaml:"name"`
	In       string `yaml:"in"`
	Required bool   `yaml:"required"`
	Schema   struct {
		Ref string `yaml:"$ref"`
	} `yaml:"schema"`
}

// Operation returns the ID and own parameters (not the path's) of method
// (lowercase, e.g. "post") on path in api/openapi.yaml. Drift tests check
// handlers the generated server leaves out against it.
func Operation(t testing.TB, method, path string) (string, []Param) {
	t.Helper()
	var spec struct {
		Paths map[string]map[string]yaml.Node `yaml:"paths"`
	}
	load(t, &spec)
	node, ok := spec.Paths[path][method]
	if !ok {
		t.Fatalf("api/openapi.yaml has no %s %s", method, path)
	}
	var op struct {
		ID     string  `yaml:"operationId"`
		Params []Param `yaml:"parameters"`
	}
	if err := node.Decode(&op); err != nil {
		t.Fatal(err)
	}
	return op.ID, op.Params
}
