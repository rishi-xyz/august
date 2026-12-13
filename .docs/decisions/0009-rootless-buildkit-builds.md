# 0009: Build customer images with rootless BuildKit inside the sandbox

- **Status:** accepted (owner, 2026-12-13)
- **Date:** 2026-12-13
- **Deciders:** owner

## Context
Booting a repository means building it: its Dockerfile, its compose file, or a preset's install and build commands. Every `RUN` step is untrusted customer code. A normal `docker build` runs those steps on the host's daemon with the host's runtime, outside the gVisor sandbox ([ADR-0005](0005-sandbox-providers.md)) that is meant to contain them.

## Decision
Builds run in a **builder** container inside the run's sandbox: rootless BuildKit (`moby/buildkit:<version>-rootless`, pinned) with `--oci-worker-no-process-sandbox`. The runner copies the build context in, runs `buildctl` through `Exec`, copies the image out as a tarball and loads it into the provider (`Sandbox.LoadImage`) under a sandbox-scoped name. The builder is removed when the build ends.
- **Builder profile** (probed on Docker 2026-12-13): all capabilities dropped except `SETUID` and `SETGID`; seccomp and AppArmor unconfined; `no-new-privileges` off, because `newuidmap` is setuid. It runs as BuildKit's unprivileged user and stays on the internal run network.
- **Registries during the build only:** the builder reaches the internet through its own proxy, `egress-build`, which allows package and image registries plus the run's allowlist. It exists only while a builder does, so the app, started afterwards, cannot use it.
- **Loaded images** are named `august-run-<run id>:<n>`, capped at the sandbox's disk limit, and removed by `Destroy` and `Sweep`.

## Why
- Untrusted build steps stay inside the sandbox boundary, under gVisor in our cloud, the same as the app.
- Customer Dockerfiles work in our cloud from the start, not only on self-hosted runners.

## Consequences
- **Good:** one build path for cloud, local and self-hosted; no build ever touches the host daemon's runtime.
- **Trade-offs:**
  - The builder runs with seccomp and AppArmor off. Under gVisor the user-space kernel is the boundary, so this matters little; under plain `runc` (local development) it is weaker than the app's profile.
  - `--oci-worker-no-process-sandbox` lets build steps signal BuildKit's own processes. They are the builder's, inside the sandbox, so this costs nothing beyond the build.
  - **Unverified under gVisor:** rootless BuildKit needs user namespaces, and gVisor's support must be confirmed on our cloud hosts before launch.
  - Image tarballs cross from the sandbox to the provider; their size is capped by the disk limit.
  - **Images a repository names** (compose `image:`) are pulled through the builder too, never by the host daemon, which would resolve a name to a local image first. The cost is exporting and loading each such image every run; a pull-through cache can cut it later.

## Alternatives considered
- **Preset images only in the cloud** (Dockerfiles on self-hosted runners only): safest and simplest, but many repositories would not boot in the cloud.
- **The host daemon's `docker build`:** everything works, but customer code runs outside the sandbox. Local development only, if ever.
