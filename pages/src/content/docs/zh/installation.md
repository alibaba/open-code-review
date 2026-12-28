---
title: 安装
sidebar:
  order: 4
---

安装 `ocr` CLI 有五种受支持的方式。

## NPM（推荐） {#npm-recommended}

#### 安装 {#install}

```bash
npm install -g @alibaba-group/open-code-review
```

固定到某个版本：

```bash
npm install -g @alibaba-group/open-code-review@<version>
```

#### 更新 {#updating}

通过 NPM 安装时，`ocr` 默认会自动保持最新（静态二进制不参与此机制）。每次运行
`ocr` 时，wrapper 会在后台静默检查 registry 上的最新版本，发现更新即自动升级，
不影响本次评审。两次检查之间有 18 分钟冷却，可用 `OCR_UPDATE_INTERVAL`（分钟）调整。

关闭自动更新，将 `OCR_NO_UPDATE` 设为任意非空值即可：

```bash
export OCR_NO_UPDATE=1
```

此设置会停止后台检查和自动更新，但之前缓存的升级提示仍可能显示。

#### 卸载 {#uninstalling}

```bash
npm uninstall -g @alibaba-group/open-code-review
```

## Homebrew（macOS / Linux） {#homebrew-macos-linux}

```bash
brew install open-code-review
```

该 formula 会从源码构建并安装 `ocr` 二进制。

后续升级：

```bash
brew upgrade open-code-review
```

## 安装脚本（curl | sh） {#install-script-curl-sh}

一个便捷安装器，封装了 GitHub Release 二进制下载（带校验）——适合 CI 基础
镜像和无界面环境：

```bash
curl -fsSL https://open-codereview.ai/install.sh | sh
```

它识别三个环境变量：

| 变量 | 默认值 | 用途 |
|---|---|---|
| `OCR_INSTALL_DIR` | `/usr/local/bin` | 放置 `ocr` 二进制的位置。 |
| `OCR_VERSION` | 最新 release | 固定到某个 release tag（如 `v1.2.3`）。 |
| `OCR_GITHUB_MIRROR` | （未设置） | 通过 GitHub 镜像域名下载 release 二进制及其校验和（如 `gh-proxy.com`）。 |

该脚本支持 `darwin` 与 `linux` 的 `amd64` / `arm64`。

#### 使用 GitHub 镜像 {#using-a-github-mirror}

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

在 Windows（PowerShell 5.1+）上，请改用 PowerShell 安装脚本：

```powershell
irm https://open-codereview.ai/install.ps1 | iex
```

它同样识别 `OCR_INSTALL_DIR`、`OCR_VERSION` 与 `OCR_GITHUB_MIRROR`
（通过 `$env:OCR_INSTALL_DIR` / `$env:OCR_VERSION` /
`$env:OCR_GITHUB_MIRROR` 设置）。默认安装位置为 `%LOCALAPPDATA%\Programs\ocr`。

## GitHub Release 二进制 {#github-release-binary}

如果你不想装 Node.js，可直接从
[releases 页面](https://github.com/alibaba/open-code-review/releases)获取
静态二进制：

```bash
# macOS (Apple Silicon)
curl -Lo ocr https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-darwin-arm64
chmod +x ocr && sudo mv ocr /usr/local/bin/ocr

# macOS (Intel)
curl -Lo ocr https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-darwin-amd64
chmod +x ocr && sudo mv ocr /usr/local/bin/ocr

# Linux x86_64
curl -Lo ocr https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-linux-amd64
chmod +x ocr && sudo mv ocr /usr/local/bin/ocr

# Linux ARM64
curl -Lo ocr https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-linux-arm64
chmod +x ocr && sudo mv ocr /usr/local/bin/ocr

# Windows (AMD64)
curl -Lo ocr.exe https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-windows-amd64.exe

# Windows (ARM64)
curl -Lo ocr.exe https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-windows-arm64.exe
```

每个 release 还会在二进制旁发布 `sha256sum.txt`，供你校验完整性：

```bash
curl -LO https://github.com/alibaba/open-code-review/releases/latest/download/sha256sum.txt
shasum -a 256 -c sha256sum.txt --ignore-missing
```

## 从源码构建 {#build-from-source}

仅当你要修改 OCR 本身，或在某个没有预编译二进制的平台上运行时才需要此方式。

#### 前置条件 {#prerequisites}

- [Go ≥ 1.26.10](https://go.dev/dl/)
- [Git](https://git-scm.com/)
- [Make](https://www.gnu.org/software/make/)

#### 构建 {#build}

```bash
git clone https://github.com/alibaba/open-code-review.git
cd open-code-review
make build              # 产出 dist/opencodereview（Windows 上是 dist/opencodereview.exe）
sudo cp dist/opencodereview /usr/local/bin/ocr
```

#### 为其他平台构建 {#build-for-another-platform}

```bash
make build-linux-amd64
make build-linux-arm64
make build-darwin-amd64
make build-darwin-arm64
make build-windows-amd64   # Windows (x86_64)
make build-windows-arm64   # Windows (ARM64)
make build-all          # 一次性构建全部六个
make sha256sum          # 同时产出 sha256sum.txt
```

`make dist` 会运行 `clean → build-all → sha256sum`，并在二进制旁写入一个
`VERSION` 文件——这正是 release 流水线执行的步骤。

#### 运行测试 {#run-tests}

```bash
make test               # LC_ALL=C go test -v -race -count=1 ./...
```

## 验证安装 {#verifying-the-install}

无论二进制来自哪里：

```bash
ocr version             # 打印版本 + git commit + 构建日期
ocr --help              # 顶层用法
ocr review --help       # 完整的 review 命令参数列表
```

如果出现 "command not found" 错误，请确认安装位置在你的 `$PATH` 上：

```bash
which ocr
echo $PATH
```


## 启用 Shell 补全（可选） {#enable-shell-completion-optional}

`ocr` 支持 bash、zsh、fish 和 PowerShell 的 Tab 补全。

```bash
# bash
source <(ocr completion bash)

# zsh
ocr completion zsh > "${fpath[1]}/_ocr"
```

完整的 fish、PowerShell 及持久化配置说明，请参见 [CLI 参考](/docs/cli-reference#ocr-completion)。


## OCR 在哪里存放状态 {#where-ocr-stores-state}

未设置 `OCR_HOME` 或值为空时，CLI 使用 `~/.opencodereview`。要使用其他目录，请在运行 OCR 前将 `OCR_HOME` 设为绝对路径，例如在 macOS 或 Linux 上运行 `export OCR_HOME=/data/ocr`。表中的 `<storage>` 指选定的 CLI 存储目录。npm 更新状态和项目规则仍保存在原来的位置。

已有数据不会自动迁移。如需保留，请在切换前将配置和会话复制到新目录。

| 路径 | 存放内容 |
|---|---|
| `<storage>/config.json` | LLM 端点、语言、遥测配置（由 `ocr config set` 管理）。 |
| `<storage>/rule.json` | 可选的全局评审规则。 |
| `<storage>/sessions/<encoded-repo-path>/<session-id>.jsonl` | 每次评审会话的流式 JSONL 转录，供 `ocr viewer` 使用。 |
| `~/.opencodereview/{last-update-check,update.lock,update-available}` | NPM wrapper 的后台更新检查状态。wrapper 会轮询是否有更新的 release（默认约每 18 分钟一次）并打印升级提示。用 `OCR_NO_UPDATE=1` 禁用后台检查，或用 `OCR_UPDATE_INTERVAL`（分钟）调整间隔。静态二进制不写入这些文件。 |
| `<repo>/.opencodereview/rule.json` | 可选的项目级评审规则——可安全提交。 |

## 另见 {#see-also}

- [快速开始](../quickstart/)——配置 LLM 并完成首次评审。
- [配置](../configuration/)——OCR 接受的每个环境变量与 config key。
- [贡献](../contributing/)——从源码构建、跑测试并参与开发。
