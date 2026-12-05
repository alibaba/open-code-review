---
title: Command（Claude Code Plugin）
sidebar:
  order: 2
---

付属のコマンドをインストールすると、[Claude Code](https://docs.anthropic.com/en/docs/claude-code)
から OCR で差分をレビューできます。コマンドは OCR の指摘を検証し、安全で採用する価値のある修正をデフォルトで適用します。

## リポジトリに含まれるもの

リポジトリには
[`plugins/open-code-review/claude-code/`](https://github.com/alibaba/open-code-review/tree/main/plugins/open-code-review/claude-code)
配下に Claude Code plugin が用意されています。コマンドの prompt 本体は
[`plugins/open-code-review/claude-code/commands/review.md`](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/claude-code/commands/review.md)
にあり、以下で述べるワークフローの正式な拠り所です。

## インストール

### 方法 1：plugin marketplace（推奨）

**Claude Code 内で**次の 2 つのコマンドを実行します。

```bash
/plugin marketplace add alibaba/open-code-review
/plugin install open-code-review@open-code-review
```

これにより `/open-code-review:review` slash コマンドが登録され、`/plugin` を通じて更新可能な状態が保たれます。

### 方法 2：コマンドファイルを直接コピー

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

### コマンドをサポートするその他の agent

コマンドファイルは単一の frontmatter フィールドを持つ純粋な markdown です——Claude Code 固有の内容は一切含まれていません。あなたの agent が同様の **command** 規約（ディレクトリから呼び出し可能なコマンドとしてロードされる markdown prompt）をサポートしている場合、上記のファイルコピー方法がインストール経路になります。`open-code-review.md` を agent がコマンドを読み込むディレクトリに配置し、agent のコマンド呼び出し方法に従って呼び出してください。prompt 本文は agent に依存しません——モデルに対して、どの `ocr` 引数を選び、出力をどのように分類するかを伝えるだけです。

> **ヒント：** LLM を自分で設定したくない場合は、[委任モード](../delegate/)をお試しください——ホスト agent（Claude Code）がモデルを提供するため、別途 LLM を設定する必要がありません。

## 使い方

Claude Code でコマンドを名前で呼び出します。plugin marketplace 経由でインストールした場合は `/open-code-review:review` を、ファイルを直接コピーした場合は `/open-code-review` を使います。

```
/open-code-review:review
/open-code-review:review review this PR against main
/open-code-review:review focus on race conditions in commit abc123
```

prompt はあなたのリクエストを解析し、正しい `ocr review` 引数を選択します。引数なし → 作業領域モード（staged + unstaged + untracked）、commit の言及 → `--commit`、ブランチ区間の言及 →
`--from` / `--to`。OCR の引数を直接透過的に渡すこともできます
（例：`/open-code-review:review --commit abc123` や `--from main --to feature`）。

## コマンドが行うこと

1. **レビューの実行。** リクエストに応じた引数で `ocr review --audience agent --format json`
   を実行します。要件の背景は `--background` で指定できます。`--format` を明示した場合は
   その出力形式を使います。待ち時間は OCR のタイムアウト設定、レビューの強度、バッチ数に応じて確保します。
2. **指摘の検証と報告。** レビュー対象のコードに照らして OCR のすべての指摘を検証し、
   元の重要度（`critical`、`high`、`medium`、`low`）を維持します。指摘を
   **Reproduced（再現済み）** と **Uncertain（未確定）** に分け、何が不明かを示します。
   証拠によって否定できる指摘は省きます。指摘がない場合も、レビューのカバレッジと
   未確認の範囲を報告します。
   コミットまたは範囲レビューで `--analysis` を指定すると、分析の Markdown を
   別に表示し、分析の実行状態とモデルが示した完了度を区別して報告します。
3. **修正。** 確認できた指摘に対する修正のうち、安全で具体的かつ採用する価値があり、
   作業ツリーの該当コードがレビュー時と一致し、既存の編集を保持できるものを
   デフォルトで適用します。「レビューのみ」や「ファイルを変更しないで」と依頼すれば、
   ファイルは編集されません。

コマンドのデフォルト動作を変えるには、ローカルの prompt を編集してください。
Claude Code は呼び出しのたびにファイルを読み直します。

## 関連項目

- 修正前に許可を求めるワークフローには [Agent Skill](../agent-skill/) を使います。
