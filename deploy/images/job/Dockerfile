# The August job image: the `august` binary plus git, for `august job`, which
# runs one cloud run (.docs/03-architecture/sandbox.md#cloud-runs). The
# control plane's worker starts it with the Docker socket, the run's ID and
# token, and the API's URL, nothing else. Build the binary first, as for the
# runner image (scripts/release.sh images), with that directory as the
# context.
FROM alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
RUN apk add --no-cache git ca-certificates
COPY august /august
USER 65532:65532
ENTRYPOINT ["/august"]
