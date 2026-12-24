---
session: ac8b140b-1813-4c20-adcc-f4b672cd9a9c
compaction: 1
trigger: auto
created: 2026-12-24T16:26:45+05:30
status: auto
---

# Compaction 1 — session ac8b140b

## Decisions

Decisions are in the [session note](2026-12-24_ac8b140b.md#decisions). At this point (a) was built but not committed, and (b) was only planned: per-org settings, sealed with the org's data key, public addresses only, the key re-entered when the address changes.

## Compaction summary

<summary>
## 1. Primary Request and Intent
User (Rishi / git "Hrishikesh Rana", repo `/home/rishi/Rishi/projects/august`) asked, verbatim:
> "can i not use any other provider or like a free model ? or local one ? cuz i don't want to pay or use cheap models like deepseek or kimi ones for testing ? make api like good so that any user can select and replace the models they want to use ?"

Intent: (1) test August with free/cheap/local models (OpenRouter free, DeepSeek, Kimi, Ollama) instead of paid Claude; (2) design the API so **any user can select and replace the models they use**. I chose three subtasks (checklist item **4.10**): **(a)** providers for control plane, CLI and Action (built, NOT yet committed); **(b)** per-org model settings API; **(c)** dashboard settings page.

Final reply must answer the question directly (yes; how to use it free/cheap today; honest limits) and, since web searches were used, include a "Sources:" list of markdown links (e.g. https://docs.ollama.com/api/anthropic-compatibility, https://api-docs.deepseek.com/guides/anthropic_api, https://api-docs.deepseek.com/quick_start/pricing, https://openrouter.ai/docs/api/reference/limits, https://openrouter.ai/docs/api/api-reference/anthropic-messages/create-a-message, https://platform.kimi.ai/docs/pricing/chat, https://ai.google.dev/gemini-api/docs/openai).

## 2. Standing instructions / constraints (keep applying)
- **CLAUDE.md rules:** check `.docs/agent/code-index/index.md` before writing functions (generated, never hand-edit); DRY no exceptions (jscpd zero clones); obey `.docs/rules/learned-rules.md`; keep session note `.docs/agent/sessions/2026-12-24_ac8b140b.md` current; log errors in `.docs/agent/errors.md` (second occurrence → learned rule); format/lint/typecheck/tests with zero warnings; every exported symbol has a doc comment; TODO format `TODO(owner, #issue): …`; **commit only via `scripts/commit.sh "<one simple line ≤72 chars>"`** after every task/subtask, ticking the checklist in the same commit; never `git commit` directly; no body/trailers. "After a compaction, fill in the Decisions section of the auto-saved compaction note before continuing" (`.docs/agent/sessions/<date>_<id8>_compaction-<n>.md`).
- **Product safety principle (verbatim):** "The product's AI acts only inside throwaway sandboxes and only **suggests** fixes. No code path may let model output commit, merge, push or touch customer infrastructure."
- Learned rules: LR-000 never write private keys/secrets into the repo; LR-001 the Bash tool runs zsh — quote every arg containing `* ? [ ]` (e.g. `'--include=*.go'`), else guard blocks the whole command; use `bash -c`/script files for bash-only syntax (also `g` is an alias in zsh, so don't define function `g`); LR-002 search for existing helpers first; LR-003 generated enum constants always carry type name; LR-004 one-column grids are `grid grid-cols-1`, check pages at 375 px.
- **Memory notes (repo folder `/repos/26d5df872645afcecbbfaa4aa29dec56/`)**, already read: work through checklist autonomously, commit after each task via scripts/commit.sh, stop only for a genuine question or limit, **no agent swarms / no parallel or background agents** (they lag the PC), work in the main session; AI suggests but never executes. Call notes "memories" to the user.
- User preference: honest technical assessments over optimistic framing.
- **Latest system instruction (speed):** "make slow commands finish sooner. Still run every test and check you normally would, just as often, including the slow ones. Split slow commands, such as test suites, into parts that don't depend on each other and run them at the same time in one tool call. When you write a script to check or measure something, make it finish in about a minute… Don't save time in a way that could overload the computer, damage the user's project, or make the results less reliable. Before deleting something you didn't create, look at what it contains, and ask first if it holds anything the user didn't mention."
- Privacy: never send user's name/email/project to outside services; don't push/publish without ask; stop only processes I started; never put credentials in memory/repo. Pronouns: they/them. Scratchpad: `/tmp/claude-1000/s/227283493212/scratchpad` (give full absolute paths if mentioned).
- Security rules in repo: security-sensitive code carries `// SECURITY:`; errors never quote keys.
- Don't pull a local model without asking (disk ~2 GB free, 96% used; RTX 3050 4 GB VRAM, 15 GB RAM). Ollama 0.31.1 installed, not running as a service; only `nomic-embed-text` (embedding, no chat) present.

## 3. Key Technical Findings
- Ollama, DeepSeek, Kimi, OpenRouter all serve Anthropic's Messages API → no OpenAI translation layer (ADR-0012); OpenRouter fronts other vendors.
- DeepSeek/Ollama ignore `output_config.format` (structured output) → schema goes in the prompt. DeepSeek rejects `type:"custom"` tools (our tools omit type, fine). Ollama doesn't support `tool_choice`.
- DeepSeek prices (checked 2026-12-24, peak): flash $0.30 in / $0.006 cached / $1.20 out; v4-pro $1.32/$0.044/$3.96; off-peak is half.
- Kimi: base `https://api.moonshot.ai/anthropic`; official pricing page tables empty to scripts, so user must give price/model.
- OpenRouter: base `https://openrouter.ai/api`; replies report `usage.cost`; free models (`:free`) with tools include `z-ai/glm-5.3:free`, `google/gemma-4-31b-it:free`, `nvidia/nemotron-3-ultra-550b-a55b:free`; free limits: 20 requests/min and 50/day with < $10 credits bought (≥$10 → 1000/day). One flow can take up to 40 turns (8 flows max), so 50/day ≈ 1–2 flows.
- Ollama model sizes: qwen3.5:0.8b 1.2 GB, 2b 2.7 GB, 4b 3.3 GB, 9b 6.6 GB; Ollama cloud also at https://ollama.com with key.
- Go SDK v2.22.0 sends API key as `Authorization: Bearer`; `WithoutEnvironmentDefaults()` used so `ANTHROPIC_*` env never leaks to other providers.

## 4. Files and Code (all uncommitted working tree, subtask (a))
**New (runner):**
- `runner/llm/provider.go`: `ErrSettings`, `Provider*` name consts, `presets`, `ProviderNames()`, `TokenPrice{Input,Output,CacheRead*}`, `Settings{Provider,BaseURL,Key,Model,Models,Prices}`, `Provider{Name,BaseURL,Models,Structured,key,prices,settings}`, `NewProvider(Settings)`, `Purposes()`, `(p) ClientModels()`, `(p) Settings()`, `(p) ForSandbox() (sandboxed, private host:port, err)` (localhost → host.docker.internal; https on 443 → "" private).
- `runner/llm/env.go`: `EnvProvider/EnvKey/EnvBaseURL/EnvModel/EnvModels/EnvPrices` = `AUGUST_LLM_PROVIDER/API_KEY/BASE_URL/MODEL/MODELS/PRICES`, `FromEnv(getenv)` (nil,nil when nothing set), `Settings.Env()`, `TokenPrice.String()`.
- `runner/llm/probe.go`: `ErrNoTools`, `Probe`, `(c *Client) ProbeModels(ctx)`.
- `runner/llm/provider_test.go`; `runner/cmd/august/models.go` (`august models` command: checks each model with one small tool call).
**Modified (runner):** `runner/llm/llm.go` (`(p *Provider) Check(body)` allows only configured models; `NewClient(p, opts ...option.RequestOption)`; `(p) cost`), `runner/llm/prices.go` (`flat`, DeepSeek models/prices, `Usage.Reported/BYOK/Details`, `reported()`; `ClientModels` func removed), `runner/llm/gateway.go` (GatewayKeyEnv and AnthropicHost removed; GatewayTokenEnv kept), `runner/llm/llmtest/llmtest.go` (`(f *Fake) Provider(t, llm.Settings)`), `runner/llm/gateway_test.go`, `runner/cmd/august/{main,gateway,run}.go` (`modelProvider(getenv)`; Options.LLM + DevGateway), `runner/pipeline/{pipeline,phases}.go` (`Options.LLM *llm.Provider` replaces LLMKey), `runner/flows/{flows,flows_test}.go` (`LLM.Provider` replaces Key), doc comments in `runner/sandbox/docker/docker.go`, `runner/egress/egress.go`.
**Modified (backend):** `backend/internal/config/config.go` (`LLM{Provider *llm.Provider; RunBudgetUSD}`), `config_test.go`, `backend/internal/gateway/gateway.go` (`Models()`, `Call`, `AskForRun(ctx, run, Prompt)`, `AskForRepo(ctx, orgID, repoID, Prompt)`), `gateway/message.go` (`Prompt.Body(to *llm.Provider)`, `schemaPrompt`, `unfence`), new `gateway/message_test.go`, `triage/{fix,triage,rules_test,triage_test}.go` (`fixPrompt`), `setup/refine.go`, `api/runner_ops.go` (`s.LLM.Models()`), `testutil/anthropic.go` (`LLM(t, budget)`), other tests calling `.LLM(t, …)`.
**Docs/config:** `.env.example`, `action/action.yml` + `action/run.sh` + `action/README.md` + `action/test/run_test.sh` (new inputs `llm-provider`, `llm-model`), `runner/README.md` (new "### AI models" section), `.docs/decisions/0012-model-providers.md` (new) + decisions README row, `.docs/03-architecture/{api,test-agent,sandbox}.md`, `.docs/05-security/threat-model.md` (provider keys row), `.docs/checklist.md` (item 4.10 with (a) ✓), `.docs/agent/sessions/2026-12-24_ac8b140b.md` (session note with decisions).
**Pre-existing, not mine:** ` M .docs/agent/sessions/2026-12-22_d71f4fa7.md`, `?? .docs/agent/sessions/2026-12-23_475886c9.md` (stub from hooks) — `commit.sh` stages everything, so they'll be included (normal for this repo).

## 5. Errors and fixes
- zsh `g()` alias clash → used a bash script file.
- Guard LR-001 blocked a whole command with unquoted `--include=*_test.go`; nothing ran; re-ran with quoting via helper `/tmp/claude-1000/s/227283493212/scratchpad/sub.py` (`sub(path,*pairs)` asserts and replaces; run with `PYTHONPATH=<scratchpad>`).
- Unused `llm` import in `runner/pipeline/phases.go` → removed. `triage_test.go:39` missing `t` arg → fixed.
- OpenRouter "Missing Authentication header" with key `dummy`: not a bug; it says that for any key not shaped `sk-or-…`; with a well-formed fake key it answers "User not found." both by curl and through `august models`.

## 6. Checks run and results
- `go vet ./runner/...`, `go test ./runner/llm/... ./runner/flows/ ./runner/cmd/...`: pass.
- `go vet ./backend/...`; `go test` of backend gateway, config, triage, setup, api: pass.
- golangci-lint runner and backend: 0 issues (run before later docs-only edits; Go code unchanged since).
- `bash action/test/run_test.sh`: "run_test: ok" (incl. new "model provider" case).
- `august models` live wiring: my temporary Ollama on 127.0.0.1:11499 (stopped afterwards) returned a proper 400 "does not support chat" for the embedding model; OpenRouter, DeepSeek, Kimi each answered 401 to a dummy key (addresses/format right).
- NOT run yet: full `make check test` (pre-commit), `runner/pipeline` tests, race tests, jscpd (`make lint-dupes`), check-links (`make check-docs`), gen-check, index, lint-ts, TS tests, shellcheck. No real model has driven the agent yet (needs a user key or disk space for a local model).

## 7. All user messages
- The single request quoted in section 1.
- "Tool loaded." (automatic turn after ToolSearch, no new request.)
- (System-injected instruction about slow commands, quoted in section 2.)

## 8. Pending Tasks
1. Verify and commit (a): run the independent parts in parallel first (e.g. `make check-docs`, `make lint-dupes`, `go test -race ./runner/...`, `go test -race ./backend/...`, `make lint-ts`), then `scripts/commit.sh "Let any Messages API provider and model be configured"` (≤72 chars; its pre-commit hook runs `make check test`; don't edit files while it runs; use long timeout/background).
2. **(b) per-org settings API**, planned design: migration `00022_org_llm.sql` (org_id PK → org_keys, provider, base_url, encrypted key, models jsonb, prices jsonb, updated_by, timestamps); sqlc queries; reuse `backend/internal/secrets` envelope encryption (refactor org-key part of `Put` into a shared helper to seal/open an org-level value); gateway resolves provider per org (org's own setting, else August's default; `Models(ctx, orgID)`; budget still applies); OpenAPI `GET/PUT/DELETE /v1/orgs/{org}/llm` + `POST …/llm/test` (uses `ProbeModels`, rate-limited), capability `manage_repos`; key is write-only (`has_key`), and must be re-entered when provider or base URL changes (prevents sending the stored key elsewhere). SECURITY for org-supplied base URLs: https only, public addresses only (reuse `egress.Proxy.Dial`/`PublicIP` with a one-host policy in an http.Client passed via `option.WithHTTPClient`), no cross-host redirects, cap response size; `ollama`/localhost not selectable for cloud orgs. Regenerate with `make gen`; tests (API, rbac/openapi tests); docs (api.md, data-model.md, threat-model).
3. **(c) settings page** `/[org]/settings/…` (models): pattern from `apps/web/src/app/(app)/[org]/settings/runners/page.tsx`, `settingsNav` in `@/config/nav`, `Panel`, `can(org, …)`, `serverApi`, `repo-secrets.tsx`; use modern-web-guidance skill for UI; check 375 px. Possibly update `apps/web/src/content/marketing.ts:186` wording.
4. Tick checklist 4.10 parts, update session note, commit each subtask.
5. Final answer to user: how to use free/cheap/local now (commands from `runner/README.md#ai-models`, `august models`), honest caveats (50 free requests/day on OpenRouter, small local models on 4 GB VRAM will likely get lost in long flows, free models may keep data, disk only ~2 GB free, no real model tested yet, `.env` uses new `AUGUST_LLM_*` names replacing `AUGUST_ANTHROPIC_*`), and offer to test with a key or pull a small model if they want.

## 9. Current Work / Next Step
Just finished the last doc edits for (a) (sandbox.md, threat-model.md) and confirmed OpenRouter auth works; was reading the Makefile/pre-commit hook to plan running checks. Next step: run the checks for (a) in parallel parts, fix anything found, commit (a) via `scripts/commit.sh`, then start (b) — as I told the user: "I'll build it in three commits: (a) provider config for the server and CLI, (b) per-org settings in the API, (c) the dashboard page."
</summary>
