#!/bin/sh
# Install the DryProbe CLI from GitHub Releases.
# Usage: curl -fsSL https://github.com/DryProbe/cli/releases/latest/download/install.sh | sh
set -eu

REPO="DryProbe/cli"
BIN="dryprobe"

need() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "dryprobe install: missing required command: $1" >&2
    exit 1
  fi
}

need curl
need tar
need uname
need mktemp

os=$(uname -s | tr '[:upper:]' '[:lower:]')
arch=$(uname -m)

case "$os" in
  linux) os="linux" ;;
  darwin) os="darwin" ;;
  *)
    echo "dryprobe install: unsupported OS: $os" >&2
    exit 1
    ;;
esac

case "$arch" in
  x86_64 | amd64) arch="amd64" ;;
  aarch64 | arm64) arch="arm64" ;;
  *)
    echo "dryprobe install: unsupported architecture: $arch" >&2
    exit 1
    ;;
esac

if [ -n "${DRYPROBE_VERSION:-}" ]; then
  tag="$DRYPROBE_VERSION"
  case "$tag" in
    v*) ;;
    *) tag="v$tag" ;;
  esac
else
  tag=$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" | sed -n 's/.*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)
  if [ -z "$tag" ]; then
    echo "dryprobe install: could not resolve the latest release" >&2
    exit 1
  fi
fi

version=${tag#v}
archive="${BIN}_${version}_${os}_${arch}.tar.gz"
base="https://github.com/${REPO}/releases/download/${tag}"

tmpdir=$(mktemp -d)
trap 'rm -rf "$tmpdir"' EXIT

echo "Downloading ${archive} (${tag})"
curl -fsSL "${base}/${archive}" -o "${tmpdir}/${archive}"
curl -fsSL "${base}/checksums.txt" -o "${tmpdir}/checksums.txt"

expected=$(awk -v name="$archive" '$2 == name { print $1; exit }' "${tmpdir}/checksums.txt")
if [ -z "$expected" ]; then
  echo "dryprobe install: checksums.txt has no entry for ${archive}" >&2
  exit 1
fi

if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "${tmpdir}/${archive}" | awk '{ print $1 }')
elif command -v shasum >/dev/null 2>&1; then
  actual=$(shasum -a 256 "${tmpdir}/${archive}" | awk '{ print $1 }')
else
  echo "dryprobe install: need sha256sum or shasum to verify the download" >&2
  exit 1
fi

if [ "$actual" != "$expected" ]; then
  echo "dryprobe install: checksum mismatch for ${archive}" >&2
  exit 1
fi

tar -xzf "${tmpdir}/${archive}" -C "$tmpdir"
if [ ! -f "${tmpdir}/${BIN}" ]; then
  echo "dryprobe install: archive did not contain ${BIN}" >&2
  exit 1
fi
chmod 755 "${tmpdir}/${BIN}"

install_dir=""
if [ -d /usr/local/bin ] && [ -w /usr/local/bin ]; then
  install_dir="/usr/local/bin"
elif [ "$(id -u)" -eq 0 ]; then
  mkdir -p /usr/local/bin
  install_dir="/usr/local/bin"
else
  install_dir="${HOME}/.local/bin"
  mkdir -p "$install_dir"
fi

mv "${tmpdir}/${BIN}" "${install_dir}/${BIN}"
echo "Installed ${BIN} ${version} to ${install_dir}/${BIN}"

case ":$PATH:" in
  *":${install_dir}:"*) ;;
  *)
    echo "Add ${install_dir} to PATH to run ${BIN}."
    ;;
esac
