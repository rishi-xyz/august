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

// Enum returns the enum values of components.schemas[schema] in
// api/openapi.yaml, in order. Drift tests compare Go and SQL enums with it.
func Enum(t testing.TB, schema string) []string {
	t.Helper()
	_, self, _, _ := runtime.Caller(0)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(self), "..", "..", "api", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Components struct {
			Schemas map[string]struct {
				Enum []string `yaml:"enum"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(b, &spec); err != nil {
		t.Fatal(err)
	}
	values := spec.Components.Schemas[schema].Enum
	if len(values) == 0 {
		t.Fatalf("OpenAPI schema %s has no enum", schema)
	}
	return values
}
