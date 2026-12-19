package upload

import (
	"errors"
	"strings"
	"testing"
)

func TestCheckToken(t *testing.T) {
	t.Parallel()
	good := TokenPrefix + strings.Repeat("aZ0-_", 8) + "abc"
	for tok, want := range map[string]error{
		good:                         nil,
		"":                           ErrBadToken,
		good[len(TokenPrefix):]:      ErrBadToken, // no prefix
		good + "x":                   ErrBadToken,
		good[:len(good)-1]:           ErrBadToken,
		good[:len(good)-1] + "=":     ErrBadToken,
		"ghp_" + good[len("ghp_"):]:  ErrBadToken, // another service's token
		good[:len(good)-1] + "\n":    ErrBadToken,
		" " + good[:len(good)-1]:     ErrBadToken,
		TokenPrefix + "aug_" + "abc": ErrBadToken,
	} {
		if err := CheckToken(tok); !errors.Is(err, want) {
			t.Errorf("CheckToken(%q) = %v, want %v", tok, err, want)
		}
	}
	if strings.Contains(CheckToken(good+"x").Error(), good) {
		t.Error("the error repeats the secret")
	}
}

func TestCheckBaseURL(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]string{
		"https://api.example.com":      "https://api.example.com",
		"https://api.example.com/":     "https://api.example.com",
		"https://api.example.com:8443": "https://api.example.com:8443",
		"http://localhost:8080":        "http://localhost:8080",
		"http://127.0.0.1:8080/":       "http://127.0.0.1:8080",
		"http://[::1]:8080":            "http://[::1]:8080",
		"http://api.example.com":       "", // a token in clear over the network
		"http://localhost.example.com": "",
		"ftp://api.example.com":        "",
		"api.example.com":              "",
		"https://":                     "",
		"https://user:pw@example.com":  "",
		"https://example.com/v1":       "", // the client adds /v1 itself
		"https://example.com/?a=1":     "",
		"https://example.com/#x":       "",
		"":                             "",
	} {
		got, err := CheckBaseURL(raw)
		if got != want || (want == "") != errors.Is(err, ErrBadBaseURL) {
			t.Errorf("CheckBaseURL(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
}
