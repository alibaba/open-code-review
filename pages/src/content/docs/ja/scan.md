---
title: ファイルスキャン
---

変更点には `ocr review`、差分がなくてもファイル全体を調べるには `ocr scan` を使います。 [コードレビュー](../review/)

## ディレクトリを指定 {#directory}

`src` をリポジトリルートからの相対パスに置き換えます。ファイル全体をモデルに送る前にファイル数と行数を確認します。

```bash
ocr scan --path src --preview
```

範囲を確認したら、モデルを設定し、`--preview` を外して実行します。 [モデル設定](../configuration/)

```bash
ocr scan --path src
```

## ファイルやディレクトリを選択 {#paths}

```bash
ocr scan --path src/api,src/checkout.ts
```

## 生成ファイルを除外 {#exclude}

```bash
ocr scan --path src --exclude '**/generated/**,*.pb.go'
```

[レビュールール](../review-rules/)

## リポジトリ全体をスキャン {#repository}

`--path` を省略すると対象ファイルをすべてスキャンします。大規模な場合は先にプレビューし、ディレクトリ単位に分けると消費量を抑えられます。

`--max-tokens-budget` で合計トークン使用量を制限できます。途中で終了する場合があるため、対象範囲と警告を確認します。 [CLI リファレンス](../cli-reference/)

```bash
ocr scan --preview
```

```bash
ocr scan
```

## 中断した処理を再開 {#resume}

セッション ID を確認し、同じ範囲を指定します。入力が変わった場合は新たに実行します。

```bash
ocr session list
ocr scan --path src --resume <session-id>
```

[セッションビューア](../viewer/) · [CLI リファレンス](../cli-reference/)
