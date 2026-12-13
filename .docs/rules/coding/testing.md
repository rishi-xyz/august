# Testing rules

> **TL;DR:** every domain function has unit tests, real dependencies go through integration tests, and critical dashboard flows have end-to-end tests.

| Level | Scope | Tooling |
|---|---|---|
| Unit | Every domain function | Go: table-driven `testing`. TS: Vitest. |
| Integration | DB, queue, object storage, sandbox provider | testcontainers (Go) |
| E2E | Critical dashboard flows | Playwright |

- Coverage of **80 % or more** on `backend/internal/` domain packages, enforced in CI.
- Tests are deterministic: no real network, fixed clock and seeds. Loopback servers (httptest, testcontainers) are fine.
- **Database tests** call `testutil.NewDatabase(t)`: one Postgres container per test binary (the image pinned in `deploy/compose`), migrated once into a template; each test gets its own clone, so tests run in parallel without sharing state. Docker must be running.
- Shared fixtures go in `testutil/` and `test/fixtures/` ([R2](../workflow/dry.md)).
- A bug fix comes with a test that fails without the fix.
