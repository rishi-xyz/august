# August GitHub Action

Boot your app in a throwaway sandbox on your own GitHub Actions runner and test it end to end. The Action runs the open-source [`august` CLI](../runner/README.md) on the job's runner with the runner's Docker, so your code and secrets never leave the job. Apache-2.0: see [LICENSE](LICENSE) and [NOTICE](NOTICE).

> **Status:** the run pipeline behind `command: run` is not built yet (checklist 4.9): today a run checks `august.yml` and ends with exit code 4. `command: validate` works now. No CLI release is pinned yet, so the input `cli-path` is required until the first release. The names `august-dev/august` and `august-dev/action` are placeholders until the product is named.

## How it works
It is a composite Action ([ADR-0010](../.docs/decisions/0010-self-hosted-cli-and-action.md)): one bash step, [`run.sh`](run.sh).
1. It picks the release for the runner's architecture (Linux amd64 or arm64; macOS and Windows runners are refused, because the sandbox needs Docker).
2. It downloads the release named in [`RUNNER_VERSION`](RUNNER_VERSION) and checks its SHA-256 against [`checksums.txt`](checksums.txt), which is **committed in this directory**, never fetched next to the binary. A binary that doesn't match is not run.
3. It runs `august <command> -dir <working-directory> -annotate github`, so problems show up as annotations on the right file and line.

Pinning the Action to a commit therefore pins the CLI too.

## Usage
```yaml
# .github/workflows/august.yml
name: august
on: pull_request # never pull_request_target: it would run a fork's code with your secrets

permissions:
  contents: read

jobs:
  august:
    runs-on: ubuntu-24.04
    timeout-minutes: 30
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          ref: ${{ github.event.pull_request.head.sha }}
          persist-credentials: false
      - id: august
        uses: august-dev/action@<full commit SHA> # placeholder name; pin a SHA, not a tag
        with:
          # Optional: send results to the August dashboard (both or neither).
          token: ${{ secrets.AUGUST_TOKEN }}
          api-url: https://api.example.com # placeholder: your August API's origin
          llm-api-key: ${{ secrets.ANTHROPIC_API_KEY }} # optional: healing and exploring
        env:
          # The secrets your august.yml names (app.secrets, users[].password_secret,
          # auth.totp_secret) are read from the environment under the same names.
          STRIPE_TEST_KEY: ${{ secrets.STRIPE_TEST_KEY }}
      - if: ${{ !cancelled() }}
        uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2
        with:
          name: august-report
          path: august-report
          if-no-files-found: ignore
```
Every action above is pinned by its full commit SHA, which a tag can't change under you.

## Inputs
| Input | Default | Meaning |
|---|---|---|
| `command` | `run` | `run` boots the app and tests it; `validate` only checks `august.yml` |
| `working-directory` | `.` | The checkout to test, relative to the workspace. Nothing outside it is read. |
| `config` | `august.yml`, else `.github/august.yml` | Another `august.yml` path inside `working-directory` |
| `report-dir` | `august-report` | Where `run` writes the report |
| `token` | – | An August org API token (`aug_…`, from **Settings → Runners**). With `api-url`, the run registers itself and uploads its results to the dashboard; without it, nothing leaves the runner. The CLI receives it as `AUGUST_TOKEN`. On a pull request the run is registered with the PR's head commit, read from GitHub's event payload. |
| `api-url` | – | The August API's origin, as `AUGUST_API_URL`; required with `token`. No default, so the token only goes where you point it. `https://` only (`http://` to localhost). |
| `llm-api-key` | – | Your own API key at `llm-provider`, as `AUGUST_LLM_API_KEY`. With it the agent heals broken steps and explores for new flows, within `AUGUST_LLM_BUDGET_USD` (default 5) per run. Only the run's LLM gateway container gets the key; the agent and the app never see it. Without it, approved flows are replayed as they are. |
| `llm-provider` | `anthropic` | Whose models to use: `anthropic`, `openrouter`, `deepseek`, `kimi`, `ollama` or `custom`. The other `AUGUST_LLM_*` settings (per-task models, prices, address) go in the step's `env` ([AI models](../runner/README.md#ai-models)). |
| `llm-model` | the provider's | The model for every task |
| `cli-path` | – | Run this `august` binary instead of the pinned release. It is not checked against a checksum. Required until the first release is pinned. |

`token` and `llm-api-key` are masked in the log (also when they don't come straight from `secrets`), reach the step only as environment variables, and never appear on a command line.

## Outputs and exit codes
The step's exit code is the CLI's, and the output `exit-code` carries it, so a later step can tell "fix your app" from "retry":

| Code | Meaning |
|---|---|
| 0 | Passed (`validate`: the config is valid) |
| 1 | Something in the repository to fix: an invalid `august.yml`, an app that won't boot, findings at or above `security.fail_on` |
| 2 | Usage: a wrong input (a malformed `token` or `api-url` too), or a runner that isn't Linux on amd64 or arm64 |
| 3 | The runner failed: Docker unavailable, a sandbox error, or the CLI download didn't match its pinned checksum. Retry; report it if it persists. |

To act on the code yourself, set `continue-on-error: true` on the step and read `steps.august.outputs.exit-code`.

## Maintainers
- **Releasing:** after `release.yml` publishes a CLI release, run `scripts/release.sh pin vX.Y.Z` on its tag and commit. `pin` rebuilds the release locally (builds are reproducible) and refuses to pin published checksums that differ from the local build. See [runner/README.md](../runner/README.md#releasing).
- **Tests:** `make test-action` (part of `make test`) runs [`test/run_test.sh`](test/run_test.sh): `run.sh` against a CLI built from this commit, a fake release served from a `file://` directory (`AUGUST_RELEASE_URL`), and good, tampered and missing checksums. `make lint-sh` runs shellcheck. CI's `action` job also runs the real `action.yml`.
