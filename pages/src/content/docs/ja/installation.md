---
title: インストール
---

Git 2.41+ · macOS / Linux / Windows

## NPM（推奨）

```bash
npm install -g @alibaba-group/open-code-review
```

特定のバージョンに固定：

```bash
npm install -g @alibaba-group/open-code-review@<version>
```

## Homebrew（macOS / Linux）

```bash
brew install open-code-review
```

## インストールスクリプト（curl | sh）

macOS / Linux (amd64, arm64)

```bash
curl -fsSL https://open-codereview.ai/install.sh | sh
```

Windows（PowerShell 5.1+）では、代わりに PowerShell インストーラーを使用してください：

```powershell
irm https://open-codereview.ai/install.ps1 | iex
```

同じ `OCR_INSTALL_DIR`、`OCR_VERSION`、`OCR_GITHUB_MIRROR` を認識します
（`$env:OCR_INSTALL_DIR` / `$env:OCR_VERSION` /
`$env:OCR_GITHUB_MIRROR` で設定）。デフォルトのインストール先は
`%LOCALAPPDATA%\Programs\ocr` です。

<details>
<summary>GitHub ミラーを使用する</summary>

| 変数 | デフォルト値 | 用途 |
|---|---|---|
| `OCR_INSTALL_DIR` | `/usr/local/bin` | `ocr` バイナリを配置する場所。 |
| `OCR_VERSION` | 最新 release | 特定の release tag に固定します（例：`v1.2.3`）。 |
| `OCR_GITHUB_MIRROR` | （未設定） | GitHub ミラードメイン経由でリリースバイナリとそのチェックサムをダウンロードします（例：`gh-proxy.com`）。 |

一部の地域では GitHub へのネットワークアクセスが遅いため、`OCR_GITHUB_MIRROR` にミラードメインを設定すると、リリースバイナリとそのチェックサムをミラー経由でダウンロードできます：

```bash
export OCR_GITHUB_MIRROR='YOUR_MIRROR_DOMAIN'
```

値はスキームや末尾スラッシュを含まないベアドメインである必要があります（`https://gh-proxy.com/` ではなく `gh-proxy.com`）。これは*パスプレフィックス*ミラーとして使用されます。バイナリは
`https://<ミラー>/github.com/alibaba/open-code-review/releases/download/<バージョン>/…`
から取得されます。ドメイン置換型ミラー（例：`github.com` を `hub.example.org` に書き換えるもの）はこの形式に一致しません——パスプレフィックス型のミラーを使用してください。

ミラーはリリースバイナリとその `sha256sum.txt` チェックサムの両方をカバーします。バージョン解決（`OCR_VERSION` が未設定の場合）は引き続きミラーではなく GitHub API を直接呼び出します。バージョン解決を完全にスキップするには、バージョンを固定してください：

```bash
export OCR_VERSION='v1.2.3'
```

> **セキュリティ上の注意：** ミラーは第三者のサービスであるため、`OCR_GITHUB_MIRROR` を設定するとバイナリとその `sha256sum.txt` の両方がミラーからダウンロードされます。つまり、悪意のあるミラーは改ざんされたバイナリと一致するチェックサムを同時に配布できます。そのため、ミラーモードでは完全性の保証はありません。ミラーを信頼できない場合は、[releases ページ](https://github.com/alibaba/open-code-review/releases) のアップストリームの `sha256sum.txt` と照合して検証してください。

</details>

## GitHub Release バイナリ

[GitHub Releases](https://github.com/alibaba/open-code-review/releases) — OS と CPU に合うバイナリと `sha256sum.txt` を取得し、元の名前で検証後に `ocr`（Windows は `ocr.exe`）に変更します。macOS と Linux では実行権限を与え、`PATH` に配置します。

## インストールの検証

```bash
ocr version
ocr review --help
```

[シェル補完を有効にする（任意）](../cli-reference/#ocr-completion)

## ソースからビルドする {#build-from-source}

[貢献する](../contributing/)

## 更新

NPM 経由でインストールした場合、`ocr` はデフォルトで自動的に最新の状態を保ちます
（静的バイナリはこのメカニズムの対象外です）。`ocr` を実行するたびに、wrapper は
バックグラウンドで registry の最新バージョンを静かにチェックし、更新が見つかると
今回のレビューに影響を与えることなく自動的にアップグレードします。チェックの間には
18 分のクールダウンがあり、`OCR_UPDATE_INTERVAL`（分）で調整できます。

自動更新をオフにするには、`OCR_NO_UPDATE` に空でない任意の値を設定します。

```bash
export OCR_NO_UPDATE=1
```

バックグラウンドでの更新確認と自動アップグレードは停止しますが、キャッシュ済みの更新案内は表示されることがあります。

```bash
brew upgrade open-code-review
```

## アンインストール {#uninstalling}

```bash
npm uninstall -g @alibaba-group/open-code-review
```

```bash
brew uninstall open-code-review
```

[クイックスタート](../quickstart/) · [モデル設定](../configuration/) · [詳細設定](../advanced-configuration/) · [FAQ](../faq/)
