---
title: ツール
sidebar:
  order: 9
---

OCR には、レビュー中に LLM が呼び出すための **6 つのツール**が組み込まれています。本ページでは、各ツールの用途、入力
schema、および入出力の例を記載します。基本となる機械可読の定義は
[`internal/config/toolsconfig/tools.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json)
にあります。

## 各フェーズでのツールの利用可否 {#tool-availability-per-phase}

タスクテンプレートは共有定義から名前でツールを選択します。`task_template.json` の
`MAIN_TASK.tools` はモデルに送る呼び出し可能なツールの順序付きリストです。
`PLAN_TASK.tool_references` は計画 prompt に参考テキストとしてのみ展開されます。
計画は呼び出し可能なツールを持たない単一リクエストのままで、どちらのフィールドも定義を変更しません。

`scan_template.json` は main task のツールを独立して選択し、全ファイルスキャンには diff がないため
`file_read_diff` を含めません。省略または空のリストはツールを選択せず、カタログ全体を有効にはしません。
重複する名前は最初の出現順で一度だけ含まれます。未知の参照、重複するカタログ項目、無効な定義は
タスクの初期化時にエラーになります。

次の表の Plan 列は、`--plan` でレビューの計画を有効にした場合のみ適用されます。

| ツール           | Plan | Main | 用途                                                             |
| ---------------- | ---- | ---- | ---------------------------------------------------------------- |
| `task_done`      | ✗    | ✓    | 「完了しました」を示す——ループを終了します。                     |
| `code_comment`   | ✗    | ✓    | 行範囲 + 提案を伴うレビューコメントを 1 件発行します。           |
| `file_read`      | ✓    | ✓    | 選択した比較側にあるファイルの一部を読み取ります。             |
| `file_read_diff` | ✓    | ✓    | 別のファイルの diff を読み取り、ファイル横断の懸念を確認します。 |
| `file_find`      | ✓    | ✓    | ファイル名のキーワードでファイルを特定します。                   |
| `code_search`    | ✓    | ✓    | リポジトリ全体の grep（リテラルまたは正規表現）。                |

`task_done` と `code_comment` は plan フェーズでは意図的に**利用できません**：plan は読み取り専用です。

> **コンテキストツールは読み取り専用のコンテキストであり、コメント対象ではありません。** `main_task` prompt は、
> *他の*ファイル内の発見についてコメントすることを明確に禁止しています。`file_read`、`file_read_diff`、`file_find`、
> `code_search` が存在するのは、モデルが現在のファイルの diff をよりよく理解するためであり——そのコンテキストを収集する際に
> 見つかったいかなる問題も、設計上無視されます。ファイル横断の懸念は、**現在のファイルの diff** で観測可能な場合にのみ
> コメントとして現れます。

組み込みツールの定義は OCR とともに配布され、実行時には上書きできません。
プロジェクトの指針には[レビュールール](../review-rules/)、外部の業務コンテキストには
[MCP](../mcp/) を使用してください。カスタムツールファイルを使用していた場合は
[移行ガイド](#customizing-tools)を参照してください。

## 比較する側 {#comparison-sides}

workspace、commit、range レビューでは、`file_read`、`code_search`、`file_find`
に任意の `side` パラメーターが追加されます。省略するか `"new"` を指定すると、
既定の動作と出力形式を維持します。`"old"` を指定すると、同じ比較の旧側で
ファイルの読み取り、検索、列挙ができます。

```json
{"file_path": "src/foo.go", "start_line": 10, "end_line": 80, "side": "old"}
{"search_text": "OldAPI", "file_patterns": ["src/"], "side": "old"}
{"query_name": "foo.go", "side": "old"}
```

| レビュー入力 | 新側 | 旧側 |
| --- | --- | --- |
| `--from BASE --to HEAD` | 固定された head コミット | 固定した両端の merge-base。対象ブランチの最新コミットではない |
| `--commit COMMIT` | 固定されたコミット | 最初の親コミット。マージコミットも同様 |
| ルートコミット | 固定されたコミット | 空のツリー |
| ワークスペースのレビュー | ワークスペースのスナップショット | 初期化時に固定した HEAD。親コミットではない |
| 最初のコミット前のワークスペース | ワークスペースのスナップショット | 空のツリー |

どのレビューでも、diff とソース参照ツールには同じ固定済みの比較端点が使われます。パスと行番号は
選択した側に属します。名前を変更したファイルは旧側では旧パスを指定してください。
ツールは名前を自動変換せず、別バージョンへフォールバックもしません。削除済みの
ファイルも旧側から読み取れます。ルートコミットの旧側にはファイルがありません。
読み取りはファイルが存在しないことを報告し、検索と列挙は空の結果を返します。
Git オブジェクトが利用できない場合や Git 操作の失敗はエラーであり、空のツリーとは扱いません。
浅いクローンの境界にあるコミットをレビューするには、親オブジェクトがローカルに
存在していても、先に必要な履歴を取得してください。これにより Git diff と旧側の
ツールが同じ比較基準を使用します。
`ocr review --preview` と `ocr delegate preview` で `--commit` を指定する場合も同様です。

ワークスペースレビューでは、開始時の HEAD（初回コミット前は空のツリー）を旧側に固定し、Git に無視されていない未追跡ファイルも含めて新側を一度だけ取得します。その後ファイルを編集しても、パッチ、ツールが読み取る内容、コメントの行番号は変わりません。ファイルのロックや監視は不要です。取得に失敗するとレビューは開始しません。外部 MCP ツールは読み取り元を固定できないため起動しません。HEAD の親は不要なので、HEAD が読める浅いクローンでも利用できます。

サイズ超過で除外された新規ファイルについて、新側の `file_read` と `file_read_diff` は未取得であることを通知します。後でファイルが小さくなっても `file_find` や `code_search` の結果には現れません。

preview と実際のレビューは同じ比較ロジックを使用します。ステージ後に編集した場合は
作業ツリーの内容を比較し、diff が空でもステージ済みの差分へフォールバックしません。
最初のコミット前も空のツリーと作業ツリーを比較し、古いステージ済みの内容をレビュー
しません。これは以前の staged フォールバックの修正です。他の Git エラーは引き続き失敗として扱います。ワークスペースの再開は、HEAD とレビュー入力が変わらない間だけ完了済みチェックポイントを再利用します。選択した diff（追跡ファイルの削除・復元を含む）が親実行と完全に一致する必要があり、完了済みファイルは再利用、未完了ファイルは再試行します。実質的な変更を加えた後の増分再利用には対応していません。比較対象は正規化された選択 diff のため、未追跡ファイルの末尾改行の追加・削除や LF/CRLF の行末変更だけなら再開でき、実質的な内容変更は拒否されます。

旧側の結果は `SIDE: old` と `REVISION: <commit-sha>` で始まります。空のツリーでは
`SOURCE: empty-tree` を使用します。旧側のエラーも参照元を示します。既存の行数と
一致件数の制限は両側に適用されます。受け付ける値は文字列 `"new"` と `"old"` のみで、
null、空文字列、任意の Git ref は無効です。

スキャンは既存の定義、prompt、既定の出力形式を維持し、`side` が指定されると拒否します。
ワークスペースのレビューは既定の出力形式を維持し、任意の比較側パラメーターを追加します。共有の `tools.json`
カタログは current-only 定義のソースであり、`side` を宣言しません。比較レビューでは
初期化時に `WithComparisonSides` でカタログから呼び出し用の定義と計画用の参照を派生し、
基本定義を変更せずに `side` の追加と説明の更新を行います。ワークスペースでは
`WithSnapshotSides` を使い、旧側が固定した基準、新側がスナップショットであることを呼び出し用と計画用の定義に明示します。

commit または range レビューの再開時には現在の組み込みツールを使用し、選択された
patch が変わっていなくても、解決済みの新旧端点が元と一致する必要があります。
どちらのツリーでも、他の箇所のコンテキストが以前のレビューに影響した可能性があるためです。
異なる ref 名でも同じ端点に解決されれば再開できます。いずれかの端点が変わった場合や、
旧セッションに比較を検証するための端点情報が不足している場合は、新しいレビューを
開始してください。完了済みファイルの結果は再利用し、未完了のファイルは現在のツールで
レビューします。すべてのファイルを現在の機能で再確認するには、新しいレビューを開始してください。ワークスペースレビューも同じチェックポイント再利用規則に従いますが、識別子はコミット端点ではなく HEAD とレビュー入力です。追跡ファイルの削除・復元を含む入力の変化は新しいレビューを必要とします。

## `task_done` {#taskdone}

main ループを終了します。

```json
{
  "name": "task_done",
  "input": { "state": "DONE" }
}
```

| フィールド | 必須 | 意味                                                                                                                                             |
| ---------- | ---- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| `state`    | はい | `DONE`（デフォルト）または `FAILED`。`FAILED` は「利用可能なツールでは本当に完了できない」ことを示します——ほとんど常に正しい選択ではありません。 |

agent は `task_done` を受け取ると、LLM の呼び出しを停止し、累積した `code_comment`
呼び出しの処理を開始します。`task_done` は（結果がセッションログに記録される前に）即座に返されるため、`state` の値は受理されますが
**永続化されず**——終了コードにも影響しません。

## `code_comment` {#codecomment}

1 件または複数のレビューコメントを発行します。各コメントはコードスニペット（`existing_code`）にアンカーされ、
OCR が行番号を自動計算できるようにします。

### Schema {#code-comment-schema}

```json
{
  "name": "code_comment",
  "input": {
    "path": "string — optional, override the file path for this comment",
    "comments": [
      {
        "content": "string — the comment in the configured language",
        "existing_code": "string — snippet from the diff to anchor on",
        "suggestion_code": "string — optional fix snippet",
        "thinking": "string — optional, the model's reasoning for this comment"
      }
    ]
  }
}
```

`comments` は配列なので、モデルは 1 回のツール呼び出しで複数のコメントを発行できます。`content` と
`existing_code` は必須です。`suggestion_code` は任意ですが、提供が推奨されます。`path` はトップレベルの任意の上書きで——
省略すると、agent は現在レビュー中のファイルを注入します。モデルが省略しても agent が自動的に `path` を注入するため、
モデルが明示的に設定する必要はほとんどありません。`thinking`（コメントごと）はモデルの推論を捕捉し、コメントに保持されます。
OCR はモデルが現在のターンで出力した推論内容で自動的に補完します（推論内容がない場合は空のまま）。JSON 出力に含めます（ターミナル出力には表示されません）。

> **`thinking` はランタイム専用フィールドです。** OCR はこれを解析して保存しますが、モデルに渡す
> `code_comment` schema には意図的に**含めていません**（`tools.json` には `content`、
> `existing_code`、`suggestion_code` のみがあります）。より高性能なモデルが依然として `thinking` ブロックを発行した場合も
> 永続化されます。ほとんどのモデルは発行しませんが、問題ありません。

### アンカーアルゴリズム {#anchoring-algorithm}

OCR は**動的なスライディングウィンドウ**を使って diff 内で `existing_code` テキストを検索します。マッチは順に試行されます：

1. **hunk の新側**——連続する **context + added** 行（deleted のみでも unchanged のみでもない）の一群で、
   新ファイルの行番号を得ます。失敗した場合、OCR は **hunk の旧側**——context +
   deleted 行——を再試行し、旧ファイルの行番号を得ます。
2. **ファイル全体の新規スキャン**——hunk マッチがない場合、OCR は変更後のファイル全体を 1 行ずつスキャンして連続マッチを探します
   （`resolveFromFileContent`）。
3. **再位置特定タスク**——より複雑な diff でテキストマッチが依然として失敗した場合、OCR は
   `RE_LOCATION_TASK` prompt を実行し、モデルにスニペットの再アンカーを依頼します。

マッチは**空白に対して非依存**です：比較前に行を trim し、diff の `+`/`-` マーカーを取り除くため、インデントが
正確に一致する必要はありません。最後の手段として、コメントは `start_line=0` で配信され、ユーザーに「問題は本物だが自分で位置を特定してほしい」と伝えます。

### 例 {#example}

```json
{
  "comments": [
    {
      "content": "`tx.Rollback()` is never deferred — early returns leak the transaction.",
      "existing_code": "tx, err := db.Begin()\nif err != nil {\n    return err\n}",
      "suggestion_code": "tx, err := db.Begin()\nif err != nil {\n    return err\n}\ndefer tx.Rollback()"
    }
  ]
}
```

## `file_read` {#fileread}

既定ではファイルの**変更後**の形式で一定範囲の行を読み取ります。
workspace、commit、range レビューでは、任意で[比較する側](#comparison-sides)も指定できます。

`file_read` が読み取るのはファイルだけです。空のファイルは 0 行として正常に読み取れます。ディレクトリはすべてのモードでエラーとなり、Git リビジョンからもディレクトリの一覧は返しません。パスが存在しない場合は、確認した作業ツリーまたはリビジョンがエラーに示されます。削除前のファイルの内容は `side: "old"` で読み取れます。対象を確認できない場合は、ファイルが存在しないと判断せず、実際のエラーを返します。

### Schema {#file-read-schema}

```json
{
  "name": "file_read",
  "input": {
    "file_path": "src/foo.go",
    "start_line": 10,
    "end_line": 80
  }
}
```

| フィールド   | 必須   | デフォルト   | 説明                             |
| ------------ | ------ | ------------ | -------------------------------- |
| `file_path`  | はい   | —            | リポジトリルートからの相対パス。 |
| `start_line` | いいえ | `1`          | 1 始まりのインデックス。         |
| `end_line`   | いいえ | ファイル末尾 | 端点を含む。                     |

### 出力 {#file-read-output}

```
File: src/foo.go (Total lines: 220)
IS_TRUNCATED: false
LINE_RANGE: 10-80
10|package foo
11|
12|import (
13|    "fmt"
…
```

各行の内容には、1 始まりの行番号と `|` 区切り文字が前置され、モデルが後続の `code_comment` 呼び出しで
行番号を正確に参照できるようにします。

### 制限 {#file-read-limits}

- **1 回の呼び出しで最大 500 行。** より大きな範囲は切り詰められ、`IS_TRUNCATED: true` が設定され、
  `Note: Results truncated to 500 lines. Please narrow your line range.` が追記されます。
- **結果にはバイト上限があります。** 2,048 バイトを超える行は UTF-8 の文字境界で切り詰められ、
  `[line truncated, N more bytes omitted]` と印が付きます。本文が 256 KiB に達すると描画も停止し、
  `Note: Output truncated at 262144 bytes. …` が追記されます。いずれも `IS_TRUNCATED: true`
  が設定されるため、ミニファイされた単一行ファイルが数 MB を会話に流し込むことはありません。
- 既定ではファイルの**変更後バージョン**を読み取ります。commit および range レビューでは、
  `side: "old"` で旧側の完全な内容を読み取れます。変更箇所を見るには `file_read_diff` を使用します。

モデルが周辺のコンテキストを必要とする場合（diff 内でしか見えない関数についてコメントする際など）、diff の
hunk ヘッダー `@@ -x,y +m,n @@` から範囲を計算すべきです——通常は `m-50` から `m+n+50` まで。

## `file_read_diff` {#filereaddiff}

同一の変更セット内の 1 つまたは複数の*他の*ファイルの diff を読み取ります——コメントが関連ファイルの
更新有無に依存する場合に有用です。

### Schema {#file-read-diff-schema}

```json
{
  "name": "file_read_diff",
  "input": {
    "path_array": ["src/api/handler.go", "src/db/queries.go"]
  }
}
```

### 出力 {#file-read-diff-output}

```
==== FILE: src/api/handler.go ====
--- a/src/api/handler.go
+++ b/src/api/handler.go
@@ -10,1 +10,2 @@
- old line
+ new line 1
+ new line 2

==== FILE: src/db/queries.go ====
@@ -5,1 +5,1 @@
- query := "SELECT *"
+ query := "SELECT id"
```

変更セットに含まれていないパスは静かに捨てられるわけではありません。
`Error: diff not found for: <path>` の中で名前が挙げられ、見つかったパスの diff は
そのエラーより先に返されます。他のファイルの diff がある実行では、メッセージはそれらを
列挙し（`Diffs exist for: ...`）、スペルミスのパスを修正できるようにします。diff が
まったくない実行では、代わりに `file_read` を使うよう案内します。空の `path_array` は
`Error: no files found` を返します。

## `file_find` {#filefind}

リポジトリ相対パスまたはファイル名のキーワード（部分文字列マッチ）でリポジトリ内のファイルを検索します。

### Schema {#file-find-schema}

```json
{
  "name": "file_find",
  "input": {
    "query_name": "UserService",
    "case_sensitive": false
  }
}
```

| フィールド       | 必須   | デフォルト | 説明                                                                                                                      |
| ---------------- | ------ | ---------- | ------------------------------------------------------------------------------------------------------------------------- |
| `query_name`     | はい   | —          | 各ファイルの**リポジトリ相対パス**に対して部分文字列マッチを行います（`/` と `\` の両方のパス区切り文字を受け付けます）。 |
| `case_sensitive` | いいえ | `false`    | `true` に設定すると大文字小文字を厳密に区別してマッチします。                                                             |

レビューでは `git ls-tree -r --name-only <ref>` で選択した側のファイルを列挙します。既定ではワークスペースのスナップショットまたは解決済みの対象コミットを使います。拡張子のないファイルは
スキップされますが、`Makefile`、`Dockerfile`、`LICENSE`、`Vagrantfile`、
`Containerfile`、`BUILD`、`WORKSPACE` は例外です。

### 出力 {#file-find-output}

改行区切りのパスのリスト：

```
src/main/java/com/example/UserService.java
src/test/java/com/example/UserServiceTest.java
src/main/java/com/example/internal/UserServiceImpl.java
```

マッチするファイルがない場合（または `query_name` が空の場合）、ツールはリテラル文字列
`// The file was not found` を返します。

### 制限 {#file-find-limits}

最大 **100** 件のマッチを返します。超過分は静かに切り詰められます。モデルがより広範な検索を必要とする場合は、
`code_search` を使用すべきです。

## `code_search` {#codesearch}

リポジトリ全体の全文検索。`git grep` によって駆動されるため、`pathspec` 構文を理解し、
`.gitignore` に従います。

### Schema {#code-search-schema}

```json
{
  "name": "code_search",
  "input": {
    "search_text": "TODO|FIXME",
    "file_patterns": ["*.go", ":(exclude)vendor/"],
    "case_sensitive": false,
    "use_perl_regexp": true
  }
}
```

| フィールド        | 必須   | デフォルト     | 説明                                                             |
| ----------------- | ------ | -------------- | ---------------------------------------------------------------- |
| `search_text`     | はい   | —              | リテラル文字列または PCRE パターン（`use_perl_regexp` を参照）。 |
| `file_patterns`   | いいえ | リポジトリ全体 | pathspec エントリの配列。除外には `:(exclude)pat` を使用します。 |
| `case_sensitive`  | いいえ | `false`        | —                                                                |
| `use_perl_regexp` | いいえ | `false`        | `true` の場合、`search_text` は正規表現として扱われます。        |

### 出力 {#code-search-output}

結果はファイルごとにまとめられます。各グループは `File: <path>` と `Match lines: <n>` で始まり、
一致した行が `line|content` の形式で 1 行ずつ表示されます。長い行の一部だけを表示した場合は、
その旨が一度だけ表示されます。同じ行の別の箇所を確認するには、その箇所に含まれる文字列で検索してください。

```
File: path/to/example.java
Match lines: 2
433|      String name = toolRequest.get().getName();
438|      logToolRequest(newPath, tool, toolRequest.get());

File: path/to/other.java
Match lines: 1
22|      var req = new ToolRequest();
```

検索を実行しても一致するものがない場合は、`No matches found` の次の行に検索モードが表示されます。リテラル検索の場合は、正規表現検索を有効にする方法も示されます。空のツリーなど、検索を実行しなかった場合はモードを表示しません。

### pathspec クイックリファレンス {#pathspec-cookbook}

| 目的                      | `file_patterns`                                                    |
| ------------------------- | ------------------------------------------------------------------ |
| 単一ファイル              | `["src/main.go"]`                                                  |
| すべての Go ファイル      | `["*.go"]`                                                         |
| テストを除くすべての Go   | `["*.go", ":(exclude)*_test.go"]`                                  |
| 単一のディレクトリのみ    | `["src/api/"]`                                                     |
| 複数の種類、vendor を除外 | `["*.go", "*.ts", ":(exclude)vendor/", ":(exclude)node_modules/"]` |

### 制限 {#code-search-limits}

- リテラル検索の `search_text` は 1 行、**UTF-8 で 256 バイトまで**です。改行（CRLF の LF を含む）がある場合や
  上限を超えた場合は、Git を実行する前にエラーになります。複数行を調べるには 1 行ずつ検索してください。PCRE の検索パターンにこの 256 バイトの上限はありません。
- どちらの検索でも、一致した行が **512 バイト以下**なら行全体を返します。長い行を抜粋するとき、`line|` は上限に含めません。
  有効な UTF-8 文字は途中で切らず、片側で余った分を反対側に回すこともありません。
  - リテラル検索：最初の一致を優先し、残りを前後に等分します。奇数なら後ろに 1 バイト多く割り当てます。大文字と小文字を区別しない検索で一致部分自体が 512 バイトを超えた場合は、その先頭だけを返します。
  - 正規表現：最初の一致の開始位置より前を最大 256 バイト、その開始位置から最大 256 バイト表示します。長い一致の末尾は表示されないことがあります。
- 1 回の検索で返すのは **全ファイル合計で最大 100 行**です。さらに一致する行がある場合は出力の先頭に通知が表示されます。
  他の結果を確認するには `file_patterns` で対象を絞ってください。
- 空 / 空白のみの `search_text` は、各行に展開されるのではなく `Error: search_text is blank` を返します。
- 既定では、ワークスペースレビューは**取得済みのスナップショット**を検索し、区間 / commit モードは解決された対象の ref を検索します
  （`FileReader.Ref` が位置引数として `git grep` に渡されます）。

## ツールの実行とエラー {#tool-execution-errors}

ツールは agent ループ内で同期的に実行されますが、2 つの例外があります：

- `code_comment` は **CommentWorkerPool** にディスパッチされ、ループが行の解析 + リフレクションでブロックしないようにします。
- `task_done` はショートサーキットします——即座に返され、いかなる provider も呼び出しません。

ツールがエラーになった場合（ネットワーク障害、引数の形式エラー、ファイル未検出）、結果は通常のツール結果としてモデルに配信され、
テキストは `file "src/missing.go" does not exist in the working tree.` のような形になります。モデルはその後、再試行するか、ファイルを変更するか、
`task_done` を呼ぶかを決定します。

ツール名がレジストリに存在しない場合、OCR はクラッシュせず定数 `tool.NotAvailableMsg` を返し、
そのツールが利用できないことをモデルに伝えます。

## ツールのカスタマイズ制限と移行 {#customizing-tools}

OCR は専用のレビュー Agent を使用します。コアのワークフローと組み込みツールは、
ユーザー定義のレジストリではなく、テストとベンチマークで一体として検証します。

**移行ガイド：** `ocr review` と `ocr scan` の両方から `--tools` を削除しました。
従来の呼び出しは `unknown flag: --tools` で失敗します。スクリプト、CI ジョブ、
shell エイリアスから、このフラグとファイル引数を削除してください。

- プロジェクト固有の指針には[レビュールール](../review-rules/)または `--background`
  を使用します（`review` は `--background-file` もサポートします）。
- 要件やナレッジベースなどの外部業務コンテキストには [MCP サーバー](../mcp/)
  を設定します。MCP に接続するのは単一コミットと範囲のレビューだけです。ワークスペースレビューと `scan` では接続しません。
  MCP は同名の組み込みツールを置き換えられません。
- 組み込みツールの無効化、説明、schema、フェーズ別の公開設定の変更に、実行時の代替手段はありません。
  コアの変更にはソース編集、再ビルド、適切なテストとベンチマーク検証が必要です。

`--max-tools` は引き続きツール呼び出しのラウンド数を制御します。
MCP 設定の `mcp_servers.<name>.tools` は外部ツールを絞り込むもので、削除したフラグとは無関係です。
既存のセッションファイルは読めますが、カスタムツール定義を使用したセッションは再開せず、
新しいレビューを開始してください。

## 関連項目 {#see-also}

- [アーキテクチャ](../architecture/)——agent ループがどのようにツールを駆動するか。
- [レビュールール](../review-rules/)——LLM に何に注目すべきかを伝えます。
- [セッションビューア](../viewer/)——過去のレビューで実際にどのツールがトリガーされたかを確認します。
