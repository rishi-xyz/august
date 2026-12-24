#!/usr/bin/env bash
# run.sh — the August GitHub Action's only step (checklist 6.2; design in
# .docs/decisions/0010-self-hosted-cli-and-action.md). It downloads the
# `august` CLI release pinned in RUNNER_VERSION, checks it against the
# checksums pinned in checksums.txt next to this script (never against a file
# fetched from the same place as the binary), and runs it on this runner with
# -annotate github.
#
# Inputs arrive as INPUT_* environment variables set by action.yml; secrets
# never travel on a command line. The step's exit code is the CLI's (0 passed,
# 1 the repository must fix something, 2 usage, 3 the runner failed) and
# is also written to the step output `exit-code`. The
# script's own failures use the same codes: 2 for a wrong input or runner
# platform, 3 when the download or its verification fails.
#
# AUGUST_RELEASE_URL overrides where releases are downloaded from (a mirror,
# or a file:// directory in action/test); the pinned checksum still applies.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
release_url="${AUGUST_RELEASE_URL:-https://github.com/august-dev/august/releases/download}"

# finish <code>: record the exit code as the step output, then exit with it.
finish() {
  if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
    echo "exit-code=$1" >> "$GITHUB_OUTPUT"
  fi
  exit "$1"
}

# escape <text>: a workflow command's data, as one line that can never start
# a command of its own (the same escaping as runner/cmd/august/github.go).
escape() {
  local s="$1"
  s="${s//'%'/%25}"
  s="${s//$'\r'/%0D}"
  s="${s//$'\n'/%0A}"
  printf '%s' "$s"
}

# fail <code> <message>: report an error annotation and finish.
fail() {
  echo "::error title=August::$(escape "$2")"
  finish "$1"
}

# mask <value>: hide a secret in this job's log, line by line (a mask is one
# line). GitHub masks repository secrets already; a value built in the
# workflow from other sources is not.
mask() {
  local line
  while IFS= read -r line; do
    if [[ -n "$line" ]]; then
      echo "::add-mask::$(escape "$line")"
    fi
  done <<< "$1"
}

# SECURITY: mask the secrets before anything else can print them, then keep
# them in the environment of the CLI only under the names it reads.
token="${INPUT_TOKEN:-}"
llm_key="${INPUT_LLM_API_KEY:-}"
unset INPUT_TOKEN INPUT_LLM_API_KEY
mask "$token"
mask "$llm_key"
# The CLI reads the org API token and the API's origin from AUGUST_TOKEN and
# AUGUST_API_URL (results upload) and refuses a malformed pair; the model
# key from AUGUST_LLM_API_KEY, which only its LLM gateway container gets.
if [[ -n "$token" ]]; then
  export AUGUST_TOKEN="$token"
fi
if [[ -n "$llm_key" ]]; then
  export AUGUST_LLM_API_KEY="$llm_key"
fi
if [[ -n "${INPUT_LLM_PROVIDER:-}" ]]; then
  export AUGUST_LLM_PROVIDER="$INPUT_LLM_PROVIDER"
fi
if [[ -n "${INPUT_LLM_MODEL:-}" ]]; then
  export AUGUST_LLM_MODEL="$INPUT_LLM_MODEL"
fi
if [[ -n "${INPUT_API_URL:-}" ]]; then
  export AUGUST_API_URL="$INPUT_API_URL"
fi
unset token llm_key INPUT_API_URL INPUT_LLM_PROVIDER INPUT_LLM_MODEL

cmd="${INPUT_COMMAND:-run}"
dir="${INPUT_WORKING_DIRECTORY:-.}"
config="${INPUT_CONFIG:-}"
out="${INPUT_REPORT_DIR:-august-report}"
cli="${INPUT_CLI_PATH:-}"

[[ "$cmd" == run || "$cmd" == validate ]] ||
  fail 2 "input command must be run or validate, not '$cmd'"

os="${RUNNER_OS:-$(uname -s)}"
[[ "$os" == Linux ]] ||
  fail 2 "the August Action needs a Linux runner (it starts the sandbox with the runner's Docker), not $os"

case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) fail 2 "no August release for the CPU architecture $(uname -m); use an amd64 or arm64 runner" ;;
esac

# download_cli: fetch the pinned release into $RUNNER_TEMP, verify it against
# the pinned checksum and set cli to its path. It runs in this shell, not a
# subshell, so fail ends the script.
download_cli() {
  local version file want got dest
  version="$(< "$here/RUNNER_VERSION")"
  if [[ "$version" == unreleased ]]; then
    fail 2 "this version of the August Action has no CLI release pinned yet; set the input cli-path to an august binary"
  fi
  [[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] ||
    fail 3 "the Action's RUNNER_VERSION is malformed: '$version'"
  file="august_linux_$arch"
  want="$(awk -v f="$file" '$2 == f { print $1 }' "$here/checksums.txt")"
  [[ "$want" =~ ^[0-9a-f]{64}$ ]] ||
    fail 3 "the Action pins no checksum for $file of $version"
  dest="$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/august.XXXXXX")/august"
  curl -fsSL --retry 3 --proto '=https,file' --proto-redir '=https' \
    -o "$dest" "$release_url/$version/$file" ||
    fail 3 "could not download $file of $version from $release_url"
  got="$(sha256sum "$dest" | cut -d' ' -f1)"
  if [[ "$got" != "$want" ]]; then
    rm -f "$dest"
    fail 3 "$file of $version does not match the checksum pinned in the Action (got $got, want $want); not running it"
  fi
  chmod 0755 "$dest"
  cli="$dest"
  echo "August: $file of $version matches the pinned checksum"
}

if [[ -n "$cli" ]]; then
  [[ -f "$cli" && -x "$cli" ]] || fail 2 "input cli-path is not an executable file: '$cli'"
  echo "August: using the CLI at $(escape "$cli") (input cli-path; not checked against a pinned checksum)"
else
  download_cli
fi

args=("$cmd" -dir "$dir" -annotate github)
if [[ -n "$config" ]]; then
  args+=(-config "$config")
fi
if [[ "$cmd" == run ]]; then
  args+=(-out "$out")
fi

code=0
"$cli" "${args[@]}" || code=$?
finish "$code"
