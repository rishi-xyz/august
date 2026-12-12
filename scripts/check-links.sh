#!/usr/bin/env bash
# check-links.sh — fail if any relative Markdown link in the repo points to a missing file.
# Usage: scripts/check-links.sh [path ...]   (default: .docs CLAUDE.md README.md LICENSE.md)
# External links (http/https/mailto) and pure #anchors are skipped.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

targets=("$@")
((${#targets[@]})) || targets=(.docs CLAUDE.md README.md LICENSE.md)

broken=0
while IFS= read -r file; do
  dir="$(dirname "$file")"
  while IFS= read -r link; do
    path="${link%%#*}"
    [[ -z "$path" || "$path" =~ ^[a-z]+: ]] && continue
    if [[ ! -e "$dir/$path" ]]; then
      echo "BROKEN: $file -> $link"
      broken=$((broken + 1))
    fi
  done < <(grep -oE '\]\([^) ]+\)' "$file" | sed -E 's/^\]\((.*)\)$/\1/')
done < <(find "${targets[@]}" -name '*.md' -not -type l)

if ((broken)); then
  echo "check-links: $broken broken link(s)" >&2
  exit 1
fi
echo "check-links: ok"
