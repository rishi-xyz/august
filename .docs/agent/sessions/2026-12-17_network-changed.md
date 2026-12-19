---
session: network-changed (parallel worktree agent, flaky ERR_NETWORK_CHANGED)
date: 2026-12-17
status: done
---

# 2026-12-17: Root-cause the agent tests' net::ERR_NETWORK_CHANGED flake

## Summary
An agent browser test failed once with `net::ERR_NETWORK_CHANGED` while other worktrees' testcontainers created Docker networks. Reproduced it, confirmed in Chromium's source that nothing can switch the behavior off, and fixed it by running the agent's tests in their own network namespace holding only loopback (`scripts/loopback-only.sh`, used by `agent`'s `test` script). A previous agent's uncommitted navigation-retry wrapper was dropped.

## Decisions
- **Cause**: Chromium's browser process watches the host's interfaces over netlink (`AddressTrackerLinux`). On any address change the network service flushes its socket pools with `ERR_NETWORK_CHANGED`, failing every request still connecting or waiting for a socket, even to 127.0.0.1. `docker network create` adds a bridge address, so it triggers this; Playwright then reports the goto as the error or as "interrupted by another navigation to chrome-error://chromewebdata/".
- **No Chromium flag exists**: the only knob, `HttpNetworkSessionParams::ignore_ip_address_changes`, is not set from any switch in `network_session_configurator` or `network_context`, and `NetworkChangeNotifier::CreateIfNeeded` on Linux always builds the netlink notifier (the mock one is test-only). Checked in the Chromium sources, not from memory.
- **Isolate the tests' network instead of retrying**: a retry around `page.goto` (the previous agent's `navigate.ts`) only covers gotos; a link click, form submit or `fetch` hit by the same flush would still fail. A namespace with only `lo` means host interface changes never reach the browser, for every kind of request. The test app and Chromium both live in the vitest process tree, so loopback is all they need.
- **Mapped root inside the namespace**: bringing `lo` up needs CAP_NET_ADMIN in the new user namespace. Files created are still owned by the caller outside; Playwright already passes `--no-sandbox`, so Chromium runs as uid 0 there.
- **Fallback when user namespaces are refused** (e.g. Ubuntu 24.04's AppArmor restriction on CI runners): run as is with a note on stderr. CI runs `test-go` and `test-ts` one after the other, so nothing creates networks during the agent tests there; the flake needs parallel worktrees, which only happen locally.
- **No retry in product code**: in production the agent runs in a sandbox container whose networks are all joined before it starts (`box.start` in `runner/sandbox/docker/box.go`), and the container's namespace never sees host bridges. Nothing changes its interfaces mid-run, so handling the error there would be dead code.
- **Left `explore.test.ts`'s own browser setup alone**: the previous agent had switched it to `useTestEnv()`; that is unrelated to this fix and another agent (4.4) is editing the explore files, so it stays out of this change.

## Files changed
- `scripts/loopback-only.sh`: new; runs a command in a loopback-only network namespace, or as is where user namespaces are refused.
- `agent/package.json`: `test` runs vitest through it.
- `agent/README.md`: notes where the agent tests run.
- `.docs/agent/errors.md`: E-015.

## Errors hit
- [E-015](../errors.md): the flake itself.
- While reproducing, the create/remove loop first used Docker's default pools, which other worktrees had nearly used up ("all predefined address pools have been fully subnetted"); switched it to explicit `10.254.x.0/24` subnets.

## Verification
- Synthetic repro (40 s of gotos and clicks against a local server, Chromium pinned to one CPU, two `docker network create/rm` loops): 9 gotos failed with `ERR_NETWORK_CHANGED` and 287 were interrupted by Chromium's error page; the same run inside the namespace: 0 of either.
- `make check test`: passed (agent 26/26, isolated).
- Agent suite under the same churn: plain `vitest run` failed 2 of 5 runs (`page.goto: net::ERR_NETWORK_CHANGED at http://127.0.0.1:41839/`); `pnpm test` (isolated) passed 8 of 8.

## Open questions
- `backend/internal/config` `TestLoad/github_app` failed once in `make check test` and 1 of 30 runs under `go test -race -count=30`, unrelated to this change (it compares a generated `*rsa.PrivateKey` with the parsed one through `reflect.DeepEqual`). Coordinator: worth its own fix.

## Next steps
- If CI ever runs suites in parallel, enable unprivileged user namespaces on the runner (`sysctl kernel.apparmor_restrict_unprivileged_userns=0`) so the isolation applies there too.
