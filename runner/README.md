# august: the open-source August runner

The `august` CLI (Apache-2.0, see [LICENSE](LICENSE) and [NOTICE](NOTICE)) boots an app from its repository in a throwaway sandbox and tests it end to end. August's cloud runs it; you can run it on your own machine or CI runner, so your code and secrets never leave it. Design: [sandbox](../.docs/03-architecture/sandbox.md), [test phases](../.docs/03-architecture/test-phases.md), [`august.yml`](../.docs/03-architecture/config-spec.md).

> **Status:** `august validate` works. `august run` has its final command surface, but the run pipeline behind it (boot → tests → flows → security → report) lands as checklist 4.9; until then it checks `august.yml` and exits with code 4. To run it in GitHub Actions, use the [August Action](../action/README.md).

## Install
Each [release](https://github.com/august-dev/august/releases) has static binaries for Linux (amd64, arm64) and a `checksums.txt`. The repository and image names are placeholders until the product is named.

```sh
version=v0.1.0   # the release you want
arch=amd64       # or arm64
curl -fsSLO "https://github.com/august-dev/august/releases/download/$version/august_linux_$arch"
curl -fsSLO "https://github.com/august-dev/august/releases/download/$version/checksums.txt"
sha256sum --check --ignore-missing checksums.txt
install -m 0755 "august_linux_$arch" /usr/local/bin/august
august version
```
From source (Go, see `go.mod`): `go -C runner build -o "$PWD/august" ./cmd/august`.

`august run` needs Docker on the machine. It pulls two images of the same version: `ghcr.io/august-dev/august-runner` (the CLI itself, used inside the sandbox for the egress proxy, health probe and mock sign-in) and `ghcr.io/august-dev/august-agent` (the test agent with Playwright's Chromium headless shell).

## Commands
| Command | What it does |
|---|---|
| `august run` | Boot the app in a Docker sandbox on this machine and test it (self-hosted mode) |
| `august validate` | Check `august.yml`; `-print` shows the config a run would use, with the evidence for every detected value |
| `august version` | Print the version (`-v`, `--version` too) |
| `august help` | List the commands; `august <command> -h` lists a command's flags |
| `august egress`, `probe`, `idp`, `gateway` | Used inside a run's sandbox; you don't call them |
| `august job` | Runs one run in August's cloud, started by the control plane with the run's token (image `august-job`, which adds git); you don't call it |

### Flags of `run` and `validate`
| Flag | Default | Meaning |
|---|---|---|
| `-dir` | `.` | The repository checkout. Nothing outside it is read: a symlink cannot point the runner elsewhere. |
| `-config` | `august.yml`, else `.github/august.yml` | Another `august.yml` path, inside `-dir` |
| `-annotate` | (none) | `github`: report problems on stdout as GitHub Actions annotations, with the file and line |
| `-out` (run) | `august-report` | Directory for the report |
| `-print` (validate) | off | Print the resolved config as YAML |

### Environment of `run`
| Variable | Meaning |
|---|---|
| The secrets `august.yml` names | `app.secrets`, `users[].password_secret` and `auth.totp_secret` are read from environment variables of the same names. Only those names reach the sandbox. |
| `AUGUST_TOKEN` | Org API token (`aug_…`, from **Settings → Runners**): with it, the run registers itself and uploads its results and artifacts to the August dashboard. Without it, nothing leaves the machine. |
| `AUGUST_API_URL` | The August API's origin, e.g. `https://api.example.com`; required with `AUGUST_TOKEN`, and there is no default, so the token only goes where you point it. Must be `https://` (`http://` only to localhost). |
| `AUGUST_REPO`, `AUGUST_BRANCH`, `AUGUST_HEAD_SHA` | The run's repository (`owner/name`), branch and commit, required with `AUGUST_TOKEN`. In GitHub Actions they default to the workflow's own (a pull request's head commit, from the event payload), so a workflow sets none of them. |
| `AUGUST_BASE_SHA`, `AUGUST_PR_NUMBER` | A pull request's base commit and number; defaults as above |
| `AUGUST_LLM_API_KEY` | Your own Anthropic API key. With it the agent heals steps whose element moved and explores for new flows (`flows.explore`); without it, approved flows are replayed as they are. Only the run's LLM gateway container (`august gateway`) gets the key; the agent calls the gateway with a one-run token, and the app never sees either. |
| `AUGUST_LLM_BUDGET_USD` | Most one run spends on model calls (default 5) |
| `AUGUST_RUNNER_IMAGE`, `AUGUST_AGENT_IMAGE` | Other images than the release's, e.g. local builds from `scripts/release.sh images` |
| `DOCKER_HOST` | The Docker daemon to use; the local socket by default |

Secrets are read from the environment only, never from flags, so they stay out of process listings. A malformed `AUGUST_TOKEN` or `AUGUST_API_URL` is a usage error (exit 2) before anything is sent; no message repeats the token.

### The report
Every run writes `<-out>/index.html` (default `august-report/index.html`): one self-contained page with the verdict, phases, findings (most severe first, with suggested fixes as text) and each flow's steps with their screenshots. It has no script and a Content-Security-Policy that blocks every load, so opening it makes no request; screenshots are inlined up to 2 MiB each and 40 MiB in all. Upload it as a CI artifact. Its verdict is judged on this machine alone; with a token, the dashboard's verdict also discounts findings the repository already had.

### Exit codes
Stable, for CI:

| Code | Meaning | What to do |
|---|---|---|
| 0 | Passed (`validate`: the config is valid) | – |
| 1 | Failed: something in the repository to fix: an invalid `august.yml`, an app that won't boot (a blocker), or findings at or above `security.fail_on` | Read the annotations or the report |
| 2 | Usage error: a wrong flag, argument or path | Fix the command line |
| 3 | The runner failed (Docker unavailable, a sandbox error); the repository is not at fault | Retry; report it if it persists |

## Releasing
Maintainers. Releases are reproducible: the same source and Go toolchain give byte-identical binaries (`-trimpath`, no VCS stamp, empty build ID, CGO off).
1. `make release VERSION=v0.1.0` builds `dist/` twice in different paths and fails if any byte differs. `make release-images VERSION=v0.1.0` builds both images for this machine's architecture locally (no push).
2. Push the tag `v0.1.0`. [`release.yml`](../.github/workflows/release.yml) tests the runner, rebuilds the binaries in every job (on amd64 and arm64 machines), refuses to publish unless all builds match, pushes the images as one multi-arch tag each, and creates the GitHub release with `checksums.txt`.
3. On the tag, `scripts/release.sh pin v0.1.0` rebuilds the binaries, refuses to go on unless the published `checksums.txt` matches that build, and writes the version and checksums into `action/`; commit that. The Action then downloads that release and checks it against the pinned checksums.

Only the workflow publishes; the scripts never push.
