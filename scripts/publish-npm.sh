#!/usr/bin/env bash
# Publish platform packages first, then the unscoped dryprobe wrapper.
# Every npm registry call is bounded. A hung publish or view must fail the
# release instead of blocking apt/rpm and winget.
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
export CI=true
export NPM_CONFIG_YES=true
export NPM_CONFIG_UPDATE_NOTIFIER=false
export NPM_CONFIG_FUND=false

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

# timeout exits 124 when the command is still running.
npm_timed() {
  local seconds="$1"
  shift
  timeout --signal=TERM --kill-after=10s "$seconds" npm "$@"
}

registry_version() {
  local name="$1"
  local version="$2"
  local got=""
  got="$(npm_timed 30 view "${name}@${version}" version 2>/dev/null || true)"
  printf '%s' "$got"
}

wait_for_version() {
  local name="$1"
  local version="$2"
  local i got
  for i in $(seq 1 24); do
    got="$(registry_version "$name" "$version")"
    if [[ "$got" == "$version" ]]; then
      echo "registry has ${name}@${version}"
      return 0
    fi
    echo "waiting for ${name}@${version} (${i}/24); registry returned '${got:-<none>}'"
    sleep 5
  done
  echo "timed out after 24 checks waiting for ${name}@${version}" >&2
  npm_timed 30 view "$name" versions dist-tags --json >&2 || true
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

  if [[ "$(registry_version "$name" "$version")" == "$version" ]]; then
    echo "${name}@${version} is already on the registry; skipping publish"
  else
    echo "publishing ${name}@${version}"
    set +e
    (cd "$dir" && npm_timed 120 publish --userconfig "$npmrc" --access public --tag latest)
    local status=$?
    set -e
    if [[ "$status" -eq 124 || "$status" -eq 137 ]]; then
      echo "npm publish ${name}@${version} timed out after 120s" >&2
      if [[ "$(registry_version "$name" "$version")" != "$version" ]]; then
        exit 1
      fi
      echo "npm publish timed out, but ${name}@${version} is now visible"
    elif [[ "$status" -ne 0 ]]; then
      if [[ "$(registry_version "$name" "$version")" == "$version" ]]; then
        echo "npm publish ${name}@${version} exited ${status}, but the version is already visible"
      else
        echo "npm publish ${name}@${version} failed with exit ${status}" >&2
        exit "$status"
      fi
    fi
  fi

  wait_for_version "$name" "$version"

  set +e
  npm_timed 60 dist-tag add "${name}@${version}" latest --userconfig "$npmrc"
  local tag_status=$?
  set -e
  if [[ "$tag_status" -eq 124 || "$tag_status" -eq 137 ]]; then
    echo "npm dist-tag add ${name}@${version} latest timed out" >&2
    exit 1
  elif [[ "$tag_status" -ne 0 ]]; then
    echo "npm dist-tag add ${name}@${version} latest failed with exit ${tag_status}" >&2
    exit "$tag_status"
  fi

  local latest
  latest="$(npm_timed 30 view "$name" dist-tags.latest)"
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

bin="$(npm_timed 30 view "dryprobe@${VERSION}" bin.dryprobe)"
if [[ "$bin" != "bin/dryprobe.js" ]]; then
  echo "dryprobe@${VERSION} bin is ${bin:-<missing>}, want bin/dryprobe.js" >&2
  exit 1
fi

echo "published dryprobe@${VERSION} and platform packages"
