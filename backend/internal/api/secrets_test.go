package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestSecrets(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	path := "/v1/orgs/acme/repos/" + e.a.RepoID.String() + "/secrets"
	put := func(name, value string) req {
		return req{method: "PUT", path: path + "/" + name, body: `{"value":"` + value + `"}`}
	}
	const value = "made-up-value"
	if got := e.as(t, e.owner, put("STRIPE_KEY", value)); got != http.StatusNoContent {
		t.Fatalf("put: %d, want 204", got)
	}
	rec := e.do(t, req{method: "GET", path: path, session: e.owner.session})
	var list []Secret
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].Name != "STRIPE_KEY" || strings.Contains(rec.Body.String(), value) {
		t.Errorf("list = %s, %v", rec.Body, err)
	}
	if _, cfg := e.config(t, e.tokA, e.a); len(cfg.Secrets) != 1 || cfg.Secrets["STRIPE_KEY"] != value {
		t.Errorf("the run's secrets = %v", cfg.Secrets)
	}
	for name, c := range map[string]struct {
		r    req
		want int
	}{
		"bad name":       {put("stripe", value), http.StatusUnprocessableEntity},
		"no value":       {put("EMPTY", ""), http.StatusUnprocessableEntity},
		"unknown repo":   {req{method: "GET", path: "/v1/orgs/acme/repos/0190a6a0-0000-7000-8000-000000000000/secrets"}, http.StatusNotFound},
		"unknown secret": {req{method: "DELETE", path: path + "/OTHER"}, http.StatusNotFound},
		"delete":         {req{method: "DELETE", path: path + "/STRIPE_KEY"}, http.StatusNoContent},
	} {
		if got := e.as(t, e.owner, c.r); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}
