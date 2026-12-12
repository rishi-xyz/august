# Go rules (backend, runner CLI)

> **TL;DR:** gofumpt, golangci-lint with zero warnings, wrapped errors, `ctx` first, `slog`, table-driven tests.

- **Format:** `gofumpt` + `goimports`.
- **Lint:** `golangci-lint` with zero warnings. Enabled linters: govet, staticcheck, errcheck, revive (with `exported`, which requires doc comments), gosec, gocritic, errorlint, bodyclose, contextcheck, dupl, cyclop, misspell, unparam.
- **Errors:**
  - Wrap with context: `fmt.Errorf("loading run %s: %w", id, err)`.
  - Domain errors are sentinel values or types in their own package, checked with `errors.Is` / `errors.As`.
  - No `panic` outside `main` and init.
- **Context:** every function that does I/O takes `ctx context.Context` as its first parameter and respects cancellation and timeouts.
- **Logging:** `log/slog` with a JSON handler.
- **Naming:** follow Effective Go: short package names, no stutter (`run.Service`, not `run.RunService`).
- **Layout:** domain logic in `backend/internal/<domain>`; `backend/pkg/` only for genuinely reusable code.
- **SQL:** through `sqlc` only ([R2](../workflow/dry.md)).
- **Tests:** table-driven, with `go test -race ./...` (see [testing.md](testing.md)).
