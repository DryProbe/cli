# Releasing DryProbe CLI

Do not tag a release until this packaging work is merged to `main` and the repository secrets below are in place.

## Repository secrets

Add these on `DryProbe/cli` (Settings → Secrets and variables → Actions):

| Secret | What it must contain |
| --- | --- |
| `HOMEBREW_TAP_GITHUB_TOKEN` | Fine-grained PAT (or GitHub App token) with **Contents: Read and write** on `DryProbe/homebrew-tap`. Used to publish `Formula/dryprobe.rb`. |
| `SCOOP_GITHUB_TOKEN` | Fine-grained PAT with **Contents: Read and write** on `DryProbe/scoop-bucket`. Used to publish `dryprobe.json`. A single fine-grained PAT that has contents:write on **both** `DryProbe/homebrew-tap` and `DryProbe/scoop-bucket` can be stored in both secrets. |
| `GPG_PRIVATE_KEY` | ASCII-armored private key used to sign the apt `Release` / `InRelease` files and the yum `repomd.xml`. Generate a dedicated key; do not reuse a personal key. |
| `GPG_PASSPHRASE` | Passphrase for that private key. Use an empty secret only if the key was generated with `%no-protection`. |
| `NPM_TOKEN` | npm automation token (or granular token) that can publish the unscoped package `dryprobe` and the scoped packages `@dryprobe/cli-darwin-amd64`, `@dryprobe/cli-darwin-arm64`, `@dryprobe/cli-linux-amd64`, `@dryprobe/cli-linux-arm64`, `@dryprobe/cli-windows-amd64`, and `@dryprobe/cli-windows-arm64`. The `@dryprobe` org must exist on npm and the token owner must be a member. |
| `WINGET_GITHUB_TOKEN` | Optional for the first release. Classic PAT with `public_repo`, or a token that can fork `microsoft/winget-pkgs` and open pull requests. The first winget submission is a documented manual step; later releases can use this token after `DryProbe/winget-pkgs` exists as a fork. |

`GITHUB_TOKEN` is provided by Actions and is enough to create the GitHub Release and push the `gh-pages` branch.

## One-time setup after merge

1. Add the secrets above.
2. Enable GitHub Pages for this repository: Settings → Pages → Deploy from branch `gh-pages` / `/` (root). The first release workflow creates `gh-pages`.
3. Create the npm organization `@dryprobe` if it does not already exist.
4. Confirm `DryProbe/homebrew-tap` and `DryProbe/scoop-bucket` are public and writable by the PAT.

Generate a signing key (example):

```sh
gpg --batch --generate-key <<'EOF'
%no-protection
Key-Type: RSA
Key-Length: 4096
Name-Real: DryProbe
Name-Email: support@dryprobe.com
Expire-Date: 0
EOF
gpg --armor --export-secret-keys support@dryprobe.com
```

Store the armored private key in `GPG_PRIVATE_KEY`. The release workflow publishes the matching public key as `dryprobe.gpg` and `dryprobe.asc` on the package site.

## Cut v0.1.0

After the packaging PR is merged to `main`:

```sh
git checkout main
git pull origin main
git tag v0.1.0
git push origin v0.1.0
```

The `release` workflow then:

1. Runs tests and GoReleaser (binaries, checksums, `.deb` / `.rpm`, GitHub Release, Homebrew formula, Scoop manifest, winget manifests).
2. Publishes the npm packages.
3. Builds and signs the apt and yum repositories onto `gh-pages`.
4. Attaches `winget-manifests.tar.gz` to the GitHub Release.

Watch the Actions run for `v0.1.0`. If a publish step fails, fix the missing secret and re-run the failed jobs; do not move the tag.

## First winget submission (manual)

1. Download `winget-manifests.tar.gz` from the `v0.1.0` GitHub Release.
2. Fork [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs) to `DryProbe/winget-pkgs` if that fork does not exist.
3. Copy the manifests to `manifests/d/DryProbe/DryProbe/0.1.0/`.
4. Open a pull request against `microsoft/winget-pkgs`.
5. After the package is accepted, `winget install DryProbe.DryProbe` works. Later versions can set `skip_upload: false` in `.goreleaser.yaml` once `WINGET_GITHUB_TOKEN` is configured.

## Custom package domain

The apt and yum layouts use paths relative to the site root (`/apt`, `/rpm/packages`, `/dryprobe.gpg`). To serve them from `pkg.dryprobe.com`, point that hostname at this Pages site and replace `dryprobe.github.io/cli` with `pkg.dryprobe.com` in the install commands and in `dryprobe.repo`.
