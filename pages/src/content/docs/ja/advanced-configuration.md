---
title: 詳細設定
---

対話式の設定は次を参照：[モデル設定](../configuration/) · [共通オプション](../cli-reference/#shared-options)

## 設定ファイルと優先順位 {#configuration-file}

`ocr config set` は既定で `~/.opencodereview/config.json` に保存します。`--provider` と `--model` は今回のみ有効です。

`--provider` が優先されます。指定がなければ保存済み設定、`OCR_LLM_*`、Claude Code の環境変数、シェル設定の順で確認します。`ocr llm test` で使用中の設定元を確認できます。

`ocr config set effort low` で保存し、`ocr config unset effort` で既定値に戻します。

## 非インタラクティブ設定（CI / TUI なし環境）

保存済み設定のない CI では URL、トークン、モデルをまとめて設定します。トークンは CI のシークレットから渡し、接続先に合うプロトコルを指定します。

```bash
export OCR_LLM_URL="https://api.openai.com/v1/chat/completions"
export OCR_LLM_TOKEN="$OPENAI_API_KEY"
export OCR_LLM_MODEL="gpt-4.1"
export OCR_LLM_PROTOCOL=openai
ocr llm test
```

### 既存の環境変数を再利用する

| フィールド | 説明 |
| --- | --- |
| `OCR_LLM_URL` | API エンドポイント |
| `OCR_LLM_TOKEN` | API key |
| `OCR_LLM_MODEL` | モデル ID |
| `OCR_LLM_PROTOCOL` | `anthropic` / `openai` / `openai-responses` · `OCR_USE_ANTHROPIC` より優先。 |
| `OCR_LLM_AUTH_HEADER` | Anthropic: `x-api-key` / `Authorization` |
| `OCR_LLM_EXTRA_HEADERS` | `key=value,key2=value2` |
| `OCR_LLM_TIMEOUT` | 要求のタイムアウト（秒）。`timeout_sec` より優先。 |
| `OCR_LANGUAGE` | `language` が空の場合の言語。 |
| `OCR_HOME` | `~/.opencodereview` · OCR が状態を保存する場所 |

Claude Code: `ANTHROPIC_BASE_URL` + `ANTHROPIC_AUTH_TOKEN` + `ANTHROPIC_MODEL`.

## プロバイダー別設定 {#provider-options}

組み込みは `providers.<name>`、独自ゲートウェイは `custom_providers.<name>`。名前にドットを含む場合は最初にプロバイダーを選択します。

### provider 名の照合 {#provider-name-matching}

`ocr config`、対話式の選択画面、`review` と `scan` の `--provider` は、同じルールで保存済みのプロバイダーを検索します。

- 大文字と小文字まで完全に一致するキーを優先します。完全一致がなければ、大文字と小文字を区別しない一致が 1 件だけの場合、その保存済みキーと表記を維持します。
- 保存済みの一致がなければ、従来の作成・未検出ルールに従います。組み込み provider の設定を初めて保存するときはレジストリの表記（`openai`）を使い、新しいカスタム provider は入力した表記（`My-Gateway`）を保持します。
- 複数の一致がある場合は、保存済みの表記を正確に指定してください。例えば、以前の `OpenAI` と `openai` が共存する場合、`OPENAI` は名前をソートして曖昧さを報告し、書き込みやモデルリクエストの前に停止します。カスタム provider にも同じルールが適用されます。

読み取り、選択、編集は名前の変更ではありません。OCR はキーを黙って移行・統合せず、モデル ID も変更しません。カスタム provider の明示的な作成・名前変更では、大文字と小文字を区別せずに他の provider との重複を拒否します。組み込みの名前は、どちらの操作でも予約済みです。

TUI の Official タブはプリセットごとに 1 行であり、以前の保存済みキーをすべて表示するわけではありません。大文字と小文字だけが異なる以前の組み込みエントリを切り替えるには、`ocr config set provider <name>` に保存済みの表記を正確に指定してください。

### 組み込み provider の Base URL を上書きする

認証情報とコードが送られるため信頼できるゲートウェイだけを指定します。ChatGPT の接続先は変更できません。 [ChatGPT サインインのプレビュー](../chatgpt-preview/)

```bash
ocr config set providers.openai.url https://gateway.example.com/v1
```

### カスタム provider

| `protocol` | API | `url` |
| --- | --- | --- |
| `openai` | Chat Completions | `https://api.openai.com/v1` |
| `openai-responses` | Responses | `https://api.openai.com/v1` |
| `anthropic` | Messages | `https://api.anthropic.com` |
| `anthropic-bedrock` | Amazon Bedrock | `aws_region` |

リクエスト先の完全なパスではなく API ルートを指定します。ツール対応の Ollama の例：

```bash
ocr config set provider ollama
ocr config set custom_providers.ollama.protocol openai
ocr config set custom_providers.ollama.url http://127.0.0.1:11434/v1
ocr config set custom_providers.ollama.model qwen3:32b
ocr config set custom_providers.ollama.api_key ollama
ocr llm test
```

### AWS Bedrock

既定の `anthropic-bedrock` は API キーではなく AWS 認証情報を使います。リージョンで利用できるモデルまたは推論プロファイルを指定してください。

| フィールド | 意味 |
| --- | --- |
| `providers.bedrock.aws_region` | リクエストを処理する `bedrock-runtime` ホストのリージョン。未設定なら `AWS_REGION` または有効なプロファイルにフォールバックします。 |
| `providers.bedrock.aws_profile` | 認証情報を解決する名前付きプロファイル。未設定なら `AWS_PROFILE` または周囲のチェーンにフォールバックします。 |

<details>
<summary>AWS CLI · Bedrock</summary>

```bash
aws bedrock list-inference-profiles --region us-west-2
```

選択したプロファイル ID を `BEDROCK_MODEL_ID` に設定します。

```bash
ocr config set provider bedrock
ocr config set providers.bedrock.aws_region us-west-2
ocr config set model "$BEDROCK_MODEL_ID"
```

</details>

### CC-Switch を使う

- Anthropic: `ocr config set providers.anthropic.url http://127.0.0.1:15721`
- OpenAI: `ocr config set providers.openai.url http://127.0.0.1:15721/v1`

## API key をコマンドで取得する

API キーは `api_key` → `api_key_cmd` → 組み込みプロバイダーの環境変数の順です。独自プロバイダーは環境変数を自動参照しません。

シェルで実行されるため信頼できる設定ファイルだけを使います。60 秒以内に正常終了し、空でない 1 行（64 KiB 以下）を出力してください。失敗時は他のキーを試さず停止します。

```bash
ocr config set providers.anthropic.api_key_cmd "op read op://dev/anthropic/api-key"
```

<details>
<summary>macOS · Linux</summary>

macOS

```bash
ocr config set providers.anthropic.api_key_cmd "security find-generic-password -s ocr-anthropic -w"
```

Linux

```bash
ocr config set providers.anthropic.api_key_cmd "secret-tool lookup service ocr-anthropic"
```

</details>

## タイムアウト（Timeouts）

短い方が優先されます。`LLM request timeout` は `--timeout` を増やすだけでは解決しません。

| 引数 | デフォルト | 説明 |
| --- | --- | --- |
| `--timeout` | 15 分 | 再試行を含むタスク単位。レビューは低・中・高で 15/30/45 分。`0` で無制限。 |
| `timeout_sec` | 300 秒 | モデル要求ごと。`0` は既定値。 |
| `OCR_LLM_TIMEOUT` | — | 接続先の制限時間を秒単位で上書き。 |

```bash
ocr config set providers.openai.timeout_sec 600
```

### リトライ回数

`max_retries` は要求ごとの再試行回数（0～10、既定 5）。`0` で無効。ChatGPT プランと要求のタイムアウトは再試行しません。遅いモデルでは `timeout_sec` を増やします。

```bash
ocr config set providers.openai.max_retries 1
```

### 追加のリトライ対象ステータスコード

408、409、429、5xx は再試行の対象です。他の 4xx はプロバイダーが一時障害に使う場合だけ追加します。

`ocr config set custom_providers.gateway.retry_codes 400,403`

## プロンプト上限

`max_tokens` はサブタスクの入力上限です。出力や総費用の上限ではありません。フラグは今回のみ優先されます。

未設定時の既定値：`review` は 200,000、`scan` は 58,888 トークン。

レビューと分析の予算は別です。`0` は無制限。未完了の結果に注意します。

```bash
ocr review --analysis --max-tokens-budget 100000 --analysis-max-tokens-budget 30000
```

### レビューの労力プリセット（effort）

`low` / `medium` / `high` · [コードレビュー](../review/#effort)

```bash
ocr review --effort high
```

## ベンダー固有のフィールドを送信する

`extra_body` は JSON オブジェクト、`extra_headers` はカンマ区切りの `key=value` です。プロバイダーが対応する項目だけ指定します。

### プロンプトキャッシュのセッションアフィニティ {#session-affinity-for-prompt-caching}

どちらの値でも `{ocr_session_key}` は会話ごとの固定キーになります。

```bash
ocr config set providers.openai.extra_body '{"prompt_cache_key":"{ocr_session_key}"}'
```

```bash
ocr config set custom_providers.gateway.extra_headers "x-session-affinity={ocr_session_key}"
```

## `ocr config unset` {#reset-settings}

独自プロバイダーでも単一項目のリセットは `providers.<name>.<field>` を使います。`unset custom_providers.<name>` は項目全体を削除し、`unset provider` はプロバイダーとモデルの選択を解除します。

`ocr config unset custom_providers.<name>` では、ドットを含めて保存済みの名前全体が完全一致すると、その名前を優先します。大文字と小文字を区別しない名前全体の一致が、既存の保存済み provider の有効な補助フィールドパスと競合する場合は、曖昧として拒否します。未設定のプリセットだけでは競合するフィールドパスになりません。

`timeout_sec` · `max_retries` · `retry_codes` · `extra_body` · `extra_headers`

```bash
ocr config unset providers.openai.timeout_sec
```

## OCR が状態を保存する場所

起動前に `OCR_HOME` に絶対パスを指定し、設定・レビュー・ビューアで同じ場所を使います。データは自動移行されません。GitHub PR ヘルパーでは `OCR_HOME` を空または未設定にします。

| フィールド | 説明 |
| --- | --- |
| `config.json` | [モデル設定](../configuration/) |
| `rule.json` | [レビュールール](../review-rules/) |
| `sessions/` | [セッションビューア](../viewer/) |
| `raw/` | [`OCR_RAW_LOGGING`](../telemetry/#content-logging) |

`OCR_HOME` はプロジェクトルールや npm 更新ファイルには影響しません。 [インストール](../installation/)
