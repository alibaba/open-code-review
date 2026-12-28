---
title: 要件に基づくレビュー
---

今回の期待動作は短い説明か要件ファイルで渡します。毎回適用する規約はプロジェクトルールにします。

```bash
ocr review --background "Reject orders with an empty cart."
```

## 変更ごとの要件ファイル

今回の変更に必要な情報を、`docs/requirements/checkout.md` などの簡潔なローカル
Markdown ファイルにまとめます。

```markdown
# Checkout requirements

Scope: src/checkout/**
Review changes against these criteria and cite the requirement ID in findings.

- PAY-1: Reject checkout when the cart is empty.
- PAY-2: Calculate the total on the server; never trust a client-supplied total.
- PAY-3: A repeated idempotency key must not create a second charge.

Out of scope: refunds and subscription billing.
```

OCR の設定が済み、ローカルに `main` がある状態で、リポジトリルートから実行します。

```bash
ocr review --from main --to HEAD --background-file docs/requirements/checkout.md
```

`--background-file` はレビュー全体にコンテキストを渡します。相対パスの基準は
**リポジトリルート**で、サブディレクトリから実行しても変わりません。絶対パスも
使用できます。`--background` も指定した場合はファイルが優先され、インラインの
テキストは無視されます。内容は簡潔にしてください。サニタイズ後の文字数が
2,000 を超えると警告され、8,000 を超えると拒否されます。入力ファイルは 1 MiB 以下で、
サニタイズ後も空でない必要があります。

## 社内ナレッジベースの要件

社内ナレッジベースを使う場合は、関連する要件、制約、受け入れ基準を簡潔なローカル
Markdown に書き出し、`--background-file` で渡します。background 本文にファイル名や
リモートリンクを書くだけでは、その文書やリンク先は自動的に読み込まれません。
基準そのものを含め、指摘内容を仕様やテストと照合してください。

## 現在の制限

要件ファイルは今回の実行のみ有効です。同じディレクトリの次の変更には自動で添付されません。

## 関連項目

- [CLI リファレンス](../cli-reference/): `ocr review --background-file` とその他のレビューフラグ。
- [レビュールール](../review-rules/): ルールの階層、パス別ルール、ルールの解決。
