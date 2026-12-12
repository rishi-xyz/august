# `august.yml` specification (v1)

> **TL;DR:** an optional file at the repo root (or `.github/august.yml`) that tells August how to build, boot and test the app. Everything has detection-based defaults; the file is an escape hatch. It's validated against a JSON Schema generated from the Go types in `runner/config` ([R2](../rules/workflow/dry.md)). Secrets are referenced by name, never inlined.

## Full example
```yaml
version: 1

app:
  build:                          # one of: dockerfile | compose | preset
    dockerfile: Dockerfile        # or compose: docker-compose.yml + service: web
  start: pnpm start               # overrides the image CMD (optional)
  port: 3000
  health:
    path: /api/health
    timeout: 120s
  env:                            # non-secret env
    NODE_ENV: test
  secrets:                        # names of secrets stored in the dashboard
    - STRIPE_TEST_KEY
    - NEXTAUTH_SECRET

services:                         # presets, started on the run network
  postgres: { version: "16" }     # exposes DATABASE_URL to app
  redis: {}                       # exposes REDIS_URL
  mailpit: {}                     # SMTP_URL; agent reads mail via API

setup:                            # run in order inside the app container, after services are healthy
  - pnpm prisma migrate deploy
  - pnpm db:seed

users:                            # test users per role, created by setup or listed here
  - role: admin
    email: admin@example.test
    password_secret: TEST_ADMIN_PASSWORD
  - role: member
    email: member@example.test
    password_secret: TEST_MEMBER_PASSWORD

auth:
  login_url: /login               # hint for the agent's login recording
  totp_secret: TEST_TOTP_SEED     # optional

tests:                            # existing suites
  - name: unit
    run: pnpm test -- --reporter=junit --outputFile=reports/unit.xml
    report: { format: junit, path: reports/unit.xml }

flows:
  impact: true                    # impact mode (default true)
  smoke: [sign-in, create-project, checkout]
  explore:
    enabled: true
    max_flows: 8
    ignore_paths: ["/admin/debug/**"]
  mask_selectors: ["[data-sensitive]"]   # redacted in screenshots and video

security:
  static: true                    # semgrep + osv-scanner + gitleaks
  dynamic: passive                # off | passive (ZAP baseline)
  fail_on: high                   # minimum new severity that fails the check

network:
  allow: [api.stripe.com]         # egress allowlist at runtime (registries are allowed during build only)

limits:
  timeout: 30m
```

## Rules
- **Unknown keys are an error** (catches typos); there is a `x-` prefix for extensions.
- Durations use Go syntax (`90s`, `15m`).
- A secret that's referenced but missing → a **Blocker** naming it.
- When the file is absent, the resolved config (from detection) is shown in the dashboard and can be copied into a new file.
- Schema versions: `version: 1` now; breaking changes bump the version, and the runner supports N and N-1.
