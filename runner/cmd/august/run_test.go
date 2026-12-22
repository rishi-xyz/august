package main

import (
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/august-dev/august/runner/upload"
)

func TestUploadTarget(t *testing.T) {
	t.Parallel()
	tok := upload.TokenPrefix + strings.Repeat("a", 43)
	for name, tt := range map[string]struct {
		env                map[string]string
		wantToken, wantURL string
		wantErr            string
	}{
		"local report":          {env: map[string]string{}},
		"upload":                {env: map[string]string{envToken: tok, envAPIURL: "https://api.example.com/"}, wantToken: tok, wantURL: "https://api.example.com"},
		"token without URL":     {env: map[string]string{envToken: tok}, wantErr: envAPIURL + " is required"},
		"URL without token":     {env: map[string]string{envAPIURL: "https://api.example.com"}, wantErr: "set both"},
		"not a token":           {env: map[string]string{envToken: "ghp_secret", envAPIURL: "https://api.example.com"}, wantErr: envToken + ": not an August org API token"},
		"token over plain http": {env: map[string]string{envToken: tok, envAPIURL: "http://api.example.com"}, wantErr: envAPIURL + ": the API URL must be"},
	} {
		token, url, err := uploadTarget(func(k string) string { return tt.env[k] })
		if token != tt.wantToken || url != tt.wantURL || (err == nil) != (tt.wantErr == "") || (err != nil && !strings.Contains(err.Error(), tt.wantErr)) {
			t.Errorf("%s: uploadTarget = %q, %q, %v; want %q, %q, %q", name, token, url, err, tt.wantToken, tt.wantURL, tt.wantErr)
		}
		if err != nil && strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: the error repeats the token: %v", name, err)
		}
	}
	if _, _, err := uploadTarget(func(k string) string { return map[string]string{envToken: "x"}[k] }); !errors.Is(err, upload.ErrBadToken) {
		t.Errorf("a malformed token: %v", err)
	}
}

func TestReadJobEnv(t *testing.T) {
	t.Parallel()
	id := "8d7f5b8e-3a1c-4f3e-9b2a-1c2d3e4f5a6b"
	ok := map[string]string{envRunID: id, envRunToken: "secret-run-token", envAPIURL: "https://api.example.com/"}
	e, err := readJobEnv(func(k string) string { return ok[k] })
	if err != nil || e.runID.String() != id || e.token != "secret-run-token" || e.apiURL != "https://api.example.com" {
		t.Errorf("readJobEnv = %+v, %v", e, err)
	}
	with := func(k, v string) map[string]string {
		m := maps.Clone(ok)
		m[k] = v
		return m
	}
	for name, tt := range map[string]struct {
		env  map[string]string
		want string
	}{
		"no run":        {with(envRunID, ""), envRunID},
		"no token":      {with(envRunToken, ""), envRunToken},
		"plain http":    {with(envAPIURL, "http://api.example.com"), envAPIURL},
		"dev gateway":   {with(envDevGateway, "10.0.0.1:8080"), envDevGateway},
		"dev localhost": {with(envAPIURL, "http://localhost:8080"), ""},
	} {
		_, err := readJobEnv(func(k string) string { return tt.env[k] })
		if (err == nil) != (tt.want == "") || (err != nil && !strings.Contains(err.Error(), tt.want)) {
			t.Errorf("%s: readJobEnv error = %v, want one about %q", name, err, tt.want)
		}
		if err != nil && strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: the error repeats the token: %v", name, err)
		}
	}
}
