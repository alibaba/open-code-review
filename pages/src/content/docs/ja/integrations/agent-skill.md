---
title: Agent Skills
---

利用するエージェントとレビュー用モデルを選びます。どちらのモードも Git 2.41 以上と `ocr` CLI が必要です。 [コーディングエージェント](../integrations/coding-agents/)

## インストール

skill を使いたいプロジェクト内で実行します。

```bash
npx skills add alibaba/open-code-review --skill open-code-review
```

これは
[skills registry](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md)
から skill ディレクトリを取得してプロジェクトに配置し、skills の規約を尊重するコーディング agent が次回の呼び出し時にそれをロードするようにします。skill を最新版に更新するには、このコマンドを再実行してください。

> **前提条件：** ネイティブモードでは OCR のモデルプロバイダーをローカルで設定する必要があります。認証情報を会話に貼り付けないでください。`ocr` がない場合のトラブルシューティングには、`npm install -g @alibaba-group/open-code-review` によるインストール手順があります。GitHub PR モードのみ、Python 3 と認証済みの `gh` も必要です。[設定](../../configuration/)を参照してください。

## レビューを実行 {#usage}

```text
open-code-review で手元の変更をレビューしてください。
```

エージェントの契約を使うには `open-code-review-delegate` を指定します。利用枠や料金は引き続き適用されます。

```bash
npx skills add alibaba/open-code-review --skill open-code-review-delegate
```

```text
open-code-review-delegate で手元の変更をレビューしてください。
```

[GitHub PR](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md) · [FAQ](../faq/)

<details>
<summary>手動コピー（システムレベル）</summary>

プロジェクトごとではなくグローバルに skill をインストールしたい場合は、フォルダを skills ディレクトリにコピーします。

```bash
mkdir -p ~/.claude/skills
cp -R /path/to/open-code-review/skills/open-code-review ~/.claude/skills/
```

これにより、マシン上のすべてのプロジェクトで skill が利用可能になります。

</details>

### Google Antigravity

どちらのスキルにも Git 2.41 以降と `ocr` CLI が必要です。

```bash
agy plugin install https://github.com/alibaba/open-code-review
```

ローカルのリポジトリからインストールするには、OCR リポジトリのルートで `bash .antigravity-plugin/install-local.sh` を実行します（Windows では Git Bash を使用）。スクリプトは `HEAD` からプラグインのファイルを取り出してインストールします。

`agy plugin list --json` で両方のスキルがインストールされたことを確認し、レビュー対象のプロジェクトで `agy` を起動します。すでに開いている CLI セッションにレビュー用のコマンドが表示されない場合は、`/skills reload` を実行します。

- `/open-code-review` は OCR に設定したモデルでコードをレビューします。
- `/open-code-review-delegate` は現在の Antigravity セッションのモデルで変更をレビューし、結果を報告します。[デリゲーションモード](https://open-codereview.ai/docs/delegate)では、ローカルの `ocr` CLI が対象ファイルを選び、レビュールールを提供します。

[コーディングエージェント](../integrations/coding-agents/) · [デリゲーションモード](../integrations/delegate/)
