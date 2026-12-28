---
title: クイックスタート
---

Git リポジトリで最初のレビューを実行します。どちらの方法にも Git 2.41 以上と `ocr` CLI が必要です。

<!-- agent -->

## 1. スキルをインストール {#install-skills}

プロジェクト内で次のコマンドを実行し、Claude Code、Codex、Cursor などのエージェントと下記のスキルを選択します。

```bash
npx skills add alibaba/open-code-review
```

`ocr` がない場合、許可があればエージェントがインストールできます。手動の場合：[インストール](../installation/)

## 2. レビューするモデルを選択 {#choose-mode}

- **ネイティブモード（推奨）** `open-code-review` — OCR 専用のレビューエージェントが、問題箇所の特定や再確認を含む全工程を実行します。初回は端末で `ocr config provider` を実行してモデルを設定してください。
- **デリゲートモード** `open-code-review-delegate` — エージェントのモデルと利用枠を使用します。OCR 用の認証は不要です。

## 3. エージェントに依頼 {#ask-agent}

エージェントのチャットで次のいずれかを送信します。デリゲートモードでは `open-code-review` を `open-code-review-delegate` に置き換えてください。

**ローカルの変更をレビュー**

```text
open-code-review で手元の変更をレビューしてください。
```

**GitHub の PR をレビュー**

例の URL を対象 PR の完全な URL に置き換えます。PR のレビューには認証済みの GitHub CLI（`gh`）が必要です。ネイティブモードでは Python 3 も必要です。

```text
open-code-review でこの PR をレビューしてください： https://github.com/alibaba/open-code-review/pull/2471
```

エージェントの報告で対象ファイル、指摘、未確認の項目を確認します。

[コーディングエージェント](../integrations/coding-agents/) · [デリゲーションモード](../integrations/delegate/) · [FAQ](../faq/)

<!-- cli -->

## 1. CLI をインストール {#step-1-install-the-cli}

```bash
npm install -g @alibaba-group/open-code-review
```

このコマンドには Node.js が必要です。別の方法は次を参照してください：[インストール](../installation/)。

## 2. モデルを設定 {#step-2-configure-an-llm}

```bash
ocr config provider
```

プロバイダーを選択し、認証してモデルを選びます。OCR が接続を自動で確認します。

## 3. レビューを実行 {#step-4-run-your-first-review}

レビュー対象に応じてコマンドを一つ選びます。変更と関連コードをプロバイダーに送ります。

```bash
ocr review  # 未コミットの変更をレビュー
```

```bash
ocr review --commit HEAD  # 最新のコミットをレビュー
```

```bash
ocr review --from main  # main から分岐後に現在のブランチでコミットした変更をレビュー
```

選んだコマンドに `--preview` を付けると、モデルを呼び出さずに対象を確認できます（例：`ocr review --preview`）。

ファイル名、行番号、最後の集計を確認します。例：

```text
─── src/checkout.ts:24 ───
An empty cart passes this check.
[ocr] Summary: 1 file(s) reviewed, 1 comment(s), ...
```

[コードレビュー](../review/) · [ファイルスキャン](../scan/) · [セッションビューア](../viewer/) · [FAQ](../faq/)
