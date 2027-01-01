#!/usr/bin/env bash
# Publish a Homebrew formula (not a cask) so
# `brew install dryprobe/tap/dryprobe` works on macOS and Linux.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DIST="${DIST:-$ROOT/dist}"
TAG="${GITHUB_REF_NAME:-}"
TOKEN="${HOMEBREW_TAP_GITHUB_TOKEN:-}"

if [[ -z "$TAG" ]]; then
  echo "GITHUB_REF_NAME is required" >&2
  exit 1
fi
if [[ -z "$TOKEN" ]]; then
  echo "HOMEBREW_TAP_GITHUB_TOKEN is required" >&2
  exit 1
fi

VERSION="${TAG#v}"
CHECKSUMS="$DIST/checksums.txt"
if [[ ! -f "$CHECKSUMS" ]]; then
  echo "missing $CHECKSUMS" >&2
  exit 1
fi

sha_for() {
  local name="$1"
  local sum
  sum="$(awk -v name="$name" '$2 == name { print $1; exit }' "$CHECKSUMS")"
  if [[ -z "$sum" ]]; then
    echo "no checksum for $name" >&2
    exit 1
  fi
  printf '%s\n' "$sum"
}

DARWIN_AMD64="dryprobe_${VERSION}_darwin_amd64.tar.gz"
DARWIN_ARM64="dryprobe_${VERSION}_darwin_arm64.tar.gz"
LINUX_AMD64="dryprobe_${VERSION}_linux_amd64.tar.gz"
LINUX_ARM64="dryprobe_${VERSION}_linux_arm64.tar.gz"

WORKDIR="$(mktemp -d)"
trap 'rm -rf "$WORKDIR"' EXIT

git clone --depth 1 "https://x-access-token:${TOKEN}@github.com/DryProbe/homebrew-tap.git" "$WORKDIR/tap"
mkdir -p "$WORKDIR/tap/Formula"

cat > "$WORKDIR/tap/Formula/dryprobe.rb" <<EOF
class Dryprobe < Formula
  desc "Verify email addresses without sending mail"
  homepage "https://dryprobe.com"
  version "${VERSION}"
  license "MIT"

  on_macos do
    on_intel do
      url "https://github.com/DryProbe/cli/releases/download/${TAG}/${DARWIN_AMD64}"
      sha256 "$(sha_for "$DARWIN_AMD64")"
    end
    on_arm do
      url "https://github.com/DryProbe/cli/releases/download/${TAG}/${DARWIN_ARM64}"
      sha256 "$(sha_for "$DARWIN_ARM64")"
    end
  end

  on_linux do
    on_intel do
      url "https://github.com/DryProbe/cli/releases/download/${TAG}/${LINUX_AMD64}"
      sha256 "$(sha_for "$LINUX_AMD64")"
    end
    on_arm do
      url "https://github.com/DryProbe/cli/releases/download/${TAG}/${LINUX_ARM64}"
      sha256 "$(sha_for "$LINUX_ARM64")"
    end
  end

  def install
    bin.install "dryprobe"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/dryprobe version")
  end
end
EOF

git -C "$WORKDIR/tap" config user.name "DryProbe"
git -C "$WORKDIR/tap" config user.email "support@dryprobe.com"
git -C "$WORKDIR/tap" add Formula/dryprobe.rb
if git -C "$WORKDIR/tap" diff --cached --quiet; then
  echo "homebrew formula already up to date"
  exit 0
fi
git -C "$WORKDIR/tap" commit -m "dryprobe ${TAG}"
git -C "$WORKDIR/tap" push origin HEAD
echo "published Formula/dryprobe.rb for ${TAG}"
