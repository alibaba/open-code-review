---
title: コードレビュー
---

変更点には `ocr review`、差分がなくてもファイル全体を調べるには `ocr scan` を使います。 [ファイルスキャン](../scan/)

## ローカルの変更をレビュー {#workspace}

モデルを呼び出さずに対象ファイルと除外理由を確認できます。

```bash
ocr review --preview
```

ステージ済みと未ステージの変更、Git に無視されていない未追跡ファイルが対象です。ファイルが見当たらない場合はルールを変更する前に除外理由を確認します。

ネイティブレビューの前にモデルを設定します。選択した変更と関連コードはそのプロバイダーに送信されます。 [モデル設定](../configuration/)

```bash
ocr review
```

## ブランチをレビュー {#branch}

```bash
ocr review --from main --to HEAD
```

`main` から分岐後のコミットが対象です。未コミットの変更は含みません。`main` は実際のベースブランチに置き換えます。

## 単一コミットをレビュー {#commit}

```bash
ocr review --commit HEAD
```

以前の変更には `HEAD` の代わりにコミットハッシュを指定します。

## 変更の影響を分析 {#analysis}

通常のレビューでは不具合を探します。`--analysis` を付けると、レビューと並行して**動作がどう変わるか、誰に影響するか、マージ前に何を確認すべきか**を分析します。

例えば、空のカートで決済したときの応答を `200` から `400` に変える PR を考えます。仕様どおりの変更でも、旧版のクライアントがエラーを正しく処理できるか確認しておきたいところです。

PR のブランチで次のコマンドを実行し、マージ先の `main` と比較します。

```bash
ocr review --from main --analysis
```

ローカルの変更（`ocr review --analysis`）や単一コミット（`ocr review --commit HEAD --analysis`）も分析できます。

`ocr viewer` でセッションを開きます。**Review** には指摘、**Analysis** には影響のレポートが表示されます。引用番号を選ぶと根拠を確認できます。

> 分析には追加のトークンを消費し、`--preview`、`--resume`、`--format sarif` とは併用できません。レビューに成功しても分析が完了していない場合があるため、**Analysis** の状態も確認してください。

## 背景情報を渡す {#context}

今回の期待動作は短い説明か要件ファイルで渡します。毎回適用する規約はプロジェクトルールにします。

```bash
ocr review --background "Reject orders with an empty cart."
```

```bash
ocr review --background-file requirements.md
```

[要件に基づくレビュー](../reviewing-requirements/) · [レビュールール](../review-rules/)

## 速度と深さを調整 {#effort}

素早い確認には `low`、通常は `medium`（既定値）、重要な変更には `high` を使います。回数を増やすと時間とトークン消費が増える場合があります。

```bash
ocr review --effort low
```

## 結果の読み方 {#results}

まずファイル数と警告を確認します。コメントがなくても全ファイルを確認したとは限りません。スキップ時は対象をプレビューし、一部完了の場合は未確認のファイルを調べてください。

パスと行番号で提案を実際のコードと照合します。セッションで結果を比較し、修正済みの印を付けられます。 [セッションビューア](../viewer/)

## 中断した処理を再開 {#resume}

セッション ID を確認し、同じ範囲を指定します。入力が変わった場合は新たに実行します。

```bash
ocr session list
ocr review --resume <session-id>
```

[CLI リファレンス](../cli-reference/) · [FAQ](../faq/)
