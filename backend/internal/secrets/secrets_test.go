package secrets

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

// env is a service with one org, repository, user and cloud run.
type env struct {
	*Service
	testutil.Fixture
	db   *store.Store
	user uuid.UUID
	run  store.Run
}

func newEnv(t *testing.T) env {
	t.Helper()
	db := testutil.NewStore(t)
	s, err := New(db, bytes.Repeat([]byte{1}, KeyBytes))
	if err != nil {
		t.Fatal(err)
	}
	e := env{Service: s, Fixture: testutil.NewFixture(t, db, "acme", 1), db: db}
	u, err := db.UpsertUserByEmail(t.Context(), "a@example.com")
	if err != nil {
		t.Fatal(err)
	}
	e.user = u.ID
	if e.run, err = db.CreateRun(t.Context(), e.PushRun()); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e env) put(t *testing.T, name, value string) {
	t.Helper()
	if err := e.Put(t.Context(), e.Org.ID, e.Repo.ID, e.user, name, value); err != nil {
		t.Fatal(err)
	}
}

func TestPutAndRun(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if got, err := e.ForRun(t.Context(), e.run); err != nil || len(got) != 0 {
		t.Errorf("without secrets: %v, %v", got, err)
	}
	e.put(t, "STRIPE_KEY", "old value")
	e.put(t, "STRIPE_KEY", "made up é\nvalue")
	e.put(t, "ADMIN_PASSWORD", "pw")
	want := map[string]string{"STRIPE_KEY": "made up é\nvalue", "ADMIN_PASSWORD": "pw"}
	if got, err := e.ForRun(t.Context(), e.run); err != nil || !maps.Equal(got, want) {
		t.Errorf("ForRun = %v, %v; want %v", got, err, want)
	}
	rows, err := e.db.ReadSecrets(t.Context(), store.ReadSecretsParams{OrgID: e.Org.ID, RepoID: e.Repo.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if bytes.Contains(r.Ciphertext, []byte("made up")) {
			t.Errorf("%s is stored in clear", r.Name)
		}
	}
	if err := e.Delete(t.Context(), e.Org.ID, e.Repo.ID, "STRIPE_KEY"); err != nil {
		t.Fatal(err)
	}
	if err := e.Delete(t.Context(), e.Org.ID, e.Repo.ID, "STRIPE_KEY"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting twice: %v", err)
	}
	if list, err := e.List(t.Context(), e.Org.ID, e.Repo.ID); err != nil || len(list) != 1 || list[0].Name != "ADMIN_PASSWORD" {
		t.Errorf("List = %v, %v", list, err)
	}
}

// TestRunsWithoutSecrets: a fork's run and a self-hosted one get none.
func TestRunsWithoutSecrets(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.put(t, "KEY", "value")
	fork, own := e.run, e.run
	fork.FromFork, own.Mode = true, store.RunModeSelfhosted
	for name, run := range map[string]store.Run{"a fork": fork, "a self-hosted runner": own} {
		if got, err := e.ForRun(t.Context(), run); err != nil || len(got) != 0 {
			t.Errorf("a run from %s got %d secrets, %v", name, len(got), err)
		}
	}
}

// TestSealed: a ciphertext opens only in its own place and with the key it
// was made with.
func TestSealed(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.put(t, "A", "value a")
	e.put(t, "B", "value b")
	other, err := New(e.db, bytes.Repeat([]byte{2}, KeyBytes))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.ForRun(t.Context(), e.run); !errors.Is(err, errKey) {
		t.Errorf("with another wrapping key: %v, want errKey", err)
	}
	rows, err := e.db.ReadSecrets(t.Context(), store.ReadSecretsParams{OrgID: e.Org.ID, RepoID: e.Repo.ID})
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows = %v, %v", rows, err)
	}
	if err := e.db.PutSecret(t.Context(), store.PutSecretParams{
		OrgID: e.Org.ID, RepoID: e.Repo.ID, Name: rows[1].Name, Ciphertext: rows[0].Ciphertext,
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := e.ForRun(t.Context(), e.run); err == nil {
		t.Errorf("a ciphertext moved to another name opened: %v", got)
	}
	if _, err := New(e.db, []byte("short")); err == nil {
		t.Error("New took a short key")
	}
}

func TestPutRefuses(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for name, c := range map[string]struct{ name, value string }{
		"lower case": {"key", "v"}, "leading digit": {"1KEY", "v"}, "empty name": {"", "v"}, "long name": {strings.Repeat("A", 129), "v"},
		"no value": {"KEY", ""}, "too long": {"KEY", strings.Repeat("a", MaxValueBytes+1)}, "NUL": {"KEY", "a\x00b"}, "not text": {"KEY", "\xff"},
	} {
		err := e.Put(t.Context(), e.Org.ID, e.Repo.ID, e.user, c.name, c.value)
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	b := testutil.NewFixture(t, e.db, "globex", 2)
	if err := e.Put(t.Context(), b.Org.ID, e.Repo.ID, e.user, "KEY", "v"); !errors.Is(err, ErrNoRepo) {
		t.Errorf("another org's repository: %v, want ErrNoRepo", err)
	}
	if _, err := e.List(t.Context(), b.Org.ID, e.Repo.ID); !errors.Is(err, ErrNoRepo) {
		t.Errorf("listing another org's repository: %v, want ErrNoRepo", err)
	}
	for i := range MaxSecrets {
		e.put(t, fmt.Sprintf("KEY_%d", i), strings.Repeat("v", 10))
	}
	if err := e.Put(t.Context(), e.Org.ID, e.Repo.ID, e.user, "ONE_MORE", "v"); !errors.Is(err, ErrTooMany) {
		t.Errorf("past the cap: %v, want ErrTooMany", err)
	}
	e.put(t, "KEY_0", "replacing still works")
}
