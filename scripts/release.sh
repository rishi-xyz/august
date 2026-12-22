#!/usr/bin/env bash
# release.sh — build and pin releases of the open-source `august` runner CLI
# (checklist 6.1; how-to in runner/README.md#releasing). Publishing happens
# only in .github/workflows/release.yml, on a version tag.
#
# Usage:
#   scripts/release.sh build <version>   static linux binaries + checksums.txt in $DIST
#   scripts/release.sh repro <version>   build twice in different paths; fail if any byte differs
#   scripts/release.sh images <version>  build the runner, job and agent images from $DIST (local, no push)
#   scripts/release.sh pin <version>     pin a published release's checksums into action/
#
# Builds are reproducible: -trimpath, no VCS stamp, an empty build ID and
# CGO off, so the same source and Go toolchain give the same bytes.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

DIST="${DIST:-dist}"
TARGETS="${TARGETS:-linux/amd64 linux/arm64}"
# Where releases and images are published. The names are placeholders until
# the product is named (.docs/02-product/prd-mvp.md, open questions).
# AUGUST_RELEASE_URL is the same override action/run.sh reads (a mirror, or
# a file:// directory in action/test).
RELEASE_URL="${AUGUST_RELEASE_URL:-https://github.com/august-dev/august/releases/download}"
IMAGE_PREFIX="${AUGUST_IMAGE_PREFIX:-ghcr.io/august-dev}"

die() { echo "release.sh: $*" >&2; exit 1; }

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

check_version() {
  [[ "${1:-}" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || die "version must look like v1.2.3 or v1.2.3-rc.1, not '${1:-}'"
}

# build <version> <dir>: one static binary per target, then checksums.txt.
build() {
  local version="$1" dir="$2" target os arch
  rm -rf "$dir"
  mkdir -p "$dir"
  dir="$(cd "$dir" && pwd)"
  for target in $TARGETS; do
    os="${target%/*}"
    arch="${target#*/}"
    GOWORK=off CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" GOFLAGS=-mod=readonly \
      go -C runner build -trimpath -buildvcs=false \
      -ldflags "-s -w -buildid= -X main.version=$version" \
      -o "$dir/august_${os}_${arch}" ./cmd/august
  done
  (cd "$dir" && sha256sum august_* > checksums.txt)
  cp runner/LICENSE "$dir/LICENSE"
  cp runner/NOTICE "$dir/NOTICE"
  echo "built $version with $(go version | cut -d' ' -f3) into $dir:"
  cat "$dir/checksums.txt"
}

# repro <version>: two builds from different directories must match.
repro() {
  build "$1" "$DIST"
  build "$1" "$tmp/elsewhere" > /dev/null
  diff "$DIST/checksums.txt" "$tmp/elsewhere/checksums.txt" || die "builds differ: not reproducible"
  echo "reproducible: two builds match"
}

# images <version>: the runner and job images (deploy/images/runner and
# deploy/images/job, from the built binary) and the agent image
# (deploy/images/agent), all for $ARCH (default:
# this machine's), tagged <name>:<version>-<arch>. The agent image runs
# install steps, so build each arch on a machine of that arch; the release
# workflow joins the two into one multi-arch tag.
images() {
  local version="$1" arch="${ARCH:-$(go env GOARCH)}" ctx="$tmp/images"
  [[ -f "$DIST/august_linux_$arch" ]] || die "no $DIST/august_linux_$arch; run 'scripts/release.sh build $version' first"
  mkdir -p "$ctx/runner" "$ctx/job" "$ctx/agent"
  cp deploy/images/runner/Dockerfile "$ctx/runner/"
  cp "$DIST/august_linux_$arch" "$ctx/runner/august"
  docker build --platform "linux/$arch" -t "$IMAGE_PREFIX/august-runner:$version-$arch" "$ctx/runner"
  cp deploy/images/job/Dockerfile "$ctx/job/"
  cp "$DIST/august_linux_$arch" "$ctx/job/august"
  docker build --platform "linux/$arch" -t "$IMAGE_PREFIX/august-job:$version-$arch" "$ctx/job"
  pnpm --filter @august/agent deploy --prod "$ctx/agent/app" > /dev/null
  cp deploy/images/agent/Dockerfile "$ctx/agent/"
  docker build --platform "linux/$arch" -t "$IMAGE_PREFIX/august-agent:$version-$arch" "$ctx/agent"
}

# pin <version>: record a published release's checksums in action/, so the
# Action verifies the binary it downloads against a value from this
# repository, not from the download's own origin. The published checksums
# must equal a local rebuild of the same version (builds are reproducible), so
# a tampered release can never be pinned. Run it on the release's tag.
pin() {
  local version="$1" sums
  sums="$(curl -fsSL "$RELEASE_URL/$version/checksums.txt")" || die "no published checksums for $version"
  build "$version" "$tmp/pin" > /dev/null
  diff <(printf '%s\n' "$sums") "$tmp/pin/checksums.txt" || die "the published checksums of $version differ from a local build; not pinning"
  printf '%s\n' "$version" > action/RUNNER_VERSION
  {
    echo "# sha256  file, of the release in RUNNER_VERSION. Written by scripts/release.sh pin."
    printf '%s\n' "$sums"
  } > action/checksums.txt
  echo "pinned $version in action/RUNNER_VERSION and action/checksums.txt; commit them"
}

cmd="${1:-}"
version="${2:-}"
case "$cmd" in
  build) check_version "$version"; build "$version" "$DIST" ;;
  repro) check_version "$version"; repro "$version" ;;
  images) check_version "$version"; images "$version" ;;
  pin) check_version "$version"; pin "$version" ;;
  *) die "usage: scripts/release.sh build|repro|images|pin <version>" ;;
esac
