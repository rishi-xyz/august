# Security rules

> **TL;DR:** no secrets in the repo, validate everything from outside, use least privilege, and keep customer code inside sandboxes. The full threat model comes in `05-security/` (checklist 0.9).

- **Secrets:** come only from the environment or a secrets manager. `.env*` files are gitignored. Never commit keys (guard LR-000; gitleaks in `make check`, so in pre-commit and CI). A false positive is suppressed by fingerprint in `.gitleaksignore`, with a reason comment. The one exception: generated content that changes on every regeneration, where a fingerprint would break each time. That gets an allowlist in `.gitleaks.toml` scoped to the file **and** the value's shape, with a description. Today the only one is the base64 OpenAPI spec embedded in `api.gen.go`.
- **Input:** validate everything from outside: webhooks, the API, LLM output, and files in customer repos.
- **GitHub:** verify webhook signatures. App tokens are least-privilege: read-only on repos, plus write on checks and PR comments.
- **Logs and artifacts:** never log secrets, tokens or customer code. Redact secrets in screenshots and video.
- **Sandbox:** customer code and its install scripts run only inside the sandbox. Egress is default-deny. DAST runs only against our own sandbox, never customer production.
- **Marking:** security-sensitive code carries `// SECURITY:` ([quality.md](quality.md)).
