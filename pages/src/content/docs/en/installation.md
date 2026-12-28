---
title: Installation
---

Git 2.41+ · macOS / Linux / Windows

## NPM (recommended)

```bash
npm install -g @alibaba-group/open-code-review
```

Pin a specific version:

```bash
npm install -g @alibaba-group/open-code-review@<version>
```

## Homebrew (macOS / Linux)

```bash
brew install open-code-review
```

## Install script (curl | sh)

macOS / Linux (amd64, arm64)

```bash
curl -fsSL https://open-codereview.ai/install.sh | sh
```

On Windows (PowerShell 5.1+), use the PowerShell installer instead:

```powershell
irm https://open-codereview.ai/install.ps1 | iex
```

It honours the same `OCR_INSTALL_DIR`, `OCR_VERSION`, and
`OCR_GITHUB_MIRROR` variables (set via `$env:OCR_INSTALL_DIR` /
`$env:OCR_VERSION` / `$env:OCR_GITHUB_MIRROR`). The default
install location is `%LOCALAPPDATA%\Programs\ocr`.

<details>
<summary>Using a GitHub mirror</summary>

| Variable | Default | Purpose |
|---|---|---|
| `OCR_INSTALL_DIR` | `/usr/local/bin` | Where to place the `ocr` binary. |
| `OCR_VERSION` | latest release | Pin a specific release tag (e.g. `v1.2.3`). |
| `OCR_GITHUB_MIRROR` | *(unset)* | Download the release binary and its checksum through a GitHub mirror domain (e.g. `gh-proxy.com`). |

In regions where network access to GitHub is slow, set `OCR_GITHUB_MIRROR`
to a mirror domain to download the release binary and its checksum through it:

```bash
export OCR_GITHUB_MIRROR='YOUR_MIRROR_DOMAIN'
```

The value must be a bare domain name — no `https://` scheme and no trailing
slash (`gh-proxy.com`, not `https://gh-proxy.com/`). It is used as a *path
prefix* mirror: the binary is fetched from
`https://<mirror>/github.com/alibaba/open-code-review/releases/download/<version>/…`.
Domain-substitution mirrors (e.g. one that rewrites `github.com` to
`hub.example.org`) won't match this shape — use a path-prefix mirror instead.

The mirror covers both the release binary and its `sha256sum.txt` checksum.
Version resolution (when `OCR_VERSION` is unset) still calls the GitHub API
directly, not the mirror. To skip version resolution entirely, pin a version:

```bash
export OCR_VERSION='v1.2.3'
```

> **Security note:** The mirror is a third-party service, so when
> `OCR_GITHUB_MIRROR` is set both the binary and its `sha256sum.txt` are
> downloaded from it. A malicious mirror can therefore serve a tampered
> binary together with a matching checksum; the integrity guarantee does not
> apply in mirror mode. Verify the downloaded file against the upstream
> `sha256sum.txt` on the
> [releases page](https://github.com/alibaba/open-code-review/releases)
> if you cannot trust the mirror.

</details>

## GitHub Release binary

[GitHub Releases](https://github.com/alibaba/open-code-review/releases) — Download the binary for your OS and CPU along with `sha256sum.txt`. Check the digest against the original filename before renaming it to `ocr` (`ocr.exe` on Windows). Make it executable on macOS or Linux and put it on your `PATH`.

## Verifying the install

```bash
ocr version
ocr review --help
```

[Enable Shell Completion (optional)](../cli-reference/#ocr-completion)

## Build from source

[Contribution Guide](../contributing/)

## Updating

When installed via NPM, `ocr` keeps itself up to date automatically by
default (the static binary opts out of this mechanism). On each `ocr` run,
the wrapper silently checks the registry for the latest version in the
background and upgrades automatically when an update is found, without
affecting the current review. There's an 18-minute cooldown between checks,
tunable with `OCR_UPDATE_INTERVAL` (minutes).

To turn off auto-updates, set `OCR_NO_UPDATE` to any non-empty value:

```bash
export OCR_NO_UPDATE=1
```

This disables background update checks and automatic upgrades. A previously cached upgrade hint may still appear.

```bash
brew upgrade open-code-review
```

## Uninstalling

```bash
npm uninstall -g @alibaba-group/open-code-review
```

```bash
brew uninstall open-code-review
```

[Quick Start](../quickstart/) · [Model Configuration](../configuration/) · [Advanced Configuration](../advanced-configuration/) · [FAQ](../faq/)
