---
title: 安装
---

Git 2.41+ · macOS / Linux / Windows

## NPM（推荐）

```bash
npm install -g @alibaba-group/open-code-review
```

固定到某个版本：

```bash
npm install -g @alibaba-group/open-code-review@<version>
```

## Homebrew（macOS / Linux）

```bash
brew install open-code-review
```

## 安装脚本（curl | sh）

macOS / Linux (amd64, arm64)

```bash
curl -fsSL https://open-codereview.ai/install.sh | sh
```

在 Windows（PowerShell 5.1+）上，请改用 PowerShell 安装脚本：

```powershell
irm https://open-codereview.ai/install.ps1 | iex
```

它同样识别 `OCR_INSTALL_DIR`、`OCR_VERSION` 与 `OCR_GITHUB_MIRROR`
（通过 `$env:OCR_INSTALL_DIR` / `$env:OCR_VERSION` /
`$env:OCR_GITHUB_MIRROR` 设置）。默认安装位置为 `%LOCALAPPDATA%\Programs\ocr`。

<details>
<summary>使用 GitHub 镜像</summary>

| 变量 | 默认值 | 用途 |
|---|---|---|
| `OCR_INSTALL_DIR` | `/usr/local/bin` | 放置 `ocr` 二进制的位置。 |
| `OCR_VERSION` | 最新 release | 固定到某个 release tag（如 `v1.2.3`）。 |
| `OCR_GITHUB_MIRROR` | （未设置） | 通过 GitHub 镜像域名下载 release 二进制及其校验和（如 `gh-proxy.com`）。 |

在部分网络访问 GitHub 较慢的地区，可设置 `OCR_GITHUB_MIRROR` 为某个镜像域名，通过它下载 release 二进制及其校验和：

```bash
export OCR_GITHUB_MIRROR='YOUR_MIRROR_DOMAIN'
```

该值必须是裸域名——不带 `https://` 前缀，也不带结尾斜杠（如 `gh-proxy.com`，而不是 `https://gh-proxy.com/`）。它作为*路径前缀*镜像使用：二进制从
`https://<镜像>/github.com/alibaba/open-code-review/releases/download/<版本>/…`
下载。域名替换型镜像（例如把 `github.com` 重写为 `hub.example.org`）不匹配这种形式——请改用路径前缀型镜像。

镜像同时覆盖 release 二进制及其 `sha256sum.txt` 校验和。版本解析（当未设置 `OCR_VERSION` 时）仍会直接调用 GitHub API，而非镜像。要完全跳过版本解析，请固定版本：

```bash
export OCR_VERSION='v1.2.3'
```

> **安全提示：** 镜像是第三方服务，设置 `OCR_GITHUB_MIRROR` 后，二进制及其 `sha256sum.txt` 都会从该镜像下载。这意味着恶意镜像可以同时提供被篡改的二进制和与之匹配的校验和，因此镜像模式下完整性保证不再成立。如果无法信任该镜像，请对照 [releases 页面](https://github.com/alibaba/open-code-review/releases) 上的上游 `sha256sum.txt` 验证下载文件。

</details>

## GitHub Release 二进制

[GitHub Releases](https://github.com/alibaba/open-code-review/releases) — 下载对应系统和架构的二进制文件及 `sha256sum.txt`，按原文件名核对校验和后重命名为 `ocr`（Windows 为 `ocr.exe`）。macOS 和 Linux 下请添加执行权限，并将文件放在 `PATH` 中。

## 验证安装

```bash
ocr version
ocr review --help
```

[启用 Shell 补全（可选）](../cli-reference/#ocr-completion)

## 从源码构建

[参与贡献](../contributing/)

## 更新

通过 NPM 安装时，`ocr` 默认会自动保持最新（静态二进制不参与此机制）。每次运行
`ocr` 时，wrapper 会在后台静默检查 registry 上的最新版本，发现更新即自动升级，
不影响本次评审。两次检查之间有 18 分钟冷却，可用 `OCR_UPDATE_INTERVAL`（分钟）调整。

关闭自动更新，将 `OCR_NO_UPDATE` 设为任意非空值即可：

```bash
export OCR_NO_UPDATE=1
```

此设置会停止后台检查和自动更新，但之前缓存的升级提示仍可能显示。

```bash
brew upgrade open-code-review
```

## 卸载

```bash
npm uninstall -g @alibaba-group/open-code-review
```

```bash
brew uninstall open-code-review
```

[快速开始](../quickstart/) · [模型配置](../configuration/) · [高级配置](../advanced-configuration/) · [常见问题](../faq/)
