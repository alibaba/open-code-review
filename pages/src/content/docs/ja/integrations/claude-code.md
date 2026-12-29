---
title: Claude Code
---

パッケージ化されたコマンドをインストールすることで、OCR を [Claude Code](https://docs.anthropic.com/en/docs/claude-code)
内でエンドツーエンドに実行できます——diff をレビューし、発見を分類し、採用すべき修正を自動的に適用します。

## インストール {#install}

**Claude Code 内で**次の 2 つのコマンドを実行します。

```bash
/plugin marketplace add alibaba/open-code-review
/plugin install open-code-review@open-code-review
```

これにより `/open-code-review:review` slash コマンドが登録され、`/plugin` を通じて更新可能な状態が保たれます。

## レビューを実行 {#usage}

`/open-code-review:review` → [モデル設定](../configuration/)

`/open-code-review:delegate-review` → [デリゲーションモード](../integrations/delegate/)

```
/open-code-review:review
/open-code-review:review review this PR against main
/open-code-review:review focus on race conditions in commit abc123
```

<details>
<summary>コマンドが行うこと</summary>

コマンドの prompt はとても短く、3 ステップです。

1. **レビューの実行。** あなたのリクエストから推論した引数を用いて `ocr review --audience agent`
   を呼び出します（要件コンテキストが記述されている場合はオプションの `--background` を追加）。出力は 5 分のタイムアウト内で取得されます。
2. **フィルタリングと評価。** 各コメントを **High** / **Medium** / **Low** に分類します。低信頼度（誤検知の疑い、些細な指摘、コンテキスト不足）のコメントは黙って破棄され、その他は表示されます。
3. **修正。** 採用すべき High/Medium 項目に対して修正を自動的に適用します。
   [Agent Skill](../agent-skill/) と異なり、このコマンドは**デフォルトで自動修正します**——「レビューして片付ける」ワークフローには適した選択であり、「diff を見せてほしい」ワークフローには向きません。

コマンドがコードを変更する前に尋ねるようにしたい場合や、分類基準を厳しくしたい場合は、ローカルの prompt コピーを編集してください。Claude Code は呼び出しのたびにコマンドを読み直すため、再起動は不要です。

</details>

<details>
<summary>コマンドファイルを直接コピー</summary>

plugin marketplace をスキップしたい場合は、コマンドファイルを直接 `.claude/commands/` に配置します。これは `/open-code-review`（`:review` サフィックス無し）として登録されます。

**プロジェクトレベル**（リポジトリにコミットし、チームで共有）：

```bash
mkdir -p .claude/commands
curl -o .claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

**ユーザーレベル**（マシン上のすべてのプロジェクトで利用可能）：

```bash
mkdir -p ~/.claude/commands
curl -o ~/.claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

</details>

[FAQ](../faq/)
