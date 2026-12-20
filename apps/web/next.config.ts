import type { NextConfig } from "next";

import { browserApiBase, serverApiUrl } from "./src/config/api";

const nextConfig: NextConfig = {
  cacheComponents: true,
  partialPrefetching: true,
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
  // The browser reaches the API same-origin, so the session cookie is first
  // party and the API's Origin check sees the dashboard (api.md#auth).
  rewrites: () =>
    Promise.resolve([
      { source: `${browserApiBase}/:path*`, destination: `${serverApiUrl()}/:path*` },
    ]),
};

export default nextConfig;
