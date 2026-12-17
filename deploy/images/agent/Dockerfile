# The August agent image (Apache-2.0, agent/): Node, the agent with its
# production dependencies, and the Chromium headless shell that matches the
# agent's pinned Playwright. It runs as the `agent` container in a run's
# sandbox (.docs/03-architecture/sandbox.md).
#
# Context: a directory holding app/, made by
#   pnpm --filter @august/agent deploy --prod <context>/app
# (scripts/release.sh images does this). The dependencies are plain
# JavaScript, so one deploy serves every architecture.
#
# The base is pinned by digest (a multi-arch index); bump tag and digest
# together. Node's major version follows .node-version.
FROM node:24-bookworm-slim@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8

ENV NODE_ENV=production \
    PLAYWRIGHT_BROWSERS_PATH=/ms-playwright

COPY app /app
WORKDIR /app

# Installs the headless shell only (no full Chromium, no other browsers)
# plus the system libraries it needs, then drops the apt lists.
RUN node node_modules/playwright/cli.js install --with-deps --only-shell chromium \
    && rm -rf /var/lib/apt/lists/* /root/.cache /tmp/*

# The node image's unprivileged user.
USER 1000:1000
ENTRYPOINT ["node"]
