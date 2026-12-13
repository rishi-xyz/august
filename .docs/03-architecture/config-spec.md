# `august.yml` specification (v1)

> **TL;DR:** an optional file at the repo root (or `.github/august.yml`) that tells August how to build, boot and test the app. Everything has detection-based defaults; the file is an escape hatch. The parser and validator are the Go types in `runner/config` (built in 3.4); a JSON Schema for editors will be generated from them ([R2](../rules/workflow/dry.md), checklist 3.7). Secrets are referenced by name, never inlined.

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
  oidc: {}                        # mock sign-in provider: OIDC_ISSUER, OIDC_CLIENT_ID, OIDC_CLIENT_SECRET

setup:                            # run in order, each in a fresh container from the app image, after services are ready
  - pnpm prisma migrate deploy
  - pnpm db:seed

users:                            # test users per role; setup creates them (it gets them as AUGUST_TEST_USERS)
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
- **The file lives at `august.yml` or `.github/august.yml`;** both at once is an error. It may be at most 256 KiB.
- **Unknown keys are an error** (catches typos); there is a `x-` prefix for extensions.
- **Every problem is reported at once,** with its field and line, as one Blocker finding (step `config`) that stops the run. `TestSpecExample` parses the example above, so it stays valid.
- **Paths** (`dockerfile`, `compose`, report paths) must stay inside the repository. **Hosts** in `network.allow` follow the sandbox rules: names only, no IP addresses.
- Values are checked against fixed lists: build presets `node python ruby go`; services `postgres mysql redis mailpit oidc` (`oidc` needs `users`); report format `junit`; `security.dynamic` `off passive`; `fail_on` uses the API's severities.
- Durations use Go syntax (`90s`, `15m`).
- A secret that's referenced but missing → a **Blocker** naming it.

## What the app is given (`runner/boot`)
- **Services:** postgres `18-alpine`, mysql `8.4`, redis `7.4-alpine`, mailpit `v1.35.0` unless `version` says otherwise (a bare `16` becomes `16-alpine` where the default is alpine). Throwaway credentials `august`/`august`, database `app`, on the run's private network.
- **`oidc`** is August's mock OpenID Connect provider (`august idp`, from the runner image). Point the app's sign-in at `OIDC_ISSUER` (`http://oidc:9400`, with discovery) using `OIDC_CLIENT_ID` and `OIDC_CLIENT_SECRET`. It supports the authorization code flow with PKCE, `client_secret_basic` and `client_secret_post`, ID tokens signed RS256 with a key made per run, and userinfo. Its sign-in page lists the `users` by email and role; the agent signs in by picking one. It gets their emails and roles, never their passwords. Apps that hard-code Google or GitHub need a generic OIDC provider for test runs, switched on by these variables.
- **Stripe test mode:** put the test keys in `app.secrets` and allow Stripe's hosts in `network.allow`: `api.stripe.com` for the server, and for Stripe.js or Checkout in the browser hosts such as `js.stripe.com`, `checkout.stripe.com` and `m.stripe.network`. Stripe cannot call into a sandbox, so **webhooks do not arrive**; flows that wait for one are not testable yet.
- **Environment,** later entries winning: `POSTGRES_URL`, `MYSQL_URL`, `REDIS_URL`, `SMTP_URL` / `SMTP_HOST` / `SMTP_PORT` for the services, and `DATABASE_URL` when there is exactly one database; then `app.env`; then `PORT`; then `app.secrets`.
- **Setup** commands run through `sh -c` with that environment plus `AUGUST_TEST_USERS`, a JSON list of `{role, email, password}`, so a seed script can create the users. Each has 10 minutes. The app itself never gets the users' passwords.
- **Start:** `app.start` through `sh -c`, else the image's command. **Health:** `GET http://app:<port><health.path>` from inside the network must answer 2xx (redirects are not followed) within `health.timeout`. If the app exits first, the run stops at once with its log.
- When the file is absent, the resolved config (from detection) is shown in the dashboard and can be copied into a new file.
- Schema versions: `version: 1` now; breaking changes bump the version, and the runner supports N and N-1.
