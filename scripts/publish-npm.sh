#!/usr/bin/env bash
# Publish platform packages first, then the unscoped dryprobe wrapper.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DIST="${DIST:-$ROOT/dist}"
OUT="${NPM_OUT:-$ROOT/npm/packages}"

if [[ -z "${NPM_TOKEN:-}" && -z "${NODE_AUTH_TOKEN:-}" ]]; then
  echo "NPM_TOKEN is required to publish" >&2
  exit 1
fi

TOKEN="${NPM_TOKEN:-$NODE_AUTH_TOKEN}"
export NPM_TOKEN="$TOKEN"
export NODE_AUTH_TOKEN="$TOKEN"

bash "$ROOT/scripts/pack-npm.sh"

npmrc="$(mktemp)"
trap 'rm -f "$npmrc"' EXIT
cat > "$npmrc" <<EOF
//registry.npmjs.org/:_authToken=${TOKEN}
access=public
EOF

publish_dir() {
  local dir="$1"
  echo "publishing $(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["name"]+"@"+json.load(open(sys.argv[1]))["version"])' "$dir/package.json")"
  (cd "$dir" && npm publish --userconfig "$npmrc" --access public)
}

publish_dir "$OUT/cli-linux-amd64"
publish_dir "$OUT/cli-linux-arm64"
publish_dir "$OUT/cli-darwin-amd64"
publish_dir "$OUT/cli-darwin-arm64"
publish_dir "$OUT/cli-windows-amd64"
publish_dir "$OUT/cli-windows-arm64"
publish_dir "$OUT/dryprobe"
