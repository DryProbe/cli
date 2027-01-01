# DryProbe CLI

Verify email addresses without sending mail.

The DryProbe CLI checks addresses from your terminal, scripts, and CI. It detects disposable and catch-all addresses, prints JSON for scripts and AI agents, and checks batch CSV files. Unknown results are never charged.

- Website: [https://dryprobe.com](https://dryprobe.com)
- Docs: [https://dryprobe.com/docs](https://dryprobe.com/docs)

## Install

### Homebrew (macOS and Linux)

```sh
brew install dryprobe/tap/dryprobe
```

### Scoop (Windows)

```sh
scoop bucket add dryprobe https://github.com/DryProbe/scoop-bucket
scoop install dryprobe
```

### apt (Debian, Ubuntu)

```sh
sudo install -d -m 0755 /usr/share/keyrings
curl -fsSL https://dryprobe.github.io/cli/dryprobe.gpg | sudo tee /usr/share/keyrings/dryprobe.gpg >/dev/null
echo "deb [signed-by=/usr/share/keyrings/dryprobe.gpg] https://dryprobe.github.io/cli/apt stable main" | sudo tee /etc/apt/sources.list.d/dryprobe.list
sudo apt-get update
sudo apt-get install dryprobe
```

The same paths work if the repository later moves to a custom domain such as `pkg.dryprobe.com`; only the hostname changes.

### yum / dnf (Fedora, RHEL, Amazon Linux)

```sh
sudo curl -fsSL https://dryprobe.github.io/cli/dryprobe.repo -o /etc/yum.repos.d/dryprobe.repo
sudo yum install dryprobe
```

### winget (Windows)

After the first community package is accepted:

```sh
winget install DryProbe.DryProbe
```

Until then, use Scoop or download a Windows zip from [GitHub Releases](https://github.com/DryProbe/cli/releases).

### npm

```sh
npx dryprobe check a@b.com
npm i -g dryprobe
```

### Go

```sh
go install github.com/DryProbe/cli/cmd/dryprobe@latest
```

### Install script

```sh
curl -fsSL https://github.com/DryProbe/cli/releases/latest/download/install.sh | sh
```

The script detects OS and architecture, downloads the matching GitHub Release archive, verifies the SHA-256 checksum, and installs to `/usr/local/bin` when that directory is writable, otherwise `~/.local/bin`.

### GitHub Releases

Download an archive for your OS and architecture from [GitHub Releases](https://github.com/DryProbe/cli/releases), then put `dryprobe` on your `PATH`.

## Quickstart

Create an API key at [https://dryprobe.com](https://dryprobe.com), then:

```sh
export DRYPROBE_API_KEY=dp_live_...

# Verify one address
dryprobe check a@b.com

# JSON output for scripts and AI agents
dryprobe check --json a@b.com

# Batch a CSV (or a newline-separated list)
dryprobe batch list.csv
dryprobe batch --json list.csv
dryprobe batch --csv list.csv

# Account quota
dryprobe account
```

You can also store the key in `~/.config/dryprobe/config.json`:

```json
{"api_key":"dp_live_..."}
```

`dryprobe check` exit codes: `0` valid, `1` invalid or disposable, `2` catch-all or unknown, `3` error.

## License

MIT. Maintainer: DryProbe <support@dryprobe.com>.
