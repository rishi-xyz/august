---
session: config-key-flake (parallel worktree agent)
date: 2026-12-19
status: done
---

# 2026-12-19: Fix the flaky `TestLoad/github_app` config test

## Summary
`TestLoad/github_app` failed about 1 run in 50. The test compared the generated RSA App key with the one `config.Load` parsed back using `reflect.DeepEqual`. The keys are equal, but Go's unexported FIPS key state stores `dP`/`dQ` as byte strings whose length depends on how the key was built. The test now compares the key with `Equal` and the rest of the config with `DeepEqual`. Logged as E-016.

## Decisions
- **Fix the test, not the loader**: the loader parses correctly. A reflection walk over the failing keys showed the only difference is `Precomputed.fips.dP` or `dQ`: 128 bytes from `rsa.GenerateKey`, 127 after a PKCS #1 round trip when the top byte is zero. Every exported field matched and `Equal` was true.
- **`takeKey` removes the key from both configs before `DeepEqual`**, so the rest of the config is still checked field by field and the key is checked with `(*rsa.PrivateKey).Equal`. Guarded for nil because `Equal` on a nil key panics.
- **No learned rule**: first occurrence (count 1). No other test in the repo deep-compares a crypto key (checked with grep over `DeepEqual`/`cmp` callers mentioning rsa, ecdsa, ed25519 or keys).

## Files changed
- `backend/internal/config/config_test.go`: `takeKey`, key compared with `Equal`.
- `.docs/agent/errors.md`: E-016.

## Verification
- Reproduced before the fix: 2 failures in `go test -race -count=100 ./internal/config/ -run 'TestLoad$'`.
- After: `go test -race -count=200 ./internal/config/` passes.
- Mutation check: a different key in the expected config fails `TestLoad/github_app`.

## Errors hit
- [E-016](../errors.md)

## Open questions
- none

## Next steps
- none
