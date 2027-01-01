#!/usr/bin/env bash
# Build signed apt and yum/dnf repositories from the current GitHub Release
# and publish them to the gh-pages branch. Paths are relative to the site
# root so the same layout can later be served from a custom domain.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DIST="${DIST:-$ROOT/dist}"
TAG="${GITHUB_REF_NAME:-}"
PAGES_DIR="${PAGES_DIR:-}"

if [[ -z "${GPG_PRIVATE_KEY:-}" ]]; then
  echo "GPG_PRIVATE_KEY is required" >&2
  exit 1
fi

if [[ -z "$TAG" ]]; then
  echo "GITHUB_REF_NAME is required" >&2
  exit 1
fi

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "missing command: $1" >&2
    exit 1
  }
}

need_cmd gpg
need_cmd git
need_cmd apt-ftparchive
need_cmd createrepo_c

GNUPGHOME="$(mktemp -d)"
export GNUPGHOME
chmod 700 "$GNUPGHOME"
trap 'rm -rf "$GNUPGHOME" "$WORKDIR"' EXIT

WORKDIR="$(mktemp -d)"

printf '%s\n' "$GPG_PRIVATE_KEY" | gpg --batch --import

KEYID="$(gpg --batch --list-secret-keys --with-colons | awk -F: '/^fpr:/ { print $10; exit }')"
if [[ -z "$KEYID" ]]; then
  echo "failed to import GPG private key" >&2
  exit 1
fi

# Empty GPG_PASSPHRASE is valid for an unprotected key. Always use loopback
# so gpg never tries to open a pinentry prompt in CI.
gpg_sign() {
  gpg --batch --yes --pinentry-mode loopback \
    --passphrase "${GPG_PASSPHRASE:-}" \
    --local-user "$KEYID" \
    "$@"
}

if [[ -z "$PAGES_DIR" ]]; then
  PAGES_DIR="$WORKDIR/gh-pages"
  if git -C "$ROOT" ls-remote --exit-code --heads origin gh-pages >/dev/null 2>&1; then
    git -C "$ROOT" fetch origin gh-pages
    git -C "$ROOT" worktree add "$PAGES_DIR" gh-pages
  else
    git -C "$ROOT" worktree add --detach "$PAGES_DIR"
    git -C "$PAGES_DIR" checkout --orphan gh-pages
    git -C "$PAGES_DIR" rm -rf . >/dev/null 2>&1 || true
    find "$PAGES_DIR" -mindepth 1 -maxdepth 1 ! -name .git -exec rm -rf {} +
  fi
fi

mkdir -p \
  "$PAGES_DIR/apt/pool/main/d/dryprobe" \
  "$PAGES_DIR/apt/dists/stable/main/binary-amd64" \
  "$PAGES_DIR/apt/dists/stable/main/binary-arm64" \
  "$PAGES_DIR/rpm/x86_64" \
  "$PAGES_DIR/rpm/aarch64"

# Keep previously published packages and add the new release artifacts.
shopt -s nullglob
for deb in "$DIST"/*.deb; do
  cp "$deb" "$PAGES_DIR/apt/pool/main/d/dryprobe/"
done
for rpm in "$DIST"/*.rpm; do
  case "$rpm" in
    *aarch64*|*arm64*) cp "$rpm" "$PAGES_DIR/rpm/aarch64/" ;;
    *) cp "$rpm" "$PAGES_DIR/rpm/x86_64/" ;;
  esac
done

gpg --batch --export "$KEYID" > "$PAGES_DIR/dryprobe.gpg"
gpg --batch --armor --export "$KEYID" > "$PAGES_DIR/dryprobe.asc"

# APT metadata. Filename paths in Packages are relative to apt/.
(
  cd "$PAGES_DIR/apt"
  apt-ftparchive --arch amd64 packages pool > dists/stable/main/binary-amd64/Packages
  apt-ftparchive --arch arm64 packages pool > dists/stable/main/binary-arm64/Packages
  gzip -9 -c dists/stable/main/binary-amd64/Packages > dists/stable/main/binary-amd64/Packages.gz
  gzip -9 -c dists/stable/main/binary-arm64/Packages > dists/stable/main/binary-arm64/Packages.gz

  cat > dists/stable/main/binary-amd64/Release <<EOF
Archive: stable
Component: main
Origin: DryProbe
Label: DryProbe
Architecture: amd64
EOF
  cat > dists/stable/main/binary-arm64/Release <<EOF
Archive: stable
Component: main
Origin: DryProbe
Label: DryProbe
Architecture: arm64
EOF

  rm -f dists/stable/Release dists/stable/Release.gpg dists/stable/InRelease
  apt-ftparchive \
    -o APT::FTPArchive::Release::Origin=DryProbe \
    -o APT::FTPArchive::Release::Label=DryProbe \
    -o APT::FTPArchive::Release::Suite=stable \
    -o APT::FTPArchive::Release::Codename=stable \
    -o APT::FTPArchive::Release::Architectures="amd64 arm64" \
    -o APT::FTPArchive::Release::Components=main \
    -o APT::FTPArchive::Release::Description="DryProbe CLI packages" \
    release dists/stable > "$WORKDIR/Release"
  mv "$WORKDIR/Release" dists/stable/Release

  gpg_sign --detach-sign --armor --output dists/stable/Release.gpg dists/stable/Release
  gpg_sign --clearsign --output dists/stable/InRelease dists/stable/Release
)

# YUM/DNF metadata, one repo per architecture plus a combined tree.
createrepo_c --update "$PAGES_DIR/rpm/x86_64" >/dev/null
createrepo_c --update "$PAGES_DIR/rpm/aarch64" >/dev/null
gpg_sign --detach-sign --armor --output "$PAGES_DIR/rpm/x86_64/repodata/repomd.xml.asc" "$PAGES_DIR/rpm/x86_64/repodata/repomd.xml"
gpg_sign --detach-sign --armor --output "$PAGES_DIR/rpm/aarch64/repodata/repomd.xml.asc" "$PAGES_DIR/rpm/aarch64/repodata/repomd.xml"

# Combined rpm/ tree for clients that prefer a single baseurl. Packages live
# in arch subdirs; keep copies at rpm/ as well for simpler createrepo layouts.
mkdir -p "$PAGES_DIR/rpm/packages"
for rpm in "$PAGES_DIR"/rpm/x86_64/*.rpm "$PAGES_DIR"/rpm/aarch64/*.rpm; do
  cp "$rpm" "$PAGES_DIR/rpm/packages/"
done
createrepo_c --update "$PAGES_DIR/rpm/packages" >/dev/null
gpg_sign --detach-sign --armor --output "$PAGES_DIR/rpm/packages/repodata/repomd.xml.asc" "$PAGES_DIR/rpm/packages/repodata/repomd.xml"

cat > "$PAGES_DIR/dryprobe.repo" <<'EOF'
[dryprobe]
name=DryProbe CLI
baseurl=https://dryprobe.github.io/cli/rpm/packages
enabled=1
gpgcheck=1
repo_gpgcheck=1
gpgkey=https://dryprobe.github.io/cli/dryprobe.asc
EOF

cat > "$PAGES_DIR/index.html" <<'EOF'
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>DryProbe packages</title>
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <style>
    body { font-family: sans-serif; max-width: 46rem; margin: 2rem auto; padding: 0 1rem; line-height: 1.45; }
    code, pre { font-family: ui-monospace, monospace; }
    pre { background: #f4f4f4; padding: 0.75rem 1rem; overflow-x: auto; }
  </style>
</head>
<body>
  <h1>DryProbe packages</h1>
  <p>Verify email addresses without sending mail.</p>
  <p>This site serves signed apt and yum/dnf repositories for the DryProbe CLI.
     Paths stay the same if the site later moves to a custom domain such as
     <code>pkg.dryprobe.com</code>; only the hostname in these commands changes.</p>

  <h2>apt</h2>
  <pre>sudo install -d -m 0755 /usr/share/keyrings
curl -fsSL https://dryprobe.github.io/cli/dryprobe.gpg | sudo tee /usr/share/keyrings/dryprobe.gpg >/dev/null
echo "deb [signed-by=/usr/share/keyrings/dryprobe.gpg] https://dryprobe.github.io/cli/apt stable main" | sudo tee /etc/apt/sources.list.d/dryprobe.list
sudo apt-get update
sudo apt-get install dryprobe</pre>

  <h2>yum / dnf</h2>
  <pre>sudo curl -fsSL https://dryprobe.github.io/cli/dryprobe.repo -o /etc/yum.repos.d/dryprobe.repo
sudo yum install dryprobe</pre>

  <p>Public key: <a href="dryprobe.asc">dryprobe.asc</a></p>
  <p><a href="https://dryprobe.com">dryprobe.com</a> · <a href="https://dryprobe.com/docs">docs</a> · <a href="https://github.com/DryProbe/cli">source</a></p>
</body>
</html>
EOF

touch "$PAGES_DIR/.nojekyll"

if [[ "${SKIP_PAGES_PUSH:-}" == "1" ]]; then
  echo "SKIP_PAGES_PUSH=1; left repository in $PAGES_DIR"
  exit 0
fi

git -C "$PAGES_DIR" config user.name "DryProbe"
git -C "$PAGES_DIR" config user.email "support@dryprobe.com"
git -C "$PAGES_DIR" add -A
if git -C "$PAGES_DIR" diff --cached --quiet; then
  echo "gh-pages already up to date"
  exit 0
fi
git -C "$PAGES_DIR" commit -m "Publish apt and rpm repositories for ${TAG}"
git -C "$PAGES_DIR" push origin HEAD:gh-pages
echo "published apt and rpm repositories for ${TAG}"
