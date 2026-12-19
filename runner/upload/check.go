package upload

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

// TokenPrefix starts every org API token, so secret scanners and people
// recognize one. The control plane mints tokens with it
// (backend/internal/selfhosted).
const TokenPrefix = "aug_"

// tokenChars is the length of a token after TokenPrefix: 256 random bits
// in unpadded base64url.
const tokenChars = 43

// Errors from the checks below. Neither repeats the value it refuses, so a
// secret pasted into the wrong place never reaches a log.
var (
	// ErrBadToken is a value that cannot be an org API token.
	ErrBadToken = errors.New("not an August org API token (" + TokenPrefix + "…)")
	// ErrBadBaseURL is an API origin a token must not be sent to.
	ErrBadBaseURL = errors.New("the API URL must be an https:// origin (http:// only to localhost)")
)

// CheckToken reports whether tok has an org API token's shape: TokenPrefix
// and 43 base64url characters. It catches a wrong secret before anything
// is sent; only the API knows whether the token is valid.
func CheckToken(tok string) error {
	rest, ok := strings.CutPrefix(tok, TokenPrefix)
	if !ok || len(rest) != tokenChars || strings.ContainsFunc(rest, notBase64URL) {
		return ErrBadToken
	}
	return nil
}

// notBase64URL reports whether r is outside the base64url alphabet.
func notBase64URL(r rune) bool {
	return (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_'
}

// CheckBaseURL reports whether raw is an API origin a token may be sent to:
// https with a host and nothing else, or plain http to a loopback host for
// local development. It returns the origin without a trailing slash.
func CheckBaseURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.Trim(u.Path, "/") != "" {
		return "", ErrBadBaseURL
	}
	switch {
	case u.Scheme == "https":
	case u.Scheme == "http" && loopback(u.Hostname()):
	default:
		return "", ErrBadBaseURL
	}
	return fmt.Sprintf("%s://%s", u.Scheme, u.Host), nil
}

// loopback reports whether host is localhost or a loopback address.
func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
