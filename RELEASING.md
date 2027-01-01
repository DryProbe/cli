# Releasing DryProbe CLI

Do not tag a release until this packaging work is merged to `main` and the repository secrets below are in place.

## Repository secrets

These secrets belong on `DryProbe/cli` (Settings → Secrets and variables → Actions):

| Secret | What it must contain |
| --- | --- |
| `HOMEBREW_TAP_DEPLOY_KEY` | ed25519 SSH private key whose public half is a write deploy key on `DryProbe/homebrew-tap`. Used to publish `Formula/dryprobe.rb`. |
| `SCOOP_BUCKET_DEPLOY_KEY` | ed25519 SSH private key whose public half is a write deploy key on `DryProbe/scoop-bucket`. Used by GoReleaser (`repository.git`) to publish `dryprobe.json`. |
| `GPG_PRIVATE_KEY` | ASCII-armored private key used to sign the apt `Release` / `InRelease` files and the yum `repomd.xml`. Current key: ed25519, uid `DryProbe Packages <support@dryprobe.com>`, fingerprint `2823398ED3CA31E7B535B20EAC92F611685BB907`. |
| `GPG_PASSPHRASE` | Passphrase for that private key. An empty value is valid and expected when the key has no passphrase. |
| `NPM_TOKEN` | npm token for account `bernieblume`, which already owns the `@dryprobe` scope. The token must be able to publish the unscoped package `dryprobe` and `@dryprobe/cli-darwin-amd64`, `@dryprobe/cli-darwin-arm64`, `@dryprobe/cli-linux-amd64`, `@dryprobe/cli-linux-arm64`, `@dryprobe/cli-windows-amd64`, and `@dryprobe/cli-windows-arm64`. |
| `WINGET_GITHUB_TOKEN` | Not set yet. Optional for the first release. Classic PAT with `public_repo`, or a token that can fork `microsoft/winget-pkgs` and open pull requests. The first winget submission is a documented manual step. |

`GITHUB_TOKEN` is provided by Actions and is enough to create the GitHub Release and push the `gh-pages` branch.

## One-time setup after merge

1. Confirm the secrets above are present. The tap and bucket deploy keys must keep write access.
2. Enable GitHub Pages for this repository: Settings → Pages → Deploy from branch `gh-pages` / `/` (root). The first release workflow creates `gh-pages`.
3. Confirm `DryProbe/homebrew-tap` and `DryProbe/scoop-bucket` are public.

The release workflow publishes the matching GPG public key as `dryprobe.gpg` and `dryprobe.asc` on the package site.

## Cut v0.1.0

After the packaging PR is merged to `main`:

```sh
git checkout main
git pull origin main
git tag v0.1.0
git push origin v0.1.0
```

The `release` workflow then:

1. Runs tests and GoReleaser (binaries, checksums, `.deb` / `.rpm`, GitHub Release, Homebrew formula via `HOMEBREW_TAP_DEPLOY_KEY`, Scoop manifest via `SCOOP_BUCKET_DEPLOY_KEY`, winget manifests).
2. Publishes the npm packages.
3. Builds and signs the apt and yum repositories onto `gh-pages`. An empty `GPG_PASSPHRASE` is accepted.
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
