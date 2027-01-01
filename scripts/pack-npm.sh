#!/usr/bin/env bash
# Assemble the npm packages from a GoReleaser dist/ tree.
# Does not publish. Used by CI snapshot builds and by publish-npm.sh.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DIST="${DIST:-$ROOT/dist}"
OUT="${NPM_OUT:-$ROOT/npm/packages}"
VERSION="${VERSION:-}"

# Use the git tag only when the workflow is actually releasing a v* tag.
# On pull requests GITHUB_REF_NAME is the branch or merge ref, not a version.
if [[ -z "$VERSION" && "${GITHUB_REF_NAME:-}" == v[0-9]* ]]; then
  VERSION="$GITHUB_REF_NAME"
fi
if [[ -z "$VERSION" && -f "$DIST/metadata.json" ]]; then
  VERSION="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["version"])' "$DIST/metadata.json")"
fi
if [[ -z "$VERSION" ]]; then
  echo "VERSION is required (or a v* GITHUB_REF_NAME / dist/metadata.json)" >&2
  exit 1
fi

# npm versions cannot include a leading v
VERSION="${VERSION#v}"

if [[ "$VERSION" == "0.0.0-stage" || "$VERSION" == *stage* ]]; then
  echo "refusing to pack npm version ${VERSION}" >&2
  exit 1
fi
if [[ "${GITHUB_REF_NAME:-}" == v[0-9]* ]]; then
  tag_version="${GITHUB_REF_NAME#v}"
  if [[ "$VERSION" != "$tag_version" ]]; then
    echo "packed version ${VERSION} does not match tag ${GITHUB_REF_NAME}" >&2
    exit 1
  fi
fi

find_bin() {
  local goos="$1" goarch="$2" name="$3"
  local match
  match="$(find "$DIST" -type f -path "*/dryprobe_${goos}_${goarch}*/${name}" | head -n 1)"
  if [[ -n "$match" && -f "$match" ]]; then
    printf '%s\n' "$match"
    return 0
  fi
  echo "missing binary for ${goos}/${goarch}" >&2
  find "$DIST" -maxdepth 2 -type f -name "$name" >&2 || true
  return 1
}

rm -rf "$OUT"
mkdir -p "$OUT"

pack_platform() {
  local goos="$1" goarch="$2" npm_os="$3" npm_cpu="$4" binname="$5"
  local pkg="@dryprobe/cli-${goos}-${goarch}"
  local dir="$OUT/cli-${goos}-${goarch}"
  local src
  src="$(find_bin "$goos" "$goarch" "$binname")"
  mkdir -p "$dir"
  cp "$src" "$dir/$binname"
  chmod 755 "$dir/$binname"
  cat > "$dir/package.json" <<EOF
{
  "name": "${pkg}",
  "version": "${VERSION}",
  "description": "DryProbe CLI binary for ${goos} ${goarch}",
  "license": "MIT",
  "homepage": "https://dryprobe.com",
  "repository": {
    "type": "git",
    "url": "git+https://github.com/DryProbe/cli.git"
  },
  "os": ["${npm_os}"],
  "cpu": ["${npm_cpu}"],
  "files": ["${binname}"]
}
EOF
}

pack_platform linux amd64 linux x64 dryprobe
pack_platform linux arm64 linux arm64 dryprobe
pack_platform darwin amd64 darwin x64 dryprobe
pack_platform darwin arm64 darwin arm64 dryprobe
pack_platform windows amd64 win32 x64 dryprobe.exe
pack_platform windows arm64 win32 arm64 dryprobe.exe

MAIN="$OUT/dryprobe"
mkdir -p "$MAIN/bin"
cp "$ROOT/npm/dryprobe/bin/dryprobe.js" "$MAIN/bin/dryprobe.js"
chmod 755 "$MAIN/bin/dryprobe.js"
cp "$ROOT/README.md" "$MAIN/README.md"
cp "$ROOT/LICENSE" "$MAIN/LICENSE"
cat > "$MAIN/package.json" <<EOF
{
  "name": "dryprobe",
  "version": "${VERSION}",
  "description": "Verify email addresses without sending mail. Detects disposable and catch-all addresses, prints JSON for scripts and AI agents, checks batch CSV files, and never charges for unknown results.",
  "license": "MIT",
  "homepage": "https://dryprobe.com",
  "repository": {
    "type": "git",
    "url": "git+https://github.com/DryProbe/cli.git"
  },
  "bin": {
    "dryprobe": "bin/dryprobe.js"
  },
  "files": [
    "bin/dryprobe.js",
    "README.md",
    "LICENSE"
  ],
  "engines": {
    "node": ">=16"
  },
  "optionalDependencies": {
    "@dryprobe/cli-darwin-amd64": "${VERSION}",
    "@dryprobe/cli-darwin-arm64": "${VERSION}",
    "@dryprobe/cli-linux-amd64": "${VERSION}",
    "@dryprobe/cli-linux-arm64": "${VERSION}",
    "@dryprobe/cli-windows-amd64": "${VERSION}",
    "@dryprobe/cli-windows-arm64": "${VERSION}"
  }
}
EOF

echo "packed npm packages for ${VERSION} in ${OUT}"
