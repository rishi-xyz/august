# August

> Codename. AI end-to-end testing for GitHub repos: every pull request is built in a throwaway sandbox (our cloud or your own CI runner), tested in a real browser by an AI agent, scanned for security issues, and reported back to the PR, with evidence. The AI suggests fixes; it never commits.

## Where to start
- **Docs:** [`.docs/README.md`](.docs/README.md): vision, research, product, architecture, rules.
- **Work queue:** [`.docs/checklist.md`](.docs/checklist.md).
- **Rules (mandatory):** [`.docs/rules/README.md`](.docs/rules/README.md). The agent summary is in [`CLAUDE.md`](CLAUDE.md).

## Layout
| Path | What | Licence |
|---|---|---|
| `api/` | OpenAPI spec: the single source of every HTTP contract | proprietary |
| `backend/` | Go control plane: API + worker | proprietary |
| `runner/` | Go `august` CLI: sandbox, boot, phases, report | Apache-2.0 |
| `agent/` | TypeScript + Playwright test agent | Apache-2.0 |
| `action/` | GitHub Action for self-hosted runs | Apache-2.0 |
| `apps/web/` | Next.js landing page + dashboard | proprietary |
| `packages/shared/` | Shared TS (generated API types, schemas) | proprietary |
| `deploy/` | Docker Compose (local), images, later Terraform | proprietary |
| `scripts/` | Repo tooling: `commit.sh`, `setup.sh`, `check-links.sh` | proprietary |

## Quick start
```sh
scripts/setup.sh   # once: git hooks
make help          # list commands
make check         # everything CI checks
```
Commit only with `scripts/commit.sh "<one line>"`. See [R6](.docs/rules/workflow/commits.md).
