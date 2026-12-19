package testutil

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/august-dev/august/backend/internal/store"
)

// templateDB is migrated once per test binary; each test clones it.
const templateDB = "august_template"

// pg is the one Postgres container shared by every test in a test binary.
// Testcontainers' reaper removes it when the binary exits.
var pg struct {
	once sync.Once
	base url.URL // superuser URL; the path (database) is replaced per use
	err  error
}

// NewDatabase returns the URL of a fresh, fully migrated database that is
// dropped when the test ends. The first call in a test binary starts a
// Postgres container (same image as deploy/compose) and migrates a template;
// later calls clone the template, which takes milliseconds. Docker is required
// (it is a prerequisite in scripts/setup.sh).
func NewDatabase(t testing.TB) string {
	t.Helper()
	pg.once.Do(func() { pg.base, pg.err = startPostgres(context.Background()) })
	if pg.err != nil {
		t.Fatalf("test postgres: %v", pg.err)
	}

	name := "t_" + strings.ToLower(rand.Text())
	ExecSQL(t, withDatabase("postgres"), "CREATE DATABASE "+name+" TEMPLATE "+templateDB)
	t.Cleanup(func() { ExecSQL(t, withDatabase("postgres"), "DROP DATABASE "+name+" WITH (FORCE)") })
	return withDatabase(name)
}

// NewStore opens a store on a fresh database (NewDatabase), closed when the test ends.
func NewStore(t testing.TB) *store.Store {
	t.Helper()
	return OpenStore(t, NewDatabase(t))
}

// OpenStore opens a store on the database at url, closed when the test ends.
func OpenStore(t testing.TB, url string) *store.Store {
	t.Helper()
	s, err := store.Open(t.Context(), url)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(s.Close)
	return s
}

// ExecSQL runs one raw statement on the database at url. Tests use it to set
// up states the app's queries never produce, e.g. moving expiry into the past.
func ExecSQL(t testing.TB, url, sql string) {
	t.Helper()
	withConn(t, url, func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, sql)
		return err
	})
}

// TryExecSQL runs one raw statement on the database at url and returns its
// error. Tests use it to prove the database itself refuses a change that no
// app query makes, e.g. rewriting an immutable row.
func TryExecSQL(t testing.TB, url, sql string) error {
	t.Helper()
	var err error
	withConn(t, url, func(ctx context.Context, conn *pgx.Conn) error {
		_, err = conn.Exec(ctx, sql)
		return nil
	})
	return err
}

// QueryInt runs a query returning one integer (e.g. a count) on the database at url.
func QueryInt(t testing.TB, url, sql string) int64 {
	t.Helper()
	var n int64
	withConn(t, url, func(ctx context.Context, conn *pgx.Conn) error {
		return conn.QueryRow(ctx, sql).Scan(&n)
	})
	return n
}

// withConn runs fn on a fresh connection to url and fails the test on error.
func withConn(t testing.TB, url string, fn func(context.Context, *pgx.Conn) error) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context()) // cleanups run after t.Context is canceled
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if err := fn(ctx, conn); err != nil {
		t.Fatalf("sql: %v", err)
	}
}

// startPostgres starts the container and migrates the template database.
func startPostgres(ctx context.Context) (url.URL, error) {
	img, err := composeImage("postgres")
	if err != nil {
		return url.URL{}, err
	}
	c, err := tcpostgres.Run(ctx, img, tcpostgres.WithDatabase(templateDB), tcpostgres.BasicWaitStrategies())
	if err != nil {
		return url.URL{}, fmt.Errorf("start %s: %w", img, err)
	}
	tmplURL, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return url.URL{}, fmt.Errorf("connection string: %w", err)
	}
	if err := store.Migrate(ctx, tmplURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		return url.URL{}, err
	}
	u, err := url.Parse(tmplURL)
	if err != nil {
		return url.URL{}, fmt.Errorf("parse connection string: %w", err)
	}
	return *u, nil
}

// withDatabase returns the shared server's URL pointing at database name.
func withDatabase(name string) string {
	u := pg.base
	u.Path = "/" + name
	return u.String()
}

// composeImage reads the image of service from deploy/compose/docker-compose.yml,
// so tests and local dev run the same pinned version (rule R2).
func composeImage(service string) (string, error) {
	_, self, _, _ := runtime.Caller(0)
	path := filepath.Join(filepath.Dir(self), "..", "..", "..", "deploy", "compose", "docker-compose.yml")
	b, err := os.ReadFile(path) //nolint:gosec // fixed path inside the repo
	if err != nil {
		return "", fmt.Errorf("read compose file: %w", err)
	}
	re := regexp.MustCompile(`(?m)^  ` + regexp.QuoteMeta(service) + `:\n    image: (\S+)$`)
	m := re.FindSubmatch(b)
	if m == nil {
		return "", fmt.Errorf("no image for service %q in %s", service, path)
	}
	return string(m[1]), nil
}
