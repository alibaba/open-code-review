---
title: FAQ
sidebar:
  order: 14
---

よくあるエラー、想定外の挙動、そして「これは仕様ですか？」という疑問をまとめました。ここに
あなたの問題が見つからない場合は、実行手順と完全な出力を添えて
[GitHub issue](https://github.com/alibaba/open-code-review/issues) を作成してください。

## 設定と起動 {#configuration-startup}

### `no valid LLM endpoint configured` {#no-valid-llm-endpoint-configured}

```
no valid LLM endpoint configured; one of OCR_LLM_URL/OCR_LLM_TOKEN/OCR_LLM_MODEL,
~/.opencodereview/config.json, or ANTHROPIC_BASE_URL/ANTHROPIC_AUTH_TOKEN/
ANTHROPIC_MODEL must be set
```

OCR はエンドポイント解決チェーン全体（[設定](/docs/configuration#reuse-existing-environment-variables)）を
たどりましたが、完全な `(URL, token, model)` の三つ組を見つけられませんでした。次のいずれかを
行ってください。

- `ocr config set llm.url …` / `llm.auth_token …` / `llm.model …` を実行して
  `~/.opencodereview/config.json` を埋める、**または**
- `OCR_LLM_URL` / `OCR_LLM_TOKEN` / `OCR_LLM_MODEL` をエクスポートする、**または**
- すでに Claude Code を使っている場合は、`ANTHROPIC_BASE_URL` / `ANTHROPIC_AUTH_TOKEN` /
  `ANTHROPIC_MODEL` をエクスポートする。

その後 `ocr llm test` で接続性を検証してからレビューを再試行してください。

### `ocr llm test` が誤ったソースを表示する {#ocr-llm-test-shows-the-wrong-source}

OCR は**最後**ではなく**最初**の完全な三つ組を採用します。したがって、設定ファイルに
すでに 3 つの llm.* key がすべて揃っていると、環境変数は無視されます。環境変数を有効にするには、
設定 key を削除する（ファイルを削除するか手動で unset する）か、`ocr config set` で新しい値に
切り替えてください。

### `ocr llm test` が 401 / 403 を返す {#401-403-from-ocr-llm-test}

token に scope が不足している、期限切れ、あるいはプロバイダーが一致していません。Anthropic と
OpenAI は異なる auth header と URL フォーマットを使います——`llm.use_anthropic` が指し先の URL と
一致していることを確認してください。

- Anthropic: URL は `/v1/messages` で終わり、`use_anthropic=true`。
- OpenAI / OpenAI 互換: URL は `/v1/chat/completions` で終わり、
  `use_anthropic=false`。

### `not a git repository` {#not-a-git-repository}

`ocr review` はカレントディレクトリに対して `git diff`（および untracked ファイルに対する
`git ls-files`）を実行します。Git ワークツリー内にいない場合は、早期に終了します。リポジトリに
`cd` するか、`--repo /path/to/repo` を渡してください。

### "No tool calls parsed"（ローカルモデル / Ollama） {#no-tool-calls-parsed-local-models-ollama}

```
[ocr] No tool calls parsed for src/foo.go, retrying...
[ocr] Max tool requests reached for src/foo.go.
```

すべてのレビューが `No tool calls parsed` のリトライをループし、"Max tool requests
reached" とコメント 0 件で終わる場合、問題は設定ではなくモデルにあります。OCR はレビュー全体を
ツール呼び出しで駆動するため、**モデルはネイティブなツール呼び出し（function calling）を
サポートしている必要があります**。ツール呼び出しをテキスト出力（あるいは `<think>` ブロック内）で
*語るだけ*のモデルは、prompt をどう調整しても OCR では決して動作しません——`deepseek-r1` は
よくある例です。`qwen3` のようなネイティブなツールサポートを持つモデルは問題なく動作します。
Ollama の場合は、tools サポートのタグが付いたモデルから選んでください:
<https://ollama.com/search?c=tools>。

OCR を介さずに、ローカルモデルを直接検証するには:

```bash
curl http://127.0.0.1:11434/v1/chat/completions -H "Content-Type: application/json" -d '{
  "model": "qwen3:32b",
  "messages": [{"role": "user", "content": "The code below has a bug, use the report_bug tool to report it.\n\nfunc add(a, b int) int {\n  return a - b\n}"}],
  "tools": [{"type": "function", "function": {"name": "report_bug", "description": "Report a bug in the code",
    "parameters": {"type": "object", "properties": {"line": {"type": "integer"}, "description": {"type": "string"}}, "required": ["description"]}}}]
}'
```

合格: 応答に `report_bug` を指す構造化された `tool_calls` 配列が含まれる。不合格: 「呼び出し」が
`content` 内のテキストとして現れる。

モデルがツールを*サポートしている*のに、ローカルハードウェアで応答が遅い場合は、代わりに
LLM タイムアウトを引き上げてください——[タイムアウト](/docs/configuration#timeouts)を参照。

## フィルタリングとルール {#filtering-rules}

### ファイルがレビューされない {#my-file-isn-t-being-reviewed}

`ocr review --preview` を実行してください（LLM コストなし）。出力には、各候補ファイルが
保持されたか破棄されたかの**理由**が示されます。`vendor/` や `node_modules/` などの
provider ディレクトリ配下のファイルは端末では 1 行に集約されます。`ocr review --preview --format json`
では引き続き全エントリが列挙されます。

```
src/foo.go              modified
src/foo_test.go         modified  (excluded: user_exclude)
imgs/logo.png           binary    (excluded: unsupported_ext)
3 file(s) in provider directories (node_modules/) — not reviewable
```

これらの除外理由は、[ファイルフィルタリング](/docs/review-rules#how-files-are-filtered)のゲートに対応します。

| 理由 | 修正方法 |
|---|---|
| `binary` | 対処不要——バイナリファイルにはレビュー可能なテキストがありません。 |
| `secret_exclude` | 対応は不要です。`.env`、`id_rsa`、`.netrc` などの認証情報パスは、`include` に一致してもレビュー対象にはなりません。 |
| `user_exclude` | あなたの `exclude` リストからそのパターンを削除してください。 |
| `unsupported_ext` | ホワイトリストゲートを回避するため、拡張子を `include` リストに追加してください。 |
| `default_path` | ファイルを `include` に追加してください——組み込みのテストファイル除外パターンを上書きします。 |
| `provider_directory` | 対応は不要です。`vendor/` や `node_modules/` などの provider ディレクトリは、`include` に一致してもレビュー対象にはなりません。 |
| `gitignore` | リポジトリの `.gitignore` がこのファイルに一致しています。`include` で上書きすることはできないため、レビューしたい場合はパターンを削除するか範囲を狭めてください。コミットおよび範囲のレビューでは追跡済みのファイルも一致するため、ルールを追加する前にコミットされたファイルも除外されます。ワークスペースモードでは、追跡済みファイルの変更に `.gitignore` は適用されません。 |
| `deleted` | 対処不要——レビュー対象の新しい内容がありません。 |
| `too_large` | diff だけで `max_tokens` の 80% を超えています。`--max-tokens`（または保存された `max_tokens`）を引き上げるか、変更をより小さな commit に分割してください。 |

### カスタムルールが発火しない {#my-custom-rule-isn-t-firing}

`ocr rules check <file-path>` を実行してください。マッチした**レイヤー**と **glob パターン**を
すべて表示します。

```
File: src/api/UserHandler.go
Source: Project (.opencodereview/rule.json)
Pattern: src/api/**/*.go
Rule: …
```

レイヤーが正しくない場合（プロジェクトルールを期待していたのに "System built-in" と表示される等）、
多くは**宣言順序**の問題です——最初にマッチしたパターンが適用されます。より具体的なルールを
`rules` 配列内で前に移動するか、glob を修正してください。

### 波括弧展開が動作しない {#brace-expansion-isn-t-working}

`bmatcuk/doublestar/v4` は `{ts,tsx}` の波括弧をサポートします。マッチしない場合は、余分な空白を
確認してください——`{ts, tsx}` のように空白があると、`tsx` に静かにマッチしなくなります。

## レビュー {#reviews}

### あるファイルにコメントが 0 件——本当にレビューされたのか？ {#a-file-shows-zero-comments-was-it-actually-reviewed}

[セッションビューア](../viewer/)（`ocr viewer`）を開き、セッションを見つけ、そのファイルの
`main_task` レーンを確認してください。

- ツール呼び出しあり + `task_done` で終了 → クリーンなレビュー。
- ツール呼び出しあり + ループ途中で終了 → エラーカードを探してください。
- `main_task` カードが全くない → ファイルはレビュー前にフィルタされました。上記の[フィルタリングとルール](#filtering-rules)を参照してください。

### コメントの `start_line: 0` と `end_line: 0` {#comments-have-startline-0-and-endline-0}

OCR はコメントを diff 内の正確な行にアンカーできませんでした。よくある原因は 2 つです。

- モデルが `existing_code` を diff からそのままコピーせず、書き換えてしまった。モデルには
  そうしないよう指示されていますが、時々起きます。
- diff のフォーマットが異常（CRLF、tab/空白の混在）で、スライディングウィンドウのマッチングが
  壊れた。

コメント自体は本物です——ただ自動的に配置されなかっただけです。ほとんどのエージェント統合
（SKILL、Claude Code plugin）は `existing_code` フィールドを読み、ファイル内で自ら位置を特定します。

### Token threshold exceeded {#token-threshold-exceeded}

```
[ocr] WARNING: prompt tokens (94000) exceed 80% of max_tokens(200000) for src/big.sql
```

そのファイルの初期 prompt（ルール + diff + change-files リスト）が、モデルが応答できる前に
すでに `MAX_TOKENS` の 80 % を超えました（review のデフォルトは `200000`。`ocr scan` は
より小さい `58888` を使います）。OCR はそのファイルをスキップして続行します——
JSON モードでは `warnings` にも表示されます。

なお `MAX_TOKENS` が制限するのは**プロンプト**だけです。モデルの出力上限は別の
`MAX_COMPLETION_TOKENS = 16384` が制御するため、`--max-tokens` を上げても出力予算は
広がりません。

緩和策:

- 自動生成されたものなら、ファイルを `exclude` リストに追加してください。
- 大きなリファクタリングをより小さな commit に分割してください。
- 一連の小さな commit に対しては、一括のワークスペースモードではなく `--commit` モードで
  レビューしてください。

### レビューの計画を有効にするには？ {#how-do-i-enable-review-planning}

レビューの計画はデフォルトで無効です。`ocr review --plan` を指定すると、OCR がグループごとに計画の要否を判断します。このオプションは今回のレビューにのみ適用されます。

### "Max tool requests reached" {#max-tool-requests-reached}

```
[ocr] Max tool requests reached for src/foo.go.
```

モデルが 100 回（`MAX_TOOL_REQUEST_TIMES`）のツール呼び出しを使い切ったのに `task_done` を
呼びませんでした。その時点までに発せられたコメントは、依然として収集されレンダリングされます。
ほとんどのファイルでこうなる場合、原因は通常次のとおりです。

- モデルが「完了したら `task_done` を呼べ」という指示に従うのが苦手。より強力なモデル
  （Claude Opus など）に切り替えてください。
- あるツールがエラーを出し続け、モデルがリトライし続けている。セッション JSONL を確認してください——
  同じツール結果が繰り返されていれば、それが原因です。
- ファイルが本当に大きい、あるいはコンテキストが重く、100 回では足りない。`--max-tools <n>` で
  引き上げてください（例: `--max-tools 150`）。解決後の正の値が上限としてそのまま適用されます。
  1〜49 は `50` に引き上げられ、`0`（デフォルト）はテンプレートのデフォルト `100` を使います。
- モデルがネイティブなツール呼び出しを全くサポートしていない（ローカルモデルでよくある）——
  ["No tool calls parsed"（ローカルモデル / Ollama）](#no-tool-calls-parsed-local-models-ollama)を
  参照してください。

### 一部のサブエージェントが失敗すると、なぜ非ゼロで終了するのですか？ {#some-sub-agents-fail-why-is-the-exit-code-non-zero}

OCR はグループごとの失敗を隔離し、完了したグループの結果を引き続き公開します。ただし timeout、
provider エラー、設定不備などの運用上の失敗があれば、他のグループが成功していてもコマンドは
非ゼロで終了し、CI が不完全なカバレッジを検出できるようにします。設定済みの予算制限だけが原因の
部分レビューは成功終了のままです。失敗したグループと再開可否は、JSON モードの
`manifest.coverage.failed` と `warnings`、またはテキストの要約で確認してください。

### CI での実行がローカルよりずっと遅い {#ci-run-is-much-slower-than-local}

よくある原因は 2 つです。

- **モデルのレート制限**——制限がかかると、LLM client はバックオフしてリトライします。最初から
  制限に触れないよう、`--concurrency` を下げてください（`4` など）。
- **コールドキャッシュ**——プロバイダーが prompt キャッシュをサポートしている場合、デプロイ後の
  初回実行は恩恵を受けられません。同じウィンドウ内の後続実行はより高速になります。

## 出力と統合 {#output-integration}

### `--audience agent` でも進捗行が出る {#audience-agent-still-has-progress-lines}

見ているのが **stderr** でないことを確認してください。進捗メッセージは時々 stderr に出ます
（警告、エラー）。`--audience agent` が保証するクリーンな stdout は*パーサーに優しい*ものです——
すべてを遮断するにはリダイレクトしてください: `ocr review --audience agent 2>/dev/null`。

### JSON 出力が `{ "files_reviewed": 0, "comments": [] }` {#json-output-is-filesreviewed-0-comments}

レビュー対象のファイルがありません。`files_reviewed` はトップレベルのフィールドではなく `summary` の
下にあり、この経路では `0` になります。トップレベルの `[]` は `comments` のほうです。同じオブジェクトは
`"status": "skipped"` と `"message": "Review skipped: no items were selected."`、および
`terminal_state` が `"skipped"` で `coverage.selected` が空の `manifest` も含みます。
選択段階で除外されたファイルは `coverage.excluded` に列挙され、それぞれに `exclude_reason` が付きます。

ファイルをレビューして指摘がなかった場合も、**`comments: []` を持つ JSON オブジェクト**が返ります。
`summary.files_reviewed` は実際にレビューしたファイル数になり、`status` は `"complete"`、
`message` は `"Review complete: 0 finding(s) across N selected item(s)."` です。実行によって
省略可能なトップレベルフィールドは異なり得るため、オブジェクト形状や特定の省略可能フィールドの有無で
両者を判別しないでください。manifest を持つ review 出力では `summary.files_reviewed` または
`manifest.terminal_state` を使ってください。ただし、呼び出し側は後述の manifest-less 経路で
`summary` と `manifest` の両方が存在しない場合も扱う必要があります。`review --format json` は
stdout に必ず JSON オブジェクトを 1 つだけ書き出し、裸の配列にはなりません。

`terminal_state: "complete"` は選択された集合のレビューが完了したことを意味し、変更されたすべての
ファイルがレビューされたことを意味するわけではありません。選択段階で除外されたファイル
（未対応の拡張子、パスルール、組み込みの機密パス、バイナリ、削除済み、またはファイル単位の
サイズ上限超過）は、`--preview` と同じ `exclude_reason` とともに
`manifest.coverage.excluded` に記録され、実行を `partial` にすることはありません。
この一覧は選択段階に到達したファイルだけを対象とします。diff provider がそれ以前に除外した
ものは含まれません。具体的には、`vendor/` や `node_modules/` など常にスキップされるディレクトリ
内の変更、`.gitignore` で無視される未追跡ファイル、および単一コミットやコミット範囲のレビューで
`.gitignore` に一致するすべての変更です。

manifest-less の no-files 経路はより簡素で、`summary` と `manifest` の両方を省略しますが、
`"status": "skipped"`、`"message": "No supported files changed."`、`"comments": []` は
引き続き含まれ、`tool_calls` も常に含まれます。`ocr scan` は常に manifest-less で、no-files 条件を
満たすとこの経路を使います。`ocr review` も manifest の構築に失敗し、no-files 条件を満たした場合は
同じ経路に入ることがあります。`llm`、`trace_id` などの省略可能なメタデータが含まれる場合もあります。

### セッション JSONL はどこにある？ {#where-do-session-jsonls-live}

```
~/.opencodereview/sessions/<path-encoded-repo-path>/<session-id>.jsonl
```

リポジトリパスは、`/` と `\` を `-` に、`:` を `_` に置き換えてエンコードされます
（例: `/Users/foo/my-repo` → `Users-foo-my-repo`）。`ocr viewer` でセッションを閲覧できます。
このディレクトリを削除すると履歴が消えます。OCR は次回実行時にエンコード済みパスを再生成します。

## パフォーマンスとコスト {#performance-cost}

### どの token にどれだけ費やしたかを知るには？ {#how-can-i-tell-what-tokens-cost-what}

テレメトリを有効にします。

```bash
ocr config set telemetry.enabled true
ocr config set telemetry.exporter console
ocr review
```

メインレビュー ループの LLM 呼び出しは `llm.request` span を生成し、metric としても記録されます。`ocr.llm.tokens_used`
（counter、`model` + `type` でラベル付け）、`ocr.llm.requests_total`（counter、`model`
+ `status` でラベル付け）、`ocr.llm.request_duration_seconds`（histogram、`model` でラベル付け）に
注目してください。console exporter はこれらの集計をインラインで出力します。ダッシュボードが必要な場合は、
OTLP exporter に切り替えて metrics 基盤に送ってください——[テレメトリ](../telemetry/)を参照。

### なぜ私のレビューはこんなに高価なのか？ {#why-are-my-reviews-so-expensive}

よくある要因:

- 計画によってレビュー時間とトークン消費量が増える場合があります。不要な場合は `--plan` を省略してください。
- main ループはデフォルトで 2 ラウンド実行されます（`medium` プリセット）。`--effort low` で
  1 ラウンドにすればレビューコストはおよそ半分になります。`--effort high`（3 ラウンド）は
  recall が上がりますがより高価です。
- `MAX_TOOL_REQUEST_TIMES = 100` はかなり緩やかです。ラウンドを使い切るモデルは、3 ラウンドで
  終わるモデルより長い（トークンの多い）対話を生みます。より強力なモデルはより速く終える傾向が
  あります。逆に、"max tool requests reached" に対処するため `--max-tools` を上げると、ファイルごとの
  コストはおおむね線形に増加すると考えてください。
- メモリ圧縮それ自体が 1 回の LLM 呼び出しです。長いサブタスクは、レビューのラウンドに加えて、
  圧縮のラウンド分も支払うことになります。
- デフォルトでは、対象が 4 ファイル以上で分け方が不明確な場合、並列レビューの前にモデルへのリクエストが 1 回増えることがあります。`submit_review_groups` の引数が短くても推論に時間がかかります。セッションビューアーで所要時間と出力トークン数を確認してください。

### LLM 呼び出しを減らすには？ {#how-do-i-reduce-llm-calls}

- `include` リストを追加して、OCR が気にしないファイルをレビューしないようにします。
- `--effort low` で main ループを 1 ラウンドに減らします。
- アカウントに burst-mode の課金がある場合は、`--concurrency` を下げます。
- `--background` を渡します——十分な事前コンテキストがあれば、モデルが `file_read` /
  `code_search` の往復なしに完了できることがあります。

## プライバシーとセキュリティ {#privacy-security}

### OCR は私のコードをどこかに送るのか？ {#does-ocr-send-my-code-anywhere}

OCR はあなたの **diff**（および任意の read-tool スニペット）を、設定した LLM エンドポイントに送ります。
それ以外のものは一切あなたのマシンから出ません——セッション JSONL とルールファイルはローカルにのみ
存在します。

テレメトリを有効にしている場合、`content_logging` フラグは設定レイヤーに接続されていますが、
現時点ではどのコードパスも**制御しません**——このフラグの値にかかわらず、prompt と応答の内容が
collector にエクスポートされることは決してありません。予約項目とみなしてください。本番環境では
`false` のままにしてください。詳細は[テレメトリ](/docs/telemetry#content-logging)を参照してください。

### LLM に送る前に secret をマスクできるか？ {#can-i-redact-secrets-before-they-re-sent-to-the-llm}

組み込み機能ではありません。推奨のワークフロー:

1. secret をリポジトリにコミットしない（一般的なルール）。
2. 機密情報を含むと分かっているファイルを `exclude` に追加する。
3. `git diff --no-textconv` フィルターまたは pre-commit でマスクし、secret が diff に入らないようにする。

「マスクルール」機能はロードマップにあります。
[issue トラッカー](https://github.com/alibaba/open-code-review/issues)をご覧ください。

## その他 {#misc}

### changelog はどこにある？ {#where-s-the-changelog}

[GitHub Releases](https://github.com/alibaba/open-code-review/releases)
——各 release には Conventional Commits から生成された notes が付属しています。

### OCR は Git 以外の VCS をサポートするか？ {#does-ocr-support-non-git-vcs}

しません。diff provider は shell 経由で `git` を呼び出します。SVN / Mercurial などには新しい
provider が必要です。Hg サポートの issue は[こちら](https://github.com/alibaba/open-code-review/issues)で
オープンになっています。

### なぜバイナリは `opencodereview` なのに CLI は `ocr` なのか？ {#why-is-the-binary-called-opencodereview-but-the-cli-is-ocr}

release で配布される静的バイナリはプロジェクト名（`opencodereview`）を持ちます。NPM wrapper は
使いやすさのため `ocr` としてインストールされます。ソースからビルドすると `dist/opencodereview`（Windows では `dist/opencodereview.exe`）が
得られます——`$PATH` 上の `ocr` としてコピーしてください。

### アンインストールするには？ {#how-do-i-uninstall}

```bash
npm uninstall -g @alibaba-group/open-code-review        # NPM install
sudo rm /usr/local/bin/ocr                              # binary install
rm -rf ~/.opencodereview                                # all state
```

OCR は `~/.opencodereview` の外には書き込みません（NPM がダウンロードするバイナリを除く）。
したがってこのディレクトリを削除すれば、履歴、設定、ユーザーごとのルールが消去されます。

## 関連項目 {#see-also}

- [設定](../configuration/)——LLM エンドポイント解決と config key。
- [レビュールール](../review-rules/)——ファイルフィルターとルール解決チェーン。
- [セッションビューア](../viewer/)——過去のレビューセッションを表示する。
- [テレメトリ](../telemetry/)——token 使用量と LLM メトリクス。
