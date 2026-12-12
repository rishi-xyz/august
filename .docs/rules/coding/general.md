# General design rules

> **TL;DR:** small units with clear names and explicit dependencies, and nothing hidden.

- **Size:** functions around 50 lines or fewer, files around 400 lines or fewer. Beyond that, split. Cyclomatic complexity 15 or less (`cyclop`).
- **Naming:** names say intent. No abbreviations beyond common ones (`ctx`, `id`, `url`). Language-specific conventions are in [go.md](go.md) and [typescript.md](typescript.md).
- **No global state:** pass dependencies explicitly through constructors. Define interfaces where they're consumed, not where they're implemented.
- **Errors:** never swallow or ignore an error. Add context when passing it up. Language specifics are in the language files.
- **Logging:** structured logs only. Every request and run carries `run_id` / `trace_id` through OpenTelemetry. Never log secrets, tokens or customer code (see [security.md](security.md)).
- **Dependencies:** add one only with a reason recorded in the commit's PR or ADR. Pin versions. Renovate handles updates. Avoid AGPL dependencies (they would conflict with the open-core model, see [ADR-0003](../../decisions/0003-open-core-licence.md)).
- **DRY** applies everywhere: [R2](../workflow/dry.md).
