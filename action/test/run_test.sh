#!/usr/bin/env bash
# run_test.sh — tests the Action's step, action/run.sh (checklist 6.2; run by
# `make test-action`, part of `make test`). Offline: it builds the CLI from
# runner/, serves a fake release from a file:// directory, and runs run.sh
# from copies of action/ pinned to good, tampered and missing checksums.
# CI's `action` job also runs the real action.yml (.github/workflows/ci.yml).
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
version=v9.9.9
failures=0

go -C runner build -o "$tmp/august" ./cmd/august

# The fake release: the local build under both architectures' names, so the
# test runs on either without knowing which one run.sh picks.
mkdir -p "$tmp/releases/$version"
for arch in amd64 arm64; do
  cp "$tmp/august" "$tmp/releases/$version/august_linux_$arch"
done
sums="$(cd "$tmp/releases/$version" && sha256sum august_linux_*)"
bad_sums="$(sed -E 's/^[0-9a-f]{64}/'"$(printf '0%.0s' {1..64})"'/' <<< "$sums")"

# action <name> <RUNNER_VERSION> <checksums.txt>: a copy of the Action that
# pins the given release.
action() {
  mkdir -p "$tmp/$1"
  cp action/action.yml action/run.sh "$tmp/$1/"
  printf '%s\n' "$2" > "$tmp/$1/RUNNER_VERSION"
  printf '%s\n' "$3" > "$tmp/$1/checksums.txt"
}
action good "$version" "$sums"
action tampered "$version" "$bad_sums"
action unpinned "$version" "# no checksums"
action missing v9.9.8 "$(sed 's/v9.9.9/v9.9.8/' <<< "$sums")"
action unreleased unreleased ""

# Repositories to test, in a workspace: the fixtures, valid and invalid.
mkdir -p "$tmp/ws"
cp -r action/test/fixtures/. "$tmp/ws/"

# A stand-in CLI that shows what run.sh passes on: arguments and environment.
cat > "$tmp/fake-august" <<'EOF'
#!/usr/bin/env bash
echo "args=$* token=${AUGUST_TOKEN:-none} api=${AUGUST_API_URL:-none} llm=${AUGUST_LLM_API_KEY:-none}${AUGUST_LLM_PROVIDER:+ via=$AUGUST_LLM_PROVIDER/${AUGUST_LLM_MODEL:-}} inputs=${INPUT_TOKEN:-}${INPUT_LLM_API_KEY:-}${INPUT_API_URL:-}"
exit "${FAKE_EXIT:-0}"
EOF
chmod +x "$tmp/fake-august"

# check <name> <action> <code> <want in output> [VAR=value ...]: run the
# Action's step in the workspace with the given inputs; it must exit with
# code, write it as the exit-code output, and print want.
check() {
  local name="$1" act="$2" want_code="$3" want="$4" code=0 out
  shift 4
  rm -f "$tmp/output"
  out="$(cd "$tmp/ws" && env RUNNER_OS=Linux RUNNER_TEMP="$tmp" GITHUB_OUTPUT="$tmp/output" \
    AUGUST_RELEASE_URL="file://$tmp/releases" INPUT_COMMAND=validate "$@" \
    "$tmp/$act/run.sh" 2>&1)" || code=$?
  local problems=()
  [[ "$code" == "$want_code" ]] || problems+=("exit code $code, want $want_code")
  grep -qx "exit-code=$want_code" "$tmp/output" 2> /dev/null || problems+=("no output exit-code=$want_code")
  [[ "$out" == *"$want"* ]] || problems+=("output lacks '$want'")
  if ((${#problems[@]})); then
    printf 'FAIL %s: %s\n%s\n\n' "$name" "${problems[*]}" "$out"
    failures=$((failures + 1))
  else
    echo "ok   $name"
  fi
  last="$out"
}

check "valid config passes" good 0 "matches the pinned checksum" INPUT_WORKING_DIRECTORY=valid
check "invalid config is annotated" good 1 "::error file=invalid/august.yml,line=4" INPUT_WORKING_DIRECTORY=invalid
check "tampered binary is refused" tampered 3 "does not match the checksum pinned" INPUT_WORKING_DIRECTORY=valid
[[ "$last" != *"is valid"* ]] || { echo "FAIL tampered binary was run"; failures=$((failures + 1)); }
check "no pinned checksum" unpinned 3 "pins no checksum for august_linux_"
check "release not found" missing 3 "could not download"
check "unreleased needs cli-path" unreleased 2 "set the input cli-path"
check "unreleased with cli-path" unreleased 0 "using the CLI at" INPUT_CLI_PATH="$tmp/august" INPUT_WORKING_DIRECTORY=valid
check "cli-path must exist" unreleased 2 "not an executable file" INPUT_CLI_PATH="$tmp/nothing"
check "unknown command" good 2 "must be run or validate" INPUT_COMMAND=deploy
check "Linux only" good 2 "needs a Linux runner" RUNNER_OS=macOS
check "inputs are escaped" good 2 "not 'x%0A::warning::y'" INPUT_COMMAND=$'x\n::warning::y'
check "CLI exit code is kept" unreleased 3 "args=validate" INPUT_CLI_PATH="$tmp/fake-august" FAKE_EXIT=3
check "run flags" unreleased 0 "args=run -dir app -annotate github -config ci/a.yml -out rep token=none api=none llm=none" \
  INPUT_CLI_PATH="$tmp/fake-august" INPUT_COMMAND=run INPUT_WORKING_DIRECTORY=app INPUT_CONFIG=ci/a.yml INPUT_REPORT_DIR=rep
check "secrets are masked" unreleased 0 "::add-mask::llm%25key" \
  INPUT_CLI_PATH="$tmp/fake-august" INPUT_TOKEN=$'tok-1\ntok-2' INPUT_LLM_API_KEY='llm%key' INPUT_API_URL=https://api.test
for line in "::add-mask::tok-1" "::add-mask::tok-2" "token=tok-1"$'\n'"tok-2 api=https://api.test llm=llm%key inputs="; do
  [[ "$last" == *"$line"* ]] || { echo "FAIL secrets: output lacks '$line'"; failures=$((failures + 1)); }
done
check "model provider" unreleased 0 "llm=k via=deepseek/m" \
  INPUT_CLI_PATH="$tmp/fake-august" INPUT_LLM_API_KEY=k INPUT_LLM_PROVIDER=deepseek INPUT_LLM_MODEL=m
check "the CLI checks the token" good 2 "AUGUST_TOKEN" \
  INPUT_COMMAND=run INPUT_WORKING_DIRECTORY=valid INPUT_TOKEN=not-a-token INPUT_API_URL=https://api.test
[[ "$(grep -v '^::add-mask::' <<< "$last")" != *not-a-token* ]] || { echo "FAIL the token was printed"; failures=$((failures + 1)); }

if ((failures)); then
  echo "run_test: $failures failure(s)" >&2
  exit 1
fi
echo "run_test: ok"
