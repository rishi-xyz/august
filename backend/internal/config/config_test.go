package config

import (
	"errors"
	"log/slog"
	"testing"
)

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoad(t *testing.T) {
	t.Parallel()
	const defaultOps = "127.0.0.1:9091"

	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr bool
	}{
		{
			name: "defaults",
			env:  map[string]string{},
			want: Config{Env: EnvLocal, HTTPAddr: ":8080", OpsAddr: defaultOps, LogLevel: slog.LevelInfo},
		},
		{
			name: "explicit values",
			env: map[string]string{
				"AUGUST_ENV": "production", "AUGUST_HTTP_ADDR": ":9000", "AUGUST_OPS_ADDR": ":9100",
				"AUGUST_LOG_LEVEL": "debug", "OTEL_EXPORTER_OTLP_ENDPOINT": "https://otel.example:4318",
			},
			want: Config{
				Env: EnvProduction, HTTPAddr: ":9000", OpsAddr: ":9100",
				LogLevel: slog.LevelDebug, OTLPEndpoint: "https://otel.example:4318",
			},
		},
		{
			name: "whitespace is trimmed",
			env:  map[string]string{"AUGUST_ENV": "  staging  ", "OTEL_EXPORTER_OTLP_ENDPOINT": " http://c:4318 "},
			want: Config{Env: EnvStaging, HTTPAddr: ":8080", OpsAddr: defaultOps, LogLevel: slog.LevelInfo, OTLPEndpoint: "http://c:4318"},
		},
		{name: "unknown env", env: map[string]string{"AUGUST_ENV": "prod"}, wantErr: true},
		{name: "bad log level", env: map[string]string{"AUGUST_LOG_LEVEL": "loud"}, wantErr: true},
		{name: "otlp endpoint without scheme", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "collector:4318"}, wantErr: true},
		{name: "otlp endpoint wrong scheme", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "grpc://c:4317"}, wantErr: true},
		{name: "otlp endpoint unparsable", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://[::1"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Load(envMap(tt.env))
			if tt.wantErr {
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("Load() error = %v, want ErrInvalid", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("Load() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
