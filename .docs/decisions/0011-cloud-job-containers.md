# 0011: Cloud runs start as job containers with the Docker socket

- **Status:** accepted
- **Date:** 2026-12-22
- **Deciders:** owner

## Context
A cloud run needs a process that clones the commit, drives the sandbox through the Docker API and reports back: the same pipeline that `august run` runs on a customer's runner. The worker decides when a run starts. It holds the database URL, the GitHub App key and the model key, so the run must not happen inside it.

## Decision
The worker's `Launcher` (`backend/internal/launch`) starts one **job container** per run on its Docker host. The container runs `august job` from `deploy/images/job` (the runner binary plus git). It gets the Docker socket, the run's ID and token, the API's URL and the image names, and nothing else. Locally, a dev-only allowance (`AUGUST_DEV_GATEWAY`) lets agent proxies reach the control plane's LLM gateway on the developer's machine; configuration refuses it outside `AUGUST_ENV=local`.

## Why
- The customer's code never runs in the job container. It runs in the sandboxes the job creates, so it is no closer to the control plane's secrets than in a self-hosted run.
- The job is the same code path as `august run`, so cloud and self-hosted runs behave the same.
- The job reaches the control plane only through the runner API, with a token that is scoped to one run and expires.

## Consequences
- **Good:** the worker stays small, and the runner process can be retried or replaced on its own. A run's token is the job's whole authority.
- **Bad / trade-offs:** the socket is root on the Docker host, so a bug in the runner that lets the customer's code reach the Docker API would own that host. The job runs as a non-root user with the socket's group, all capabilities dropped and `no-new-privileges`. Runner hosts must carry nothing but runs. Firecracker microVMs (ADR-0005) remove this later.
- Nothing yet stops a job that hangs; its sandboxes expire by TTL and the reaper times the run out.

## Alternatives considered
- **The worker runs the pipeline in its own process:** simpler, but untrusted builds and the Docker API would sit next to Postgres credentials and the GitHub App key.
- **A VM per run now:** the strongest isolation, but much more work before the first cloud run. It is planned at scale (ADR-0005).
