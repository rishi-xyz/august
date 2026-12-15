package config

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v4"
)

// compileSchema compiles Schema with a JSON Schema validator.
func compileSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	b, err := json.Marshal(Schema(nil))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("august.json", doc); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile("august.json")
	if err != nil {
		t.Fatalf("the schema does not compile: %v", err)
	}
	return s
}

// validateYAML validates a YAML document against s.
func validateYAML(t *testing.T, s *jsonschema.Schema, src []byte) error {
	t.Helper()
	var v any
	if err := yaml.Unmarshal(src, &v); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return s.Validate(inst)
}

func TestSchemaAcceptsSpecExample(t *testing.T) {
	t.Parallel()
	if err := validateYAML(t, compileSchema(t), specExample(t)); err != nil {
		t.Errorf("the documented example fails the schema: %v", err)
	}
}

// TestSchemaAgreesWithParse: for problems the schema can state, an editor
// and the runner give the same verdict.
func TestSchemaAgreesWithParse(t *testing.T) {
	t.Parallel()
	s := compileSchema(t)
	for name, tc := range map[string]struct {
		src string
		ok  bool
	}{
		"minimal":              {"version: 1\n", true},
		"extensions":           {"version: 1\nx-team: web\napp:\n  x-note: fine\nservices:\n  postgres: {version: '16'}\n  x-note: hi\n", true},
		"no version":           {"app:\n  port: 3000\n", false},
		"version 2":            {"version: 2\n", false},
		"unknown key":          {"version: 1\nunknown: 1\n", false},
		"unknown preset":       {"version: 1\napp:\n  build:\n    preset: java\n", false},
		"two ways to build":    {"version: 1\napp:\n  build:\n    dockerfile: Dockerfile\n    preset: node\n", false},
		"service w/o compose":  {"version: 1\napp:\n  build:\n    service: web\n", false},
		"path out of the repo": {"version: 1\napp:\n  build:\n    dockerfile: ../Dockerfile\n", false},
		"protocol-relative":    {"version: 1\napp:\n  health:\n    path: //evil.example\n", false},
		"bad env name":         {"version: 1\napp:\n  env:\n    1BAD: x\n", false},
		"lowercase secret":     {"version: 1\napp:\n  secrets: [stripe_key]\n", false},
		"unknown service":      {"version: 1\nservices:\n  mongo: {}\n", false},
		"oidc without users":   {"version: 1\nservices:\n  oidc: {}\n", false},
		"user w/o password":    {"version: 1\nusers:\n  - role: admin\n    email: a@example.com\n", false},
		"report w/o path":      {"version: 1\ntests:\n  - name: unit\n    run: go test ./...\n    report: {format: junit}\n", false},
		"unknown severity":     {"version: 1\nsecurity:\n  fail_on: severe\n", false},
		"IP address egress":    {"version: 1\nnetwork:\n  allow: [10.0.0.1]\n", false},
		"too many flows":       {"version: 1\nflows:\n  explore:\n    max_flows: 51\n", false},
		"bad duration":         {"version: 1\nlimits:\n  timeout: soon\n", false},
	} {
		_, parseErr := Parse("august.yml", []byte(tc.src))
		schemaErr := validateYAML(t, s, []byte(tc.src))
		if (parseErr == nil) != tc.ok || (schemaErr == nil) != tc.ok {
			t.Errorf("%s: want ok=%v; Parse: %v; schema: %v", name, tc.ok, parseErr, schemaErr)
		}
	}
}

func TestSchemaDescribesFields(t *testing.T) {
	t.Parallel()
	s := Schema(Docs{"App": "How to build.", "App.Start": "Overrides the command."})
	app := s["properties"].(map[string]any)["app"].(map[string]any)
	start := app["properties"].(map[string]any)["start"].(map[string]any)
	if app["description"] != "How to build." || start["description"] != "Overrides the command." {
		t.Errorf("app = %v", app)
	}
}
