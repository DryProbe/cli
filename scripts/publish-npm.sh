#!/usr/bin/env bash
# Publish platform packages first, then the unscoped dryprobe wrapper.
# Waits until each real version is visible on the registry. A first publish
# can create npm's 0.0.0-stage placeholder before the tagged version is live.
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

if [[ -z "${VERSION:-}" && -n "${GITHUB_REF_NAME:-}" ]]; then
  export VERSION="${GITHUB_REF_NAME#v}"
fi

bash "$ROOT/scripts/pack-npm.sh"

VERSION="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["version"])' "$OUT/dryprobe/package.json")"
if [[ "$VERSION" == "0.0.0-stage" || -z "$VERSION" ]]; then
  echo "refusing to publish version ${VERSION:-<empty>}" >&2
  exit 1
fi

npmrc="$(mktemp)"
trap 'rm -f "$npmrc"' EXIT
cat > "$npmrc" <<EOF
//registry.npmjs.org/:_authToken=${TOKEN}
access=public
EOF

wait_for_version() {
  local name="$1"
  local version="$2"
  local i got
  for i in $(seq 1 36); do
    got="$(npm view "${name}@${version}" version 2>/dev/null || true)"
    if [[ "$got" == "$version" ]]; then
      echo "registry has ${name}@${version}"
      return 0
    fi
    echo "waiting for ${name}@${version} (${i}/36)"
    sleep 5
  done
  echo "timed out waiting for ${name}@${version}" >&2
  npm view "$name" versions dist-tags --json >&2 || true
  return 1
}

publish_dir() {
  local dir="$1"
  local name version
  name="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["name"])' "$dir/package.json")"
  version="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["version"])' "$dir/package.json")"
  if [[ "$version" != "$VERSION" ]]; then
    echo "${name} version ${version} does not match ${VERSION}" >&2
    exit 1
  fi
  echo "publishing ${name}@${version}"
  (cd "$dir" && npm publish --userconfig "$npmrc" --access public --tag latest)
  wait_for_version "$name" "$version"
  npm dist-tag add "${name}@${version}" latest --userconfig "$npmrc"
  local latest
  latest="$(npm view "$name" dist-tags.latest)"
  if [[ "$latest" != "$version" ]]; then
    echo "${name} latest is ${latest}, want ${version}" >&2
    exit 1
  fi
}

publish_dir "$OUT/cli-linux-amd64"
publish_dir "$OUT/cli-linux-arm64"
publish_dir "$OUT/cli-darwin-amd64"
publish_dir "$OUT/cli-darwin-arm64"
publish_dir "$OUT/cli-windows-amd64"
publish_dir "$OUT/cli-windows-arm64"
publish_dir "$OUT/dryprobe"

bin="$(npm view "dryprobe@${VERSION}" bin.dryprobe)"
if [[ "$bin" != "bin/dryprobe.js" ]]; then
  echo "dryprobe@${VERSION} bin is ${bin:-<missing>}, want bin/dryprobe.js" >&2
  exit 1
fi

echo "published dryprobe@${VERSION} and platform packages"
