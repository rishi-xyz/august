package github

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

// ErrState means a callback's state did not match its cookie: a forged or
// stale request, or a cookie from another flow.
var ErrState = errors.New("github: state mismatch")

// OAuth runs GitHub's web authorization flow with PKCE for one callback URL.
// With a GitHub App's client ID, the App's permissions apply and scopes are
// ignored; with an OAuth app, scopes apply.
type OAuth struct {
	cfg  oauth2.Config
	http *http.Client
}

// NewOAuth returns an OAuth flow that GitHub redirects back to redirectURL.
// A nil hc uses a client with a 10-second timeout.
func NewOAuth(clientID, clientSecret string, webURL *url.URL, hc *http.Client, redirectURL string, scopes ...string) *OAuth {
	web := strings.TrimRight(webURL.String(), "/")
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	return &OAuth{
		cfg: oauth2.Config{
			ClientID: clientID, ClientSecret: clientSecret, RedirectURL: redirectURL, Scopes: scopes,
			Endpoint: oauth2.Endpoint{
				AuthURL: web + "/login/oauth/authorize", TokenURL: web + "/login/oauth/access_token",
				AuthStyle: oauth2.AuthStyleInParams,
			},
		},
		http: hc,
	}
}

// Start begins a flow. It returns GitHub's authorize URL and the value of a
// state cookie to set; data (any JSON value) rides along in the cookie and
// comes back from Finish.
func (o *OAuth) Start(data any) (authURL, cookieValue string, err error) {
	verifier := oauth2.GenerateVerifier()
	state, cookieValue, err := seal(verifier, data)
	if err != nil {
		return "", "", err
	}
	return o.cfg.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier)), cookieValue, nil
}

// Finish checks the callback's state against the cookie, exchanges the code
// with the PKCE verifier, decodes the cookie's data into data and returns
// the user's access token.
func (o *OAuth) Finish(ctx context.Context, cookieValue, state, code string, data any) (string, error) {
	c, err := open(cookieValue, state, data)
	if err != nil {
		return "", err
	}
	if code == "" || c.Verifier == "" {
		return "", ErrState
	}
	tok, err := o.cfg.Exchange(context.WithValue(ctx, oauth2.HTTPClient, o.http), code, oauth2.VerifierOption(c.Verifier))
	if err != nil {
		return "", fmt.Errorf("github: exchange code: %w", err)
	}
	return tok.AccessToken, nil
}

// NewState returns a random state and a cookie value binding data to it, for
// redirects that are not OAuth (e.g. installing a GitHub App).
func NewState(data any) (state, cookieValue string, err error) { return seal("", data) }

// CheckState verifies state against the cookie from NewState and decodes its data.
func CheckState(cookieValue, state string, data any) error {
	_, err := open(cookieValue, state, data)
	return err
}

// stateCookie is what a state cookie holds.
type stateCookie struct {
	State    string          `json:"s"`
	Verifier string          `json:"v,omitempty"`
	Data     json.RawMessage `json:"d,omitempty"`
}

func seal(verifier string, data any) (string, string, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return "", "", fmt.Errorf("github: encode state data: %w", err)
	}
	c := stateCookie{State: rand.Text(), Verifier: verifier, Data: raw}
	b, err := json.Marshal(c)
	if err != nil {
		return "", "", fmt.Errorf("github: encode state: %w", err)
	}
	return c.State, base64.RawURLEncoding.EncodeToString(b), nil
}

func open(cookieValue, state string, data any) (stateCookie, error) {
	var c stateCookie
	b, err := base64.RawURLEncoding.DecodeString(cookieValue)
	if err != nil || json.Unmarshal(b, &c) != nil || c.State == "" ||
		subtle.ConstantTimeCompare([]byte(c.State), []byte(state)) != 1 {
		return stateCookie{}, ErrState
	}
	if data != nil && len(c.Data) > 0 {
		if err := json.Unmarshal(c.Data, data); err != nil {
			return stateCookie{}, ErrState
		}
	}
	return c, nil
}
