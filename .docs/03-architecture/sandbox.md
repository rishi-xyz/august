# Sandbox

> **TL;DR:**
> - One `Provider` interface ([ADR-0005](../decisions/0005-sandbox-providers.md)).
> - Each run gets a private network with the **app** containers (customer code, DB, stubs) and a separate **agent** container (ours).
> - Egress is default-deny. Everything is destroyed after the run.
> - Docker + gVisor first; the self-hosted provider runs on the customer's runner.

## Provider interface (Go, `runner/sandbox`)
```go
// Provider creates isolated environments for one run.
type Provider interface {
    Create(ctx context.Context, spec Spec) (Sandbox, error)
}

// Sandbox is one run's isolated environment.
type Sandbox interface {
    // Start launches a container (app, service, or agent) on the sandbox network.
    Start(ctx context.Context, c ContainerSpec) (Container, error)
    // Exec runs a command in a container and streams output.
    Exec(ctx context.Context, c Container, cmd ExecSpec) (ExecResult, error)
    CopyIn(ctx context.Context, c Container, src io.Reader, dst string) error
    CopyOut(ctx context.Context, c Container, src string) (io.ReadCloser, error)
    Logs(ctx context.Context, c Container) (io.ReadCloser, error)
    Destroy(ctx context.Context) error // idempotent
}
```
`Spec` carries resource limits (CPU, memory, disk, pids), a TTL, the egress allowlist, and the runtime (`runsc` or `runc`).

| Provider | Where | Isolation | Status |
|---|---|---|---|
| `docker` | Local dev; our cloud MVP | gVisor `runsc` runtime when available. Without it (local dev), plain `runc` plus a warning | MVP |
| `selfhosted` | Customer's GitHub Actions / self-hosted runner | Whatever the customer's runner gives (Docker on the runner); their infrastructure, their trust | MVP |
| `firecracker` | Our cloud at scale | microVM per run | later |

## Layout of one run
```
network: august-run-<id>   (internal, no default route)
  app        customer app (built from repo)        ← untrusted
  db         postgres / mysql / redis presets       ← from august.yml services
  mailpit    SMTP catcher + API                     ← stub
  mock-idp   OAuth/OIDC mock                         ← stub (when configured)
  egress     filtering proxy (allowlist only)        ← the ONLY way out
  agent      Playwright + Chromium (our image)       ← talks to app via http://app:<port>
```

## Networking
- The run network is `internal`. Containers reach the internet **only** through the `egress` proxy, which allows the hosts listed in `august.yml` `network.allow` plus package registries during the **build** step only.
- Stripe test mode is reached through the allowlist. Email goes to Mailpit. OAuth goes to the mock IdP.
- The agent's LLM traffic goes from the agent through the proxy to the control plane's LLM proxy (cloud), or to the BYO provider endpoint (self-hosted). It is **never** routable from `app`.

## Boot process (`runner/boot`)
1. **Clone** at the SHA (shallow; installation token, read-only, TTL ≤ 10 min).
2. **Resolve config:** `august.yml` if present, else **detection** (framework, package manager, Dockerfile, compose, devcontainer). The resolved config is recorded with the run.
3. **Build:** the repo's Dockerfile or compose, else a stack preset image (Node, Python, Ruby, Go), with a dependency cache volume keyed by lockfile hash.
4. **Services:** start DB and stubs; wait until healthy.
5. **Setup:** migrate, seed, then create test users (`users:` in config).
6. **Start the app** and wait for the health check (HTTP 2xx on `health.path`, timeout `health.timeout`).
7. On any failure, produce a **Blocker** finding with the failing step, the last 200 log lines, and a suggested fix (missing env, wrong port…).

## Limits (defaults, overridable per plan)
CPU 4 · memory 8 GiB · disk 20 GiB · pids 4096 · run TTL 30 min · build step 15 min.
