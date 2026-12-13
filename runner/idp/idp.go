// Package idp is a mock OpenID Connect provider for test runs: apps that
// sign users in with OAuth point at it instead of Google or GitHub, and the
// test agent signs in as one of the run's test users by picking them on
// its sign-in page. It runs inside the sandbox (`august idp`), holds only
// test data, and signs tokens with a key made at start.
package idp

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// User is a test account that can sign in.
type User struct {
	Email string `json:"email"`
	Role  string `json:"role,omitempty"`
}

// Config sets up the provider.
type Config struct {
	// Issuer is the URL the app and the browser reach it at, such as
	// http://oidc:9400; tokens carry it as iss.
	Issuer       string
	ClientID     string
	ClientSecret string
	Users        []User
}

// codeTTL bounds an authorization code; tokenTTL a token.
const (
	codeTTL  = 2 * time.Minute
	tokenTTL = time.Hour
	keyID    = "august-test"
)

// Provider is the mock provider's HTTP handler.
type Provider struct {
	cfg  Config
	key  *rsa.PrivateKey
	mux  *http.ServeMux
	now  func() time.Time
	mu   sync.Mutex
	code map[string]grant
	tok  map[string]User
}

// grant is an issued authorization code.
type grant struct {
	user                       User
	clientID, redirect, nonce  string
	challenge, challengeMethod string
	expires                    time.Time
}

// New makes a provider with a fresh signing key.
func New(cfg Config) (*Provider, error) {
	if cfg.Issuer == "" || cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, errors.New("idp: issuer, client id and client secret are required")
	}
	if len(cfg.Users) == 0 {
		return nil, errors.New("idp: at least one test user is required")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	cfg.Issuer = strings.TrimSuffix(cfg.Issuer, "/")
	p := &Provider{cfg: cfg, key: key, mux: http.NewServeMux(), now: time.Now, code: map[string]grant{}, tok: map[string]User{}}
	p.mux.HandleFunc("GET /.well-known/openid-configuration", p.discovery)
	p.mux.HandleFunc("GET /authorize", p.authorizeForm)
	p.mux.HandleFunc("POST /authorize", p.authorize)
	p.mux.HandleFunc("POST /token", p.token)
	p.mux.HandleFunc("GET /userinfo", p.userinfo)
	p.mux.HandleFunc("GET /jwks", p.jwks)
	return p, nil
}

// ServeHTTP implements http.Handler.
func (p *Provider) ServeHTTP(w http.ResponseWriter, r *http.Request) { p.mux.ServeHTTP(w, r) }

func (p *Provider) discovery(w http.ResponseWriter, _ *http.Request) {
	iss := p.cfg.Issuer
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer": iss, "authorization_endpoint": iss + "/authorize", "token_endpoint": iss + "/token",
		"userinfo_endpoint": iss + "/userinfo", "jwks_uri": iss + "/jwks",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"scopes_supported":                      []string{"openid", "email", "profile"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post"},
		"code_challenge_methods_supported":      []string{"S256", "plain"},
		"claims_supported":                      []string{"sub", "email", "email_verified", "name"},
	})
}

var formTmpl = template.Must(template.New("form").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>August test sign-in</title></head>
<body><main>
<h1>Sign in as a test user</h1>
<p>This is August's mock sign-in provider. It holds only this run's test users.</p>
<form method="post" action="authorize">
{{range $k, $v := .Params}}<input type="hidden" name="{{$k}}" value="{{$v}}">
{{end}}{{range .Users}}<button type="submit" name="email" value="{{.Email}}">{{.Email}}{{if .Role}} ({{.Role}}){{end}}</button>
{{end}}</form>
</main></body></html>`))

// authParams are the authorization request parameters kept through the
// form.
var authParams = []string{"client_id", "redirect_uri", "response_type", "state", "nonce", "scope", "code_challenge", "code_challenge_method"}

func (p *Provider) authorizeForm(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if err := p.checkAuthRequest(q); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	params := map[string]string{}
	for _, k := range authParams {
		if v := q.Get(k); v != "" {
			params[k] = v
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = formTmpl.Execute(w, map[string]any{"Params": params, "Users": p.cfg.Users})
}

func (p *Provider) checkAuthRequest(q url.Values) error {
	switch {
	case q.Get("client_id") != p.cfg.ClientID:
		return errors.New("unknown client_id")
	case q.Get("response_type") != "code":
		return errors.New("only response_type=code is supported")
	case q.Get("redirect_uri") == "":
		return errors.New("redirect_uri is required")
	}
	if m := q.Get("code_challenge_method"); m != "" && m != "S256" && m != "plain" {
		return errors.New("code_challenge_method must be S256 or plain")
	}
	redirect, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || (redirect.Scheme != "http" && redirect.Scheme != "https") {
		return errors.New("redirect_uri must be an http(s) URL")
	}
	return nil
}

func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	f := r.PostForm
	if err := p.checkAuthRequest(f); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	user, ok := p.user(f.Get("email"))
	if !ok {
		http.Error(w, "unknown test user", http.StatusBadRequest)
		return
	}
	method := f.Get("code_challenge_method")
	if method == "" && f.Get("code_challenge") != "" {
		method = "plain"
	}
	code := random()
	p.mu.Lock()
	p.code[code] = grant{
		user: user, clientID: f.Get("client_id"), redirect: f.Get("redirect_uri"), nonce: f.Get("nonce"),
		challenge: f.Get("code_challenge"), challengeMethod: method, expires: p.now().Add(codeTTL),
	}
	p.mu.Unlock()
	to, _ := url.Parse(f.Get("redirect_uri"))
	q := to.Query()
	q.Set("code", code)
	if s := f.Get("state"); s != "" {
		q.Set("state", s)
	}
	q.Set("iss", p.cfg.Issuer)
	to.RawQuery = q.Encode()
	http.Redirect(w, r, to.String(), http.StatusFound) //nolint:gosec // G710: redirecting to the client's redirect_uri is OAuth itself; this mock lives inside one run's private network
}

func (p *Provider) user(email string) (User, bool) {
	for _, u := range p.cfg.Users {
		if strings.EqualFold(u.Email, email) {
			return u, true
		}
	}
	return User{}, false
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		tokenError(w, "invalid_request", "bad form")
		return
	}
	if !p.clientOK(r) {
		w.Header().Set("WWW-Authenticate", `Basic realm="august-idp"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	if r.PostForm.Get("grant_type") != "authorization_code" {
		tokenError(w, "unsupported_grant_type", "only authorization_code is supported")
		return
	}
	g, err := p.redeem(r.PostForm)
	if err != nil {
		tokenError(w, "invalid_grant", err.Error())
		return
	}
	access := random()
	p.mu.Lock()
	p.tok[access] = g.user
	p.mu.Unlock()
	idToken, err := p.idToken(g)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": access, "token_type": "Bearer", "expires_in": int(tokenTTL.Seconds()),
		"id_token": idToken, "scope": "openid email profile",
	})
}

// clientOK checks the client's credentials, sent by basic auth or in the
// form.
func (p *Provider) clientOK(r *http.Request) bool {
	id, secret, ok := r.BasicAuth()
	if ok {
		id, _ = url.QueryUnescape(id)
		secret, _ = url.QueryUnescape(secret)
	} else {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	return id == p.cfg.ClientID && subtle.ConstantTimeCompare([]byte(secret), []byte(p.cfg.ClientSecret)) == 1
}

// redeem spends a code once, checking it was issued for this redirect and,
// with PKCE, this verifier.
func (p *Provider) redeem(f url.Values) (grant, error) {
	p.mu.Lock()
	g, ok := p.code[f.Get("code")]
	delete(p.code, f.Get("code"))
	p.mu.Unlock()
	switch {
	case !ok:
		return grant{}, errors.New("unknown or used code")
	case p.now().After(g.expires):
		return grant{}, errors.New("the code expired")
	case g.redirect != f.Get("redirect_uri"):
		return grant{}, errors.New("redirect_uri does not match the authorization request")
	}
	if g.challenge != "" {
		v := f.Get("code_verifier")
		want := v
		if g.challengeMethod == "S256" {
			sum := sha256.Sum256([]byte(v))
			want = base64.RawURLEncoding.EncodeToString(sum[:])
		}
		if v == "" || subtle.ConstantTimeCompare([]byte(want), []byte(g.challenge)) != 1 {
			return grant{}, errors.New("code_verifier does not match code_challenge")
		}
	}
	return g, nil
}

// idToken is a signed RS256 JWT for the grant's user.
func (p *Provider) idToken(g grant) (string, error) {
	now := p.now()
	claims := map[string]any{
		"iss": p.cfg.Issuer, "sub": subject(g.user.Email), "aud": g.clientID,
		"iat": now.Unix(), "exp": now.Add(tokenTTL).Unix(), "auth_time": now.Unix(),
		"email": g.user.Email, "email_verified": true, "name": g.user.Email,
	}
	if g.nonce != "" {
		claims["nonce"] = g.nonce
	}
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": keyID})
	body, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signing := b64(header) + "." + b64(body)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", fmt.Errorf("sign id token: %w", err)
	}
	return signing + "." + b64(sig), nil
}

func (p *Provider) userinfo(w http.ResponseWriter, r *http.Request) {
	access, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	p.mu.Lock()
	u, known := p.tok[access]
	p.mu.Unlock()
	if !ok || !known {
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_token"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sub": subject(u.Email), "email": u.Email, "email_verified": true, "name": u.Email})
}

func (p *Provider) jwks(w http.ResponseWriter, _ *http.Request) {
	pub := p.key.PublicKey
	writeJSON(w, http.StatusOK, map[string]any{"keys": []map[string]string{{
		"kty": "RSA", "use": "sig", "alg": "RS256", "kid": keyID,
		"n": b64(pub.N.Bytes()), "e": b64(big.NewInt(int64(pub.E)).Bytes()),
	}}})
}

// subject is a stable subject for an email: the same user signs in as the
// same account across runs.
func subject(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(email)))
	return "august-" + b64(sum[:12])
}

func tokenError(w http.ResponseWriter, code, desc string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": code, "error_description": desc})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func random() string { return rand.Text() }

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
