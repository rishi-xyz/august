# Sandbox

> **TL;DR:**
> - One `Provider` interface ([ADR-0005](../decisions/0005-sandbox-providers.md)).
> - Each run gets a private network with the **app** containers (customer code, DB, stubs) and a separate **agent** container (ours).
> - Egress is default-deny. Everything is destroyed after the run.
> - Docker + gVisor first; the self-hosted provider runs on the customer's runner.

## Provider interface (Go, `runner/sandbox`)
Built in 3.1. Callers use only these two interfaces ([`sandbox.go`](../../runner/sandbox/sandbox.go)):
- **`Provider`:** `Name`, `Create(spec) → Sandbox` (network and budget, no containers yet), and `Sweep` (destroy sandboxes past their TTL, including those left by a crashed runner).
- **`Sandbox`:** `Start` (a container, reachable by its name on the run network), `Exec`, `CopyIn`/`CopyOut` (tar streams), `Logs`, `Runtime` (the runtime actually in use), and `Destroy` (idempotent; afterwards every method returns `ErrDestroyed`).

`Spec` carries the run ID, the sandbox's total **limits** (CPU, memory, disk, pids), a **TTL** (default 30 min, at most 6 h), the **egress allowlist** and the runtime (`runsc`, `runc`, or empty for the strongest available).
- **Egress entries are host names only** (`api.example.com` or `*.example.com`). IP addresses are refused, so the cloud metadata address and internal networks can never be allowed.
- **Limits are for the whole sandbox.** Each container reserves its share from a shared `Budget` before it starts; a limit it leaves at zero reserves a quarter of the sandbox's. A container that doesn't fit fails with `ErrOverBudget`, so the containers together never exceed the sandbox's limits.
- **Container roles:** `app` (customer code, untrusted), `service` (database or stub), `agent` (ours), `builder` (builds untrusted code) and `scanner` (our security scanners, [test-phases](test-phases.md#security-phases-runnersecurity-built-in-47)). Container names are DNS labels.

| Provider | Where | Isolation | Status |
|---|---|---|---|
| `docker` | Local dev; our cloud MVP | gVisor `runsc` runtime when available. Without it (local dev), plain `runc` plus a warning | MVP |
| `selfhosted` | Customer's GitHub Actions / self-hosted runner | Whatever the customer's runner gives (Docker on the runner); their infrastructure, their trust. It is the Docker provider, run by `august run` on their machine ([runner README](../../runner/README.md), [ADR-0010](../decisions/0010-self-hosted-cli-and-action.md)); no gVisor on GitHub's hosted runners | MVP |
| `firecracker` | Our cloud at scale | microVM per run | later |

## Docker provider (`runner/sandbox/docker`)
Built in 3.2. Every resource carries the labels `dev.august.sandbox=<run id>` and `dev.august.expires=<unix time>`; `Destroy` and `Sweep` select by them, so a crashed runner's leftovers are found.
- **Runtime:** gVisor (`runsc`) when the daemon has it, else `runc` with a logged warning. A spec that requires `runsc` fails with `ErrUnavailable` where it is missing.
- **Network:** one `internal` bridge network per run (`august-run-<id>`); containers find each other by name. With an `EgressImage`, `Create` also makes the routed network for the proxies, so a run never fails for capacity halfway through. When Docker is out of address pools, `Create` fails with `ErrCapacity`: nothing ran, so the runner requeues the job.
- **Egress** (`runner/egress`, `august egress`): with an allowlist, the provider starts the proxy from `Options.EgressImage` ([`deploy/images/runner`](../../deploy/images/runner/Dockerfile)). It is the only container that is also on a network with a route out (`august-run-<id>-out`); it runs read-only as a non-root user, with limits of its own outside the run's budget.
  - Every other container gets `HTTP(S)_PROXY=http://egress:3128`, and `NO_PROXY` set to the containers already started, so **start dependencies first**.
  - The proxy handles CONNECT and plain HTTP, on ports 80 and 443 only, to allowlisted host names only. It resolves names itself and dials only public addresses, so an allowed name that resolves to the metadata service, the host or a private network is refused too.
  - Without `EgressImage`, a spec with an allowlist fails with `ErrUnavailable`: it is never silently ignored.
- **Each container:** all capabilities dropped except `CHOWN DAC_OVERRIDE FOWNER FSETID KILL SETGID SETUID NET_BIND_SERVICE`; `no-new-privileges`; an init process; CPU, memory (no swap) and pid caps from the `Budget`; logs capped at 10 MB.
- **Builder** containers (role `builder`, [ADR-0009](../decisions/0009-rootless-buildkit-builds.md)) keep only `SETUID` and `SETGID`, with seccomp and AppArmor unconfined and `no-new-privileges` off, which rootless BuildKit needs. They use the **build proxy** `egress-build` (registries in `Spec.BuildEgress`, default `DefaultBuildEgress`, plus the run's allowlist). It starts with the first builder and is removed with the last (`Sandbox.Remove`), so containers started after the build never reach registries.
- **Scanner** containers (role `scanner`, built in 4.7) use the **scan proxy** `egress-scan`, which allows `Spec.ScanEgress` only (default `DefaultScanEgress`: `api.osv.dev`) and never the run's allowlist. Like the build proxy, it starts with the first scanner and is removed with the last. Any container on the network could connect to a running proxy; the scan proxy reaches only the OSV API, which is no use for exfiltration beyond what the app's own allowlist gives it.
- **`LoadImage`** treats the tarball as hostile: it rewrites every name inside it (`manifest.json` RepoTags, `index.json` name annotations, the legacy `repositories` file) to `august-run-<id>:<n>` before the daemon sees it, so a compromised build cannot retag images other sandboxes use. The tarball is capped at the disk limit. `Destroy` and `Sweep` remove **tags**, never image IDs, since a build can produce an image identical to a shared one.
- **`Start` refuses another sandbox's images.** The daemon uses a local image before pulling, so a container could otherwise start from another run's build. Names in `august-run-*` other than the sandbox's own are refused under every spelling (`docker.io/library/…`, by digest), and so are image IDs and ID prefixes. Without the check, all four spellings in `TestLoadImage` started the other run's image.
- **Not yet enforced:** the disk limit (Docker's size option needs overlay2 on xfs with project quotas), and killing an exec past its timeout (Docker has no API for it; the process ends with the sandbox).
- **Tests:** `TestScannerProxy` checks that a scanner reaches its own host but not the run's allowlist, and that the proxy ends with the last scanner. `TestEgress` builds the runner image and checks that example.com is reachable through the proxy, while example.org, 1.1.1.1 and the metadata address are not, and nothing is reachable without the proxy. `runner/sandbox/sandboxtest` is the conformance suite every provider must pass: exec, timeouts, name-based networking, **no egress** (1.1.1.1, the metadata address, example.com), copy in/out, logs, budget, destroy, sweep, and refusing another sandbox's container.

## Cloud runs
Built in 4.9 ([ADR-0011](../decisions/0011-cloud-job-containers.md)). With `AUGUST_LAUNCHER=docker`, the worker's `run.orchestrate` job starts one **job container** per run on its Docker host (`backend/internal/launch`):
- **Image:** `AUGUST_JOB_IMAGE` ([`deploy/images/job`](../../deploy/images/job/Dockerfile)), the runner binary plus git. Its command is `august job`.
- **What it gets, and nothing else:** the Docker socket; `AUGUST_RUN_ID`, `AUGUST_RUN_TOKEN` and `AUGUST_API_URL` (from `AUGUST_JOB_API_URL`); and the runner and agent images for its sandboxes (`AUGUST_RUNNER_IMAGE`, `AUGUST_AGENT_IMAGE`). It gets no database URL, no GitHub App key and no model key.
- **Hardening:** it runs as a non-root user with the socket's group, with all capabilities dropped, `no-new-privileges`, 1 CPU, 1 GiB and 512 pids. It is removed when it exits. The socket is root on the host, so a runner host carries nothing but runs.
- **Idempotent:** launching a run again removes its earlier job (`august-job-<run id>`) first, since that job's token was replaced.
- **Network:** `AUGUST_JOB_NETWORK`, `bridge` by default. `host` is allowed only locally, so the job reaches the API on localhost.

`august job` (`pipeline.Job`) then runs the run:
1. Fetch the run's config with the run token: the clone URL and token, the secrets and the agent's models.
2. Clone the head commit. A clone that fails, or an invalid `august.yml`, is the run's **blocker** and is reported at once, so the run does not wait for the reaper.
3. Resolve the config, as `august run` does.
4. Run the pipeline. **Impact mode** diffs against the base commit (`repo.Diff`). It replays every flow when impact is off, when there is no base, or when the diff fails.
5. Agents call the **control plane's LLM gateway** with the run token. Their own proxy (`egress-agent`) allows the API's host.

**A model server that is not public** (Ollama on the machine that runs `august run`) uses the same exception as local development below: the CLI names its one `host:port` to the agent proxy (`llm.Provider.ForSandbox`). The app never gets this proxy.

**Local development:** the dev API listens on the developer's machine, which the agent proxy's "public addresses only" rule refuses. `AUGUST_DEV_GATEWAY` (for example `host.docker.internal:8080`) names **one** private `host:port` that agent proxies may dial, never loopback or link-local addresses. Those proxies also resolve `host.docker.internal` to the Docker host. The app's proxy never gets it, and the API's configuration refuses it outside `AUGUST_ENV=local`. `TestDevGateway` checks that the agent reaches it and the app does not.

## Host setup
A runner host needs two networks per concurrent run. Docker's default address pools allow about 30 networks in all, so a runner host sets larger pools in `/etc/docker/daemon.json`:
```json
{ "default-address-pools": [{ "base": "10.200.0.0/16", "size": 28 }] }
```
That is 4096 networks of 16 addresses each, more than any run needs. Pick a base that does not overlap the host's own networks. Install gVisor (`runsc`) as a Docker runtime too; without it the provider falls back to `runc` with a warning.

## Layout of one run
```
network: august-run-<id>   (internal, no default route)
  app        customer app (built from repo)        ← untrusted
  db         postgres / mysql / redis presets       ← from august.yml services
  mailpit    SMTP catcher + API                     ← stub
  oidc       mock OpenID Connect provider            ← stub (services.oidc)
  egress     filtering proxy (allowlist only)        ← the ONLY way out
  agent      Playwright + Chromium (our image)       ← talks to app via http://app.test:<port>
  tests-N    the repo's own test suites (app image)  ← untrusted; one at a time (test-phases.md)
  semgrep…   security scanners, one at a time         ← ours, pinned images (test-phases)
  zap        passive DAST against http://app.test:<port> ← ours; target fixed in code
```

## Networking
- The run network is `internal`. Containers reach the internet **only** through the `egress` proxy, which allows the hosts listed in `august.yml` `network.allow` plus package registries during the **build** step only.
- Stripe test mode is reached through the allowlist. Email goes to Mailpit. OAuth goes to the mock IdP (`oidc`). See [config-spec](config-spec.md#what-the-app-is-given-runnerboot).
- The agent's LLM traffic goes from the agent through the proxy to the control plane's LLM proxy (cloud), or to the BYO provider endpoint (self-hosted). It is **never** routable from `app`.

## Boot process (`runner/boot`)
1. **Clone** at the SHA (shallow; installation token, read-only, TTL ≤ 10 min). Built in `runner/repo`: `git init` + `fetch --depth=1 <url> <sha>` + detached checkout, https only, 10-minute timeout. Git runs with no system or user config, hooks off, submodules and LFS off, no prompts. The token goes in an `Authorization` header set through git's environment (`GIT_CONFIG_*`), so it is in neither argv nor `.git/config`, and it is masked in error text. Symlinks are checked out as links, never followed.
2. **Resolve config:** `august.yml` if present, else **detection** (framework, package manager, Dockerfile, compose, devcontainer). The resolved config is recorded with the run. Built in `runner/detect`:
   - **Stacks:** Node (package manager from the lockfile; port from the framework: Next/Nuxt/Remix/Express/Nest 3000, Vite/SvelteKit 5173, Astro 4321; start from the `start`, else `dev`, script), Python (Django, FastAPI, Flask), Ruby (Rails), Go.
   - **Services and setup** from dependencies: Prisma's datasource provider, `pg`/`mysql2`/`redis`/`nodemailer` and their Python, Ruby and Go equivalents; migrations for Prisma, Django and Rails.
   - **The repository's own Dockerfile** (port from `EXPOSE`) **or compose file** (the built service that publishes a port) wins over a preset, and the image's command replaces the preset's start command.
   - `Resolve` lays the file over the detected values: a value the file sets wins, a section it sets replaces the detected one, then defaults fill the rest (health `/` within 2 min, run timeout 30 min). Every detected or default value carries its evidence for the dashboard.
   - The checkout is read through `os.Root`, so a symlink in the repository cannot point detection outside it. **devcontainer.json** (`.devcontainer/devcontainer.json` or `.devcontainer.json`, comments and trailing commas allowed) only fills gaps, because it describes an editing environment (built in 3.8):
     - Its first numeric `forwardPorts` entry becomes the port when the stack and Dockerfile gave none.
     - The postgres, mysql, redis and mailpit images in its `dockerComposeFile` become services. The editing container itself (`service`) is skipped.
     - Its image or Dockerfile is never the app: the code is mounted into it, and nothing starts the app.
     - `postCreateCommand` is not used as setup. It installs dependencies, which the build already did, and it would fail in a sandbox without egress.
3. **Build:** the repo's Dockerfile or compose, else a stack preset image (Node, Python, Ruby, Go). A dependency cache keyed by lockfile hash is planned, not built: each build starts cold. Builds run in a rootless BuildKit **builder** container inside the sandbox, never on the host daemon ([ADR-0009](../decisions/0009-rootless-buildkit-builds.md)). Built for Dockerfiles in `runner/build`: the checkout goes in as a tarball (`repo.Tar`: no `.git`, links kept as links, owned by BuildKit's user, without what `.dockerignore` names, nor `node_modules` for presets), `buildctl` builds it with the build proxy passed to `RUN` steps, and the image comes out through `LoadImage`. The build has 15 minutes; a failure becomes a `build` Blocker with BuildKit's error and the last 200 log lines. **Presets build the same way:** `build.Prepare` adds a generated `.august.Dockerfile` to the context (`detect.Dockerfile`: pinned base image per preset, install from the lockfile's package manager, the `build` script if any, `PORT` and the start command), so there is one build path to secure.
   - **Compose** (`runner/compose`, `boot/compose.go`): August reads each service's `image` or `build`, `command`, `entrypoint`, `environment`, `depends_on`, `healthcheck` and (for detection only) `ports`, with `${VAR:-default}` filled from `app.env` and the secrets. Other keys (`volumes`, `networks`…) are skipped and listed; services with `profiles` are skipped, as `docker compose up` does. Builds must use the repository (no remote contexts, nothing outside it), and service names must be host names.
   - The app service is built like a Dockerfile, from its context directory with its build args. Every other service with `build` is built the same way; **every `image:` is pulled through the builder** (`build.Pull`, a one-line `FROM`), so an image name from the repository is never resolved by the host daemon and cannot reach images on the host.
   - Services start in `depends_on` order, each waiting for its `healthcheck` if it has one, with small limits each. Services that depend on the app start once it is healthy. The app keeps its compose name as its host name.
4. **Services:** start DB and stubs; wait until ready (2 min). Built in `runner/boot`: each preset is checked over TCP from inside its container (`pg_isready -h 127.0.0.1`, `mysqladmin ping`, `redis-cli ping`, `mailpit readyz`), because the images serve only on a socket while they initialise. Services have small explicit limits.
5. **Setup:** migrate, seed, then create test users (`users:` in config). Each command runs in a fresh container from the app image and is removed afterwards (`Sandbox.Wait`); see [config-spec](config-spec.md#what-the-app-is-given-runnerboot).
6. **Start the app** and wait for the health check (HTTP 2xx on `health.path`, timeout `health.timeout`). A **probe** container from the runner image (`august probe`) polls from inside the network, direct and without following redirects; an app that exits first stops the boot at once.
7. On any failure, produce a **Blocker** finding with the failing step, the last 200 log lines, and a suggested fix (missing env, wrong port…). Config problems (a missing secret, no port) are found before any container starts.

## Limits (defaults, overridable per plan)
CPU 4 · memory 8 GiB · disk 20 GiB · pids 4096 · run TTL 30 min · build step 15 min.
