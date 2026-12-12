# Observability

> **TL;DR:**
> - OpenTelemetry everywhere. Logs as JSON with `trace_id` / `run_id`, traces through OTLP, metrics scraped by Prometheus, dashboards in Grafana.
> - SLOs cover webhook-to-Check latency and run success.
> - Product metrics (the [PRD](../02-product/prd-mvp.md) goals) are first-class.

## Signals
| Signal | How |
|---|---|
| Logs | `slog` (Go) and `pino` (Node), JSON; fields `ts, level, msg, trace_id, run_id, org_id`; never secrets ([security](../rules/coding/security.md)) |
| Traces | OTel SDK in api, worker, runner and agent; the run's trace spans webhook → job → sandbox → phases → report |
| Metrics | Prometheus `/metrics` on api and worker; the runner pushes per-run metrics with the results |

## Key metrics
| Metric | Type | Why |
|---|---|---|
| `august_webhook_to_check_seconds` | histogram | User-visible latency (SLO) |
| `august_runs_total{status,mode}` | counter | Health of the core loop |
| `august_run_duration_seconds{phase}` | histogram | Where time goes (G3) |
| `august_boot_success_ratio` | gauge (derived) | G1: can we boot repos? |
| `august_findings_total{kind,severity}` | counter | Signal volume |
| `august_finding_not_a_bug_ratio` | gauge (derived) | G2: false-positive rate |
| `august_llm_tokens_total{purpose,model}` / `august_llm_cost_usd_total` | counter | G4: cost per run |
| `august_queue_depth{kind}` | gauge | Worker autoscaling |
| `august_sandbox_active` | gauge | Capacity |

## SLOs (MVP)
| SLO | Target |
|---|---|
| Webhook → Check "in progress" | 99 % under 30 s |
| Runs that end in a terminal state (not stuck) | 99.5 % |
| API availability (non-5xx) | 99.5 % monthly |

Alerts (burn-rate based) go to the on-call channel. Every alert links to a runbook in `07-ops/runbooks/` (written as incidents teach us).

## Customer-facing metrics
The dashboard's **Trends** page ([dashboard](../04-frontend/dashboard.md)) reads from Postgres aggregates, not Prometheus. Customers can export run metrics through OTLP/Prometheus later (enterprise).
