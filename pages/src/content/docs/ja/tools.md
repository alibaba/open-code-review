---
title: 組み込みツール
---

Review と Scan のエージェントがメインループで使うツールです。Plan ではツールを呼び出せません。Review の計画用プロンプトには説明だけが含まれます。

## ツール一覧 {#tool-overview}

| ツール | 用途 | Review | Scan |
|---|---|:---:|:---:|
| [`file_read`](#fileread) | ファイルの行を読む | ✓ | ✓ |
| [`file_read_diff`](#filereaddiff) | 差分を確認する | ✓ | — |
| [`file_find`](#filefind) | 名前で検索する | ✓ | ✓ |
| [`code_search`](#codesearch) | コードを検索する | ✓ | ✓ |
| [`code_comment`](#codecomment) | 指摘を報告する | ✓ | ✓ |
| [`task_done`](#taskdone) | ループを終了する | ✓ | ✓ |

`--analysis` は別のタスクを実行し、`context_read` で取得済みの根拠を読み、`submit_analysis` で影響レポートを提出します。

[ツール定義](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json) · [MCP サーバー](../mcp/)

## `file_read`

ファイルを行番号付きで読みます。ディレクトリは指定できません。結果が切り詰められると `IS_TRUNCATED` が立ちます。500 行または 256 KiB の上限に達した場合は、`LINE_RANGE` の最終行の次から読み続けます。1 行は最大 2,048 バイトで、行範囲を絞ってもその行の省略部分は取得できません。

| 引数 | 型 | 既定値 | 説明 |
|---|---|---|---|
| `file_path` | string | 必須 | リポジトリルートからの相対パス。 |
| `start_line` | integer | `1` | 開始行（1 始まり）。 |
| `end_line` | integer | EOF | 終了行を含む。 |
| `side` | string | `new` | [Review のみ](#comparison-sides)。`new` または `old`。 |

<details>
<summary>呼び出し例: file_read</summary>

```json
{
  "name": "file_read",
  "input": {"file_path": "src/cart.go", "start_line": 10, "end_line": 12}
}
```

```text
File: src/cart.go (Total lines: 24)
IS_TRUNCATED: false
LINE_RANGE: 10-12
10|func first(items []Item) Item {
11|    return items[0]
12|}
```

</details>

## `file_read_diff`

同じ変更に含まれるファイルの差分を読みます。取得できた差分の後に見つからないパスを示します。各行は差分記号と本文 2,048 バイトまでなので、末尾の変更が隠れることがあります。

| 引数 | 型 | 既定値 | 説明 |
|---|---|---|---|
| `path_array` | string[] | 必須 | 変更パスを一つ以上。 |

<details>
<summary>呼び出し例: file_read_diff</summary>

```json
{
  "name": "file_read_diff",
  "input": {"path_array": ["src/cart.go", "src/cart_test.go"]}
}
```

</details>

## `file_find`

ファイル名に一致がなければリポジトリ相対パス全体を検索し、最大 100 件を返します。

| 引数 | 型 | 既定値 | 説明 |
|---|---|---|---|
| `query_name` | string | 必須 | 部分文字列。glob は不可。 |
| `case_sensitive` | boolean | `false` | 大文字と小文字を区別する。 |
| `side` | string | `new` | [Review のみ](#comparison-sides)。`new` または `old`。 |

<details>
<summary>呼び出し例: file_find</summary>

```json
{
  "name": "file_find",
  "input": {"query_name": "src/cart"}
}
```

</details>

## `code_search`

`git grep` でファイル内容を検索します。全ファイル合計で最大 100 行、各行の抜粋は 512 バイトまでです。続きは `file_patterns` を絞って検索してください。

| 引数 | 型 | 既定値 | 説明 |
|---|---|---|---|
| `search_text` | string | 必須 | 空白のみは不可。リテラルは 1 行、UTF-8 で最大 256 バイト。 |
| `file_patterns` | string[] | 全ファイル | Git pathspec |
| `case_sensitive` | boolean | `false` | 大文字と小文字を区別する。 |
| `use_perl_regexp` | boolean | `false` | リテラルの代わりに PCRE を使用。 |
| `side` | string | `new` | [Review のみ](#comparison-sides)。`new` または `old`。 |

<details>
<summary>呼び出し例: code_search · Git pathspec</summary>

```json
{
  "name": "code_search",
  "input": {
    "search_text": "first(",
    "file_patterns": ["*.go", ":(exclude)vendor/"]
  }
}
```

| 目的                      | `file_patterns`                                                    |
| ------------------------- | ------------------------------------------------------------------ |
| 単一ファイル              | `["src/main.go"]`                                                  |
| すべての Go ファイル      | `["*.go"]`                                                         |
| テストを除くすべての Go   | `["*.go", ":(exclude)*_test.go"]`                                  |
| 単一のディレクトリのみ    | `["src/api/"]`                                                     |
| 複数の種類、vendor を除外 | `["*.go", "*.ts", ":(exclude)vendor/", ":(exclude)node_modules/"]` |

</details>

## `code_comment`

`comments` に指摘を一つ以上、オブジェクトの配列で送信します。以下は各指摘の項目です。参考として読んだだけのファイルはレビュー対象に加わりません。

| 引数 | 型 | 既定値 | 説明 |
|---|---|---|---|
| `path` | string | 必須 | このグループの対象ファイル。 |
| `content` | string | 必須 | 発生条件と影響。 |
| `existing_code` | string | 必須 | コメントの位置を示すコードをそのままコピーします。Review では差分の連続した追加行のみ、Scan ではスキャン対象のファイルの行を使います。 |
| `category` | string | 必須 | `bug`, `security`, `performance`, `maintainability`, `test`, `style`, `documentation`, `other` |
| `severity` | string | 必須 | `critical`, `high`, `medium`, `low` |
| `suggestion_code` | string | — | 任意の置換案。自動適用なし。 |

<details>
<summary>呼び出し例: code_comment</summary>

```json
{
  "name": "code_comment",
  "input": {
    "comments": [
      {
        "path": "src/cart.go",
        "content": "An empty cart causes an index-out-of-range panic.",
        "existing_code": "return items[0]",
        "category": "bug",
        "severity": "high"
      }
    ]
  }
}
```

</details>

## `task_done`

現在のツールループを終了します。レビュー全体は終了しません。

| 引数 | 型 | 既定値 | 説明 |
|---|---|---|---|
| `state` | string | 必須 | 完了時は `DONE`、完了できない場合は `FAILED`。 |

<details>
<summary>呼び出し例: task_done</summary>

```json
{"name": "task_done", "input": {"state": "DONE"}}
```

</details>

## 比較する側 {#comparison-sides}

`file_read`、`file_find`、`code_search` は差分と同じ[固定バージョン](../architecture/#review-inputs)を使います。`side` は Review のみで指定でき、Scan ではエラーになります。

| `side` | バージョン | 用途 |
|---|---|---|
| `new` | 変更後（既定） | 新しいパスと行番号 |
| `old` | 変更前 | 削除ファイルと改名前のパス |

## 実行とエラー {#execution}

ファイルが見つからなくても反対側は検索しません。パスや引数のエラーはモデルに返され、修正して再試行できます。検索結果が空でもエラーではありません。`code_comment` は指摘を[検証](../architecture/#findings)に回すため、成功しても最終結果に残るとは限りません。

## OCR の拡張 {#extending-ocr}

組み込みツールは OCR に同梱されています。実行時の無効化や変更、同名の MCP ツールによる置き換えはできません。

| 目的 | 方法 |
|---|---|
| プロジェクトのレビュー基準を設定する | [レビュールール](../review-rules/) |
| 今回のレビューに背景情報を追加する | `--background`（`ocr review` では `--background-file` も使用可能） |
| ナレッジベースや外部システムに接続する | [MCP サーバー](../mcp/) · 単一コミットまたは範囲のレビューのみ |
| 組み込みツールを追加・変更する | [貢献する](../contributing/) · ソースを変更し、再ビルドしてテストとベンチマークを実行します。 |
