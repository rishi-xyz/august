# @august/agent

The August test agent (Apache-2.0). It runs in its own container inside a run's sandbox and drives a headless Playwright browser against the app under test: explore, replay, heal, capture. Design: [`.docs/03-architecture/test-agent.md`](../.docs/03-architecture/test-agent.md).

```sh
pnpm --filter @august/agent test   # runs in a loopback-only network namespace: scripts/loopback-only.sh
```
