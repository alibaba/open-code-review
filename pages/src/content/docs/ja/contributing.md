---
title: 貢献する
---

小さな変更から始め、ローカルで確認してから `main` にプルリクエストを送ります。詳しい規約は [CONTRIBUTING.md](https://github.com/alibaba/open-code-review/blob/main/docs/i18n/CONTRIBUTING.ja-JP.md) を参照してください。

## 参加方法 {#ways-to-contribute}

| 目的 | 参照先 |
|---|---|
| 再現手順を添えて不具合を報告する | [Issues](https://github.com/alibaba/open-code-review/issues/new/choose) |
| 実装前に機能を提案する | [Discussions](https://github.com/alibaba/open-code-review/discussions/categories/ideas) |
| 初めての課題を探す | [good first issue](https://github.com/alibaba/open-code-review/labels/good%20first%20issue) |
| レビューの流れを追う | [アーキテクチャ](../architecture/) · [組み込みツール](../tools/) |
| 組み込みルールのパターンを追加する | [system_rules.json](https://github.com/alibaba/open-code-review/blob/main/internal/config/rules/system_rules.json) · [rule_docs](https://github.com/alibaba/open-code-review/tree/main/internal/config/rules/rule_docs) |
| 組み込みツールを実装する | [tools.json](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json) · [Go](https://github.com/alibaba/open-code-review/tree/main/internal/tool) · [タスクテンプレート](https://github.com/alibaba/open-code-review/tree/main/internal/config/template) |

## ローカル開発 {#local-development}

[Go 1.26.10 以上](https://go.dev/dl/)、Git、Make をインストールし、[リポジトリをフォーク](https://github.com/alibaba/open-code-review/fork)します。`YOUR_USERNAME` は GitHub のユーザー名に置き換えてください。

```bash
git clone https://github.com/YOUR_USERNAME/open-code-review.git
cd open-code-review
git remote add upstream https://github.com/alibaba/open-code-review.git
git switch -c docs/clarify-setup
make build
./dist/opencodereview review --commit HEAD --preview
```

プレビューではモデルを呼び出さずに、直近のコミットのレビュー対象を確認できます。Windows では `dist\opencodereview.exe` を使います。

| コマンド | 用途 |
|---|---|
| `make build` | CLI を `dist/` にビルド |
| `make check` | 整形と静的チェック |
| `make test` | データ競合を検出しながら Go テストを実行 |
| `make coverage` | カバレッジが 90% 以上か確認 |

サイトの開発には `pages/` で `npm install`、`npm run dev` の順に実行します。VS Code と IntelliJ IDEA のプラグインは `extensions/` にあります。

## ドキュメントの執筆 {#writing-guides}

- 読者の目的、実行できる例、期待する結果を最初に示します。
- 現在の OCR の使い方を説明します。互換性のない変更や移行手順はリリースノートにまとめ、現在の操作やデータの安全性に関わる場合のみ本文でも注意を促します。
- `pages/src/content/docs/` の全言語版と参照元のリンクを更新し、`pages/` で `npm test` を実行してリンク切れを確認します。

## AI を利用した開発 {#ai-assisted-development}

- **最初の Issue または PR で AI の利用を明示**し、ツールとモデル名を記載します。コミットに AI をクレジットしないでください。
- 各行を理解し、レビュー依頼前に生成されたコードと文章をすべて自分で確認します。AI に修正を繰り返させないでください。
- メンテナーへの回答は自分で考え、AI の利用は翻訳や推敲に限ります。

この要件を満たせない場合は Issue または PR を閉じてください。

## PR の提出 {#pull-request}

1. 大きな変更は先に Issue で相談します。PR は一つの目的に絞り、挙動を変えたらテストと文書も更新します。
2. 改行は LF に統一します。新規ソースに `make license-add` で SPDX ヘッダーを付け、`make check`、`make test`、`make build` を実行します。
3. コミットと PR タイトルは `docs(cli): clarify setup` のように Conventional Commits 形式で簡潔に書きます。CI を省略する指示は禁止です。
4. フォークにプッシュし、PR テンプレートに記入して CI を確認します。初回はボットの案内から Alibaba Open Source CLA に署名します。
