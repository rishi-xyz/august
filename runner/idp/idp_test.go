package idp

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const verifier = "a-long-enough-pkce-verifier-for-the-test-0123456789"

// server starts a provider for two test users.
func server(t *testing.T) (*httptest.Server, Config) {
	t.Helper()
	cfg := Config{ClientID: "app", ClientSecret: "s3cret", Users: []User{{Email: "admin@example.test", Role: "admin"}, {Email: "member@example.test"}}}
	var p *Provider
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { p.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	cfg.Issuer = srv.URL
	var err error
	if p, err = New(cfg); err != nil {
		t.Fatal(err)
	}
	return srv, cfg
}

// noRedirect is a client that stops at redirects, as the test inspects them.
var noRedirect = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// signIn runs the browser's half: the form, then picking the user. It
// returns the code from the redirect.
func signIn(t *testing.T, srv *httptest.Server, email string) string {
	t.Helper()
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"client_id": {"app"}, "redirect_uri": {"http://app:3000/cb"}, "response_type": {"code"}, "state": {"st"},
		"nonce": {"n1"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}
	form := get(t, srv.URL+"/authorize?"+q.Encode())
	if !strings.Contains(form, "admin@example.test (admin)") || !strings.Contains(form, `value="n1"`) {
		t.Fatalf("form = %s", form)
	}
	q.Set("email", email)
	res, err := noRedirect.PostForm(srv.URL+"/authorize", q)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	to, _ := url.Parse(res.Header.Get("Location"))
	if res.StatusCode != http.StatusFound || to.Host != "app:3000" || to.Query().Get("state") != "st" {
		t.Fatalf("redirect = %d %s", res.StatusCode, to)
	}
	return to.Query().Get("code")
}

func get(t *testing.T, u string) string {
	t.Helper()
	res, err := http.Get(u) //nolint:noctx // a test against a local server
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

// exchange redeems a code as the app's server would.
func exchange(t *testing.T, srv *httptest.Server, code, secret, verify string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/token", strings.NewReader(url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {"http://app:3000/cb"}, "code_verifier": {verify},
	}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth("app", secret)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var body map[string]any
	_ = json.NewDecoder(res.Body).Decode(&body)
	return res.StatusCode, body
}

// TestSignIn runs the authorization code flow with PKCE end to end and
// checks the ID token against the published key.
func TestSignIn(t *testing.T) {
	t.Parallel()
	srv, cfg := server(t)
	var disc map[string]string
	_ = json.Unmarshal([]byte(get(t, srv.URL+"/.well-known/openid-configuration")), &disc)
	if disc["issuer"] != cfg.Issuer || disc["token_endpoint"] != cfg.Issuer+"/token" {
		t.Fatalf("discovery = %v", disc)
	}
	code := signIn(t, srv, "admin@example.test")
	status, tok := exchange(t, srv, code, "s3cret", verifier)
	if status != http.StatusOK {
		t.Fatalf("token: %d %v", status, tok)
	}
	claims := verify(t, srv, tok["id_token"].(string))
	if claims["iss"] != cfg.Issuer || claims["aud"] != "app" || claims["email"] != "admin@example.test" || claims["nonce"] != "n1" {
		t.Errorf("claims = %v", claims)
	}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/userinfo", nil)
	req.Header.Set("Authorization", "Bearer "+tok["access_token"].(string))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var info map[string]any
	_ = json.NewDecoder(res.Body).Decode(&info)
	_ = res.Body.Close()
	if info["email"] != "admin@example.test" || info["sub"] != claims["sub"] {
		t.Errorf("userinfo = %v", info)
	}
	if status, _ := exchange(t, srv, code, "s3cret", verifier); status != http.StatusBadRequest {
		t.Errorf("a used code was redeemed again: %d", status)
	}
}

// verify checks a JWT's RS256 signature with the provider's JWKS and
// returns its claims.
func verify(t *testing.T, srv *httptest.Server, jwt string) map[string]any {
	t.Helper()
	var set struct {
		Keys []struct{ N, E string } `json:"keys"`
	}
	_ = json.Unmarshal([]byte(get(t, srv.URL+"/jwks")), &set)
	n, _ := base64.RawURLEncoding.DecodeString(set.Keys[0].N)
	e, _ := base64.RawURLEncoding.DecodeString(set.Keys[0].E)
	pub := &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	parts := strings.Split(jwt, ".")
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig); err != nil {
		t.Fatalf("id token signature: %v", err)
	}
	body, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var claims map[string]any
	_ = json.Unmarshal(body, &claims)
	return claims
}

func TestTokenRefuses(t *testing.T) {
	t.Parallel()
	srv, _ := server(t)
	if status, _ := exchange(t, srv, signIn(t, srv, "member@example.test"), "wrong", verifier); status != http.StatusUnauthorized {
		t.Errorf("a wrong client secret: %d", status)
	}
	if status, body := exchange(t, srv, signIn(t, srv, "member@example.test"), "s3cret", "not-the-verifier"); status != http.StatusBadRequest {
		t.Errorf("a wrong PKCE verifier: %d %v", status, body)
	}
	res, err := noRedirect.PostForm(srv.URL+"/authorize", url.Values{
		"client_id": {"app"}, "redirect_uri": {"http://app:3000/cb"}, "response_type": {"code"}, "email": {"stranger@example.test"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Errorf("an unknown user: %d", res.StatusCode)
	}
	if !strings.Contains(get(t, srv.URL+"/authorize?client_id=other&response_type=code&redirect_uri=http://x/cb"), "unknown client_id") {
		t.Error("an unknown client was shown the form")
	}
}
