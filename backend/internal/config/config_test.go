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

	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr bool
	}{
		{
			name: "defaults",
			env:  map[string]string{},
			want: Config{Env: EnvLocal, HTTPAddr: ":8080", LogLevel: slog.LevelInfo},
		},
		{
			name: "explicit values",
			env:  map[string]string{"AUGUST_ENV": "production", "AUGUST_HTTP_ADDR": ":9000", "AUGUST_LOG_LEVEL": "debug"},
			want: Config{Env: EnvProduction, HTTPAddr: ":9000", LogLevel: slog.LevelDebug},
		},
		{
			name: "whitespace is trimmed",
			env:  map[string]string{"AUGUST_ENV": "  staging  "},
			want: Config{Env: EnvStaging, HTTPAddr: ":8080", LogLevel: slog.LevelInfo},
		},
		{name: "unknown env", env: map[string]string{"AUGUST_ENV": "prod"}, wantErr: true},
		{name: "bad log level", env: map[string]string{"AUGUST_LOG_LEVEL": "loud"}, wantErr: true},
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
