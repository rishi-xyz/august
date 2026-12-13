# The August runner image: the static `august` binary only. Build the binary
# first (CGO_ENABLED=0 go build -o <context>/august ./runner/cmd/august), then
# build this file with that directory as the context. Distroless "static"
# carries CA certificates and a nonroot user, and no shell.
FROM gcr.io/distroless/static-debian12:nonroot
COPY august /august
USER 65532:65532
ENTRYPOINT ["/august"]
