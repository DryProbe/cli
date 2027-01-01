#!/usr/bin/env bash
# Pack the assembled npm packages, install them locally, and run the CLI.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="${NPM_OUT:-$ROOT/npm/packages}"

if [[ ! -f "$OUT/dryprobe/package.json" ]]; then
  echo "missing packed npm packages in $OUT" >&2
  exit 1
fi

VERSION="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["version"])' "$OUT/dryprobe/package.json")"
WORKDIR="$(mktemp -d)"
trap 'rm -rf "$WORKDIR"' EXIT

pack_one() {
  local dir="$1"
  (cd "$dir" && npm pack --pack-destination "$WORKDIR" >/dev/null)
}

pack_one "$OUT/cli-linux-amd64"
pack_one "$OUT/cli-linux-arm64"
pack_one "$OUT/cli-darwin-amd64"
pack_one "$OUT/cli-darwin-arm64"
pack_one "$OUT/cli-windows-amd64"
pack_one "$OUT/cli-windows-arm64"
pack_one "$OUT/dryprobe"

# Confirm the wrapper tarball contains the bin entry.
tar -tzf "$WORKDIR"/dryprobe-"$VERSION".tgz > "$WORKDIR/wrapper.list"
grep -q 'package/bin/dryprobe.js' "$WORKDIR/wrapper.list"

# Every platform tarball must contain its binary. npm refuses to install a
# package whose os/cpu does not match the current machine, so the run step
# installs only the wrapper and the native platform package.
for spec in \
  "cli-linux-amd64:dryprobe" \
  "cli-linux-arm64:dryprobe" \
  "cli-darwin-amd64:dryprobe" \
  "cli-darwin-arm64:dryprobe" \
  "cli-windows-amd64:dryprobe.exe" \
  "cli-windows-arm64:dryprobe.exe"
do
  pkg="${spec%%:*}"
  bin="${spec##*:}"
  tar -tzf "$WORKDIR"/dryprobe-"$pkg"-"$VERSION".tgz > "$WORKDIR/${pkg}.list"
  grep -q "package/${bin}" "$WORKDIR/${pkg}.list"
done

platform="linux"
arch="amd64"
case "$(uname -s)" in
  Darwin) platform="darwin" ;;
  Linux) platform="linux" ;;
  *)
    echo "smoke-npm: unsupported OS $(uname -s)" >&2
    exit 1
    ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch="amd64" ;;
  aarch64|arm64) arch="arm64" ;;
  *)
    echo "smoke-npm: unsupported architecture $(uname -m)" >&2
    exit 1
    ;;
esac

mkdir -p "$WORKDIR/app"
cd "$WORKDIR/app"
npm init -y >/dev/null
npm install \
  "$WORKDIR"/dryprobe-"$VERSION".tgz \
  "$WORKDIR"/dryprobe-"cli-${platform}-${arch}-${VERSION}".tgz \
  >/dev/null

out="$(./node_modules/.bin/dryprobe version)"
echo "$out"
if [[ "$out" != "dryprobe ${VERSION}" ]]; then
  echo "unexpected version output: $out (want dryprobe ${VERSION})" >&2
  exit 1
fi

help_out="$(./node_modules/.bin/dryprobe help)"
printf '%s\n' "$help_out" > "$WORKDIR/help.txt"
grep -q 'dryprobe check' "$WORKDIR/help.txt"
echo "npm smoke ok for dryprobe@${VERSION}"
