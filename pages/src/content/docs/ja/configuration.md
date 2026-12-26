---
title: 設定
sidebar:
  order: 5
---

設定ファイルのデフォルトは `~/.opencodereview/config.json` です。CLI を永続ボリューム上で使うには、`OCR_HOME` にマウント先の絶対パス（例: `/data/ocr`）を設定します。`ocr config`、`ocr review`、`ocr viewer` で同じ保存先を使うと、保存したセッションをビューアーで読み取れます。保存先の変更は CLI で利用できます。

`ocr review`、`ocr scan`、`ocr viewer` などのネイティブコマンドは、`OCR_HOME` でマウント先を指定できます。GitHub PR ヘルパーを使う場合、`OCR_HOME` は未設定または空にしてください。カスタム保存先での `ocr review` はローカルの変更または明示的なリビジョンを対象とし、PR 番号は受け付けません。

設定ファイルの編集方法は 3 つあります。

- **インタラクティブ TUI** —— `ocr config provider` / `ocr config model`。ガイド付きメニューが表示されます。
- **コマンドライン** —— `ocr config set <key> <value>` と `ocr config unset <key>`。スクリプトや CI に適しています。
- **手動編集（非推奨）** —— この JSON ファイルを直接編集（次回の `ocr config set` 書き込み時に再フォーマットされます）。

## モデルを設定する

### 推奨：インタラクティブ設定

```bash
ocr config provider
```

組み込みまたはカスタムの provider を選択し、API key を入力し、model を選び、すべてを設定ファイルに保存したうえで、`ocr llm test` を 1 回実行してエンドポイントを検証します。あとで model を切り替えるには：

```bash
ocr config model
```

### 非インタラクティブ設定（CI / TUI なし環境）

`ocr config set` で同じ設定に書き込みます。

```bash
ocr config set provider                    anthropic
ocr config set model                       claude-opus-5-5
ocr config set providers.anthropic.api_key sk-ant-xxxxxxxxxx
```

### 組み込み provider

以下の provider が OCR に同梱されており、Base URL とプロトコルがプリセット
されています。多くは API key が必要です。`providers.<name>.api_key` が未設定の
場合は対応する環境変数を使用します。`chatgpt` は代わりに `ocr auth login` で
作成した ChatGPT 認証情報を使用します。

| 名称                  | プロトコル        | Base URL                                                             | API key 環境変数                 |
| --------------------- | ----------------- | -------------------------------------------------------------------- | -------------------------------- |
| `anthropic`           | anthropic         | `https://api.anthropic.com`                                          | `ANTHROPIC_API_KEY`              |
| `bedrock`             | anthropic-bedrock | `aws_region` から決定                                                | —（AWS 認証情報チェーン）        |
| `chatgpt`             | openai-responses  | `https://api.openai.com/v1`                                          | 該当なし（Sign in with ChatGPT） |
| `openai`              | openai            | `https://api.openai.com/v1`                                          | `OPENAI_API_KEY`                 |
| `openai-responses`    | openai-responses  | `https://api.openai.com/v1`                                          | `OPENAI_RESPONSES_API_KEY`       |
| `openrouter`          | openai            | `https://openrouter.ai/api/v1`                                       | `OPENROUTER_API_KEY`             |
| `gemini`              | openai            | `https://generativelanguage.googleapis.com/v1beta/openai`            | `GEMINI_API_KEY`                 |
| `dashscope`           | openai            | `https://dashscope.aliyuncs.com/compatible-mode/v1`                  | `DASHSCOPE_API_KEY`              |
| `dashscope-tokenplan` | openai            | `https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1` | `DASHSCOPE_TOKENPLAN_KEY`        |
| `qwen-cloud`          | openai            | `https://token-plan.maas.qwencloudapi.com/compatible-mode/v1`        | `QWEN_CLOUD_API_KEY`             |
| `volcengine`          | openai            | `https://ark.cn-beijing.volces.com/api/v3`                           | `ARK_API_KEY`                    |
| `deepseek`            | openai            | `https://api.deepseek.com`                                           | `DEEPSEEK_API_KEY`               |
| `tencent-tokenhub`    | openai            | `https://tokenhub.tencentmaas.com/v1`                                | `TENCENT_TOKENHUB_API_KEY`       |
| `hy-tokenplan`        | openai            | `https://tokenhub.tencentmaas.com/plan/v3`                           | `TENCENT_HUNYUAN_TOKENPLAN_KEY`  |
| `iflytek`             | openai            | `https://spark-api-open.xf-yun.com/v1`                               | `SPARK_API_KEY`                  |
| `kimi`                | openai            | `https://api.moonshot.cn/v1`                                         | `MOONSHOT_API_KEY`               |
| `kimi-global`         | openai            | `https://api.moonshot.ai/v1`                                         | `MOONSHOT_GLOBAL_API_KEY`        |
| `z-ai`                | openai            | `https://open.bigmodel.cn/api/paas/v4`                               | `Z_AI_API_KEY`                   |
| `mimo`                | openai            | `https://api.xiaomimimo.com/v1`                                      | `MIMO_API_KEY`                   |
| `minimax`             | openai            | `https://api.minimax.io/v1`                                          | `MINIMAX_GLOBAL_API_KEY`         |
| `minimax-cn`          | openai            | `https://api.minimaxi.com/v1`                                        | `MINIMAX_API_KEY`                |
| `baidu-qianfan`       | openai            | `https://qianfan.baidubce.com/v2`                                    | `QIANFAN_API_KEY`                |
| `siliconflow`         | openai            | `https://api.siliconflow.com/v1`                                     | `SILICONFLOW_GLOBAL_API_KEY`     |
| `siliconflow-cn`      | openai            | `https://api.siliconflow.cn/v1`                                      | `SILICONFLOW_API_KEY`            |
| `novita`              | openai            | `https://api.novita.ai/openai`                                       | `NOVITA_API_KEY`                 |
| `xai`                 | openai            | `https://api.x.ai/v1`                                                | `XAI_API_KEY`                    |

北京リージョンで Alibaba Cloud Model Studio の Token Plan を契約した場合は `dashscope-tokenplan` を、
シンガポールリージョンで QwenCloud の Token Plan を契約した場合は `qwen-cloud` を選択してください。
どちらのプリセットでも最初の候補は `qwen4-max` です。`--model` で明示的に指定すれば、
どちらのプランでも `qwen3.6-flash` を、`qwen-cloud` では `qwen3.7-max` も引き続き使えます。

組み込み provider のモデル選択画面には、現在の推奨モデルが数件表示されます。GPT-6 で
ツール呼び出しを伴うレビューを行うには、`openai-responses` を選択してください。
[OpenAI API のデプロイチェックリスト](https://developers.openai.com/api/docs/guides/deployment-checklist)

組み込み provider のモデル一覧は `ocr config model` の選択候補であり、`--model`
の制限には使われません。組み込み一覧にも `providers.<name>.models` にもないモデルを
指定すると、OCR は stderr に警告を出します。モデルはリクエスト送信時に provider が
検証します。カスタム provider には従来の `--model` 検証ルールが適用されます。

`minimax` と `minimax-cn` の新規モデル選択では、`MiniMax-M4`、`MiniMax-M3`、
`MiniMax-M3.1-Flash` の順に候補を表示します。保存済みモデルや明示的な旧モデル・カスタムモデルの
ID は引き続き OCR で受け付けます。ゲートウェイには固有のモデル ID があり、
MiniMax の直接接続用 ID が使えるとは限りません。

既定のリクエストは `thinking` と `reasoning_effort` を省略し、
[MiniMax API の既定値](https://platform.minimax.io/docs/api-reference/text-openai-api)を使います。
M4 と Flash は adaptive thinking が必須で、effort の既定値は `max` です。
`extra_body` では `thinking: {"type":"adaptive"}` と、`low`、`medium`、`high`、
`xhigh`、`max` のいずれかの `reasoning_effort` を指定できます。M3 は
`thinking: {"type":"disabled"}` にも対応します。保存済みの `extra_body` は保持されるため、
M4 または Flash に切り替える前に thinking を無効にする設定を削除してください。

## ChatGPT サインインのプレビュー

このプレビューでは公開 Responses API 用の組み込み `chatgpt` provider が追加されます。API key 環境変数はありません。 サインイン、同意、利用制限は[ChatGPT プレビューガイド](../chatgpt-preview/)を参照してください。

`ocr config set` で provider と任意のリクエストフィールドを設定します。`ocr llm models` から選ぶか、モデル slug を明示します:

```bash
ocr auth login --provider chatgpt
ocr config set provider chatgpt
ocr config set providers.chatgpt.model <model-slug>
ocr config set providers.chatgpt.extra_body '{"reasoning":{"effort":"low"}}'
ocr llm test
```

アカウント別一覧にないモデルも明示すれば送信されます。`extra_body` は `reasoning`、`text`、`prompt_cache_key` のみ受け付けます。エンドポイント、プロトコル、資格情報の上書きは拒否されます。

### 組み込み provider の Base URL を上書きする

各組み込み provider にはプリセット Base URL があります（上表を参照）。
組み込み provider を別のエンドポイントに向けるには——例えば、プリセット
デフォルト `http://localhost:4000/v1` とは異なることが多い自前 LiteLLM
ゲートウェイなど——`providers.<name>.url` を設定します：

`chatgpt` プレビューは例外です。公開エンドポイントは固定されており、URL の上書きは拒否されます。

```bash
ocr config set provider                   litellm
ocr config set model                      openai/gpt-5.5
ocr config set providers.litellm.api_key  "$LITELLM_API_KEY"
ocr config set providers.litellm.url      https://gateway.internal:8000/v1
```

設定した `url` はプリセット Base URL より優先されます。
`providers.<name>.url` が未設定（または削除）の場合、OCR はプリセット
デフォルトにフォールバックします——エンドポイントが異なる場合のみ設定すればよいです。

### AWS Bedrock

`bedrock` は既定の `anthropic-bedrock` プロトコルで `anthropic` と同じ Messages API を使いますが、API key を持たせる
代わりに標準の AWS 認証情報チェーンから SigV4 署名を行い、ホストはリージョンが
決めます。設定すべき `api_key` はなく、署名の代わりとして受け付けることも
ありません。

```bash
ocr config set provider                      bedrock
ocr config set model                         us.anthropic.claude-sonnet-5-5
ocr config set providers.bedrock.aws_region  us-west-2
ocr config set providers.bedrock.aws_profile example-profile
```

OpenAI 互換ゲートウェイに接続するために `providers.bedrock.protocol` を `openai` に設定する場合は、`providers.bedrock.url` にゲートウェイの URL を設定し、`providers.bedrock.api_key` または `providers.bedrock.api_key_cmd` でその API キーを指定してください。`ocr config provider` でモデルを変更しても、保存済みの API キーは保持されます。

| フィールド                      | 意味                                                                                                                                |
| ------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| `providers.bedrock.aws_region`  | リクエストを処理する `bedrock-runtime` ホストのリージョン。未設定なら `AWS_REGION` または有効なプロファイルにフォールバックします。 |
| `providers.bedrock.aws_profile` | 認証情報を解決する名前付きプロファイル。未設定なら `AWS_PROFILE` または周囲のチェーンにフォールバックします。                       |

どちらも任意です。未設定なら他の AWS ツールと同様に標準チェーンが決めます。
明示的に固定しておくと、先に `AWS_PROFILE` をエクスポートしなくても実行を
再現でき、既定値が異なる CI ランナーで特に効きます。

モデル識別子はアカウント**および**リージョンにスコープされるため、OCR が同梱
する一覧は出発点であって閉じた集合ではありません。アカウントで有効な推論
プロファイル ID やアプリケーション推論プロファイル ARN は、一覧になくても
受け付けられます。`aws bedrock list-inference-profiles --region <region>` で
そのアカウントが提供するものを確認できます。なお新しいファミリーでは
`-v1:0` のようなバージョンサフィックスは無効です。

既定の `anthropic-bedrock` プロトコルではホストがリージョンによって決まるため、
`ocr llm test` は URL の代わりにリージョンとプロファイルを表示します。

```
Source: provider:bedrock
Region: us-east-1
Profile: example-profile
Model:  us.anthropic.claude-sonnet-5-5
✓ Connection test successful
```

`llm.protocol` および `OCR_LLM_PROTOCOL` では bedrock を選べ**ません**。この
ブロックは URL とトークンを 1 つずつ記述するもので、リージョンやプロファイルを
置く場所がなく、bedrock はそこにある値をどちらも使いません。そのため黙って
無視するのではなく、明示的に拒否されます。

### provider 名の照合 {#provider-name-matching}

読み取り、選択、フィールドの編集では、該当する provider セクションの保存済みキーを解決します。

- 大文字と小文字まで完全に一致するキーを優先します。完全一致がなければ、大文字と小文字を区別しない一致が 1 件だけの場合、その保存済みキーと表記を維持します。
- 保存済みの一致がなければ、従来の作成・未検出ルールに従います。組み込み provider の設定を初めて保存するときはレジストリの表記（`openai`）を使い、新しいカスタム provider は入力した表記（`My-Gateway`）を保持します。
- 複数の一致がある場合は、保存済みの表記を正確に指定してください。例えば、以前の `OpenAI` と `openai` が共存する場合、`OPENAI` は名前をソートして曖昧さを報告し、書き込みやモデルリクエストの前に停止します。カスタム provider にも同じルールが適用されます。

読み取り、選択、編集は名前の変更ではありません。OCR はキーを黙って移行・統合せず、モデル ID も変更しません。カスタム provider の明示的な作成・名前変更では、大文字と小文字を区別せずに他の provider との重複を拒否します。組み込みの名前は、どちらの操作でも予約済みです。

TUI の Official タブはプリセットごとに 1 行であり、以前の保存済みキーをすべて表示するわけではありません。大文字と小文字だけが異なる以前の組み込みエントリを切り替えるには、`ocr config set provider <name>` に保存済みの表記を正確に指定してください。

### カスタム provider

`mimo-v2.6-flash` や `foo.api_key` のような名前を使用できます。ドットを含む新しい
名前のフィールドを設定する前に、`ocr config set provider <name>` で作成して選択してください。
この操作は現在の provider を変更します。既存のエントリは選択せずに
`providers.<name>.<field>` または `custom_providers.<name>.<field>` で編集できます。
`ocr config set` で新しい名前を指定する場合、先頭・末尾のドット、連続したドット、空の区切り部分、
各区切り部分の先頭・末尾の空白は使用できません。
以前の設定にこのような空白を含むキーがある場合は、空白も含めて保存されているとおりに入力してください。
ドットを含まない名前は引き続きフィールドの設定時に自動作成されます。

`ocr config unset custom_providers.<name>` では、ドットを含めて保存済みの名前全体が完全一致すると、その名前を優先します。大文字と小文字を区別しない名前全体の一致が、既存の保存済み provider の有効な補助フィールドパスと競合する場合は、曖昧として拒否します。未設定のプリセットだけでは競合するフィールドパスになりません。`providers.<name>.<field>` は常にフィールドだけを削除します。

上記の表にない provider 名はすべてカスタムとみなされ、少なくとも `url` と
`protocol` を指定する必要があります（`protocol` は `anthropic`、`openai`、
`openai-responses`、または `anthropic-bedrock`）。

Chat Completions を実装するリモートの OpenAI 互換 provider では、`protocol openai` を
使用します。`url` にはサービスのドキュメントに記載された API ルート（通常は `/v1`
で終わる URL）を指定します。OCR はリクエスト送信時に `/chat/completions` を追加します。
次の例では、OpenAI の公開 Chat Completions エンドポイントをカスタム名で登録します。

```bash
ocr config set provider                                      openai-chat-gateway
ocr config set custom_providers.openai-chat-gateway.url      https://api.openai.com/v1
ocr config set custom_providers.openai-chat-gateway.protocol openai
ocr config set custom_providers.openai-chat-gateway.model    gpt-4.1
ocr config set custom_providers.openai-chat-gateway.api_key  "$OPENAI_API_KEY"
```

他のリモート OpenAI 互換サービスでも同じフィールドを使います。`url` をサービスの
ドキュメントにある API ルートに、`model` をそのモデルカタログにある正確な ID に置き換えて
ください。選択したモデルとエンドポイントはネイティブなツール呼び出しに対応している
必要があります。OCR は Chat Completions を通じてツールを送信するためです。カスタム
provider では API key の環境変数フォールバックはないため、`api_key` を明示的に設定するか、
`api_key_cmd` を設定してください。`ocr config set provider <name>` で provider を選択すると、
アクティブな provider と OCR が使う provider 設定が変わります。

provider またはモデルが OpenAI Responses API（`/v1/responses`）を必要とする場合は、
`openai-responses` プロトコルを使用します。

```bash
ocr config set provider                                               openai-responses-gateway
ocr config set custom_providers.openai-responses-gateway.url          https://api.openai.com/v1
ocr config set custom_providers.openai-responses-gateway.protocol     openai-responses
ocr config set custom_providers.openai-responses-gateway.model        gpt-6.2-sol
ocr config set custom_providers.openai-responses-gateway.api_key      "$OPENAI_API_KEY"
```

`anthropic-bedrock` プロトコルのカスタム provider に `url` は不要です（ホストは
リージョンが決めます）。組み込みと同じ AWS フィールドを取れるので、2 つめの
リージョンやプロファイルを別エントリとして持たせられます。

```bash
ocr config set provider                                bedrock-eu
ocr config set custom_providers.bedrock-eu.protocol    anthropic-bedrock
ocr config set custom_providers.bedrock-eu.aws_region  eu-west-1
ocr config set custom_providers.bedrock-eu.aws_profile eu-profile
ocr config set custom_providers.bedrock-eu.model       eu.anthropic.claude-sonnet-5-5
```

`url` には API の Base URL または完全な `/responses` エンドポイントのどちらを指定してもよく、OCR がどちらの形式も正規化します。

Ollama で動かすローカルモデルは、ローカルの OpenAI 互換エンドポイントを
指すカスタム provider にすぎません。

```bash
ocr config set provider                          ollama
ocr config set custom_providers.ollama.url       http://127.0.0.1:11434/v1
ocr config set custom_providers.ollama.protocol  openai
ocr config set custom_providers.ollama.model     qwen3:32b
ocr config set custom_providers.ollama.api_key   ollama
```

Ollama は API key を無視しますが、カスタム provider は空でない `api_key` を
必要とします（カスタム provider には環境変数のフォールバックがありません）。
そのため任意のプレースホルダー値を設定してください。モデル自体はネイティブな
ツール呼び出しをサポートしている必要があります——選ぶ前に FAQ の
["No tool calls parsed"（ローカルモデル / Ollama）](../faq/#no-tool-calls-parsed-ollama)を
参照してください。

### タイムアウト（Timeouts）

タスクの制限時間とリクエスト単位のタイムアウトは独立しています。

- `ocr review --timeout` と `ocr scan --timeout` は並行タスクの制限時間を
  **分**単位で設定します（デフォルトは **15**、`0` でタスクの期限を無効化）。
  この時間には、タスク内のすべての LLM 呼び出し、ツール実行、再試行の待機が含まれます。
  review では effort に応じたレビューラウンド数を掛けた時間になります。
- HTTP リクエスト単位のタイムアウトは**秒**単位です（デフォルトは **300**）。
  `--timeout` を増やしても変更されず、タスクの期限を無効にしてもリクエストの
  タイムアウトは無効になりません。タスクの残り時間の方が短い場合は、その時間が優先されます。

各 LLM リクエストには HTTP タイムアウトがあり、デフォルトは **300 秒**です。
遅いローカルモデル（あるいは大きなファイル）では、それ以上の時間が必要になることがあります。
スコープの狭い順に、3 つの設定があります。

- `providers.<name>.timeout_sec` / `custom_providers.<name>.timeout_sec`
  ——provider ごと、秒単位。
- `llm.timeout_sec`——レガシーな `llm` セクション用、秒単位。
- `OCR_LLM_TIMEOUT` 環境変数——整数（秒単位）。すべての解決パスで設定ファイルの
  値を上書きします。

どちらの `timeout_sec` key も `ocr config set` で設定できます：

```json
{
  "custom_providers": {
    "ollama": {
      "url": "http://127.0.0.1:11434/v1",
      "protocol": "openai",
      "timeout_sec": 900
    }
  }
}
```

例えば、`OCR_LLM_TIMEOUT=900 ocr review --timeout 30` では、タスクの制限時間内で
単一のリクエストを最大 15 分間実行できます。この環境変数も `timeout_sec` も
設定しなければ、`--timeout 30` を指定してもリクエストは 5 分でタイムアウトします。

リクエスト単位の期限を超えると、自動的に再送せずに呼び出しを終了します。
レスポンス本文やストリームの読み取り中にタイムアウトした場合も同様です。
常に時間がかかるリクエストでは、同じ制限時間で再試行するのではなく、リクエストの
タイムアウトを延ばしてください。既存の SDK の再試行ポリシーは変わりません。
再試行可能な接続エラーや HTTP エラーに対しては、バックオフとプロバイダーの
`Retry-After` 指示に従って最大 5 回再試行します。SDK の試行ごとの期限は、
再試行の待機時間にも適用されます。キャンセルまたはタスクの期限切れにより、
リクエストと再試行の待機の両方が停止します。

診断メッセージでは `LLM request timeout`（`OCR_LLM_TIMEOUT` または provider の
`timeout_sec` を確認）と `caller deadline exceeded` を区別します。後者は呼び出し元の
処理のコンテキストの期限が切れたことを示します。review/scan タスクの期限切れなら
`--timeout` を確認してください。バックグラウンドのメモリ圧縮や `ocr llm test` などの
処理には、それぞれ独立した期限があります。

### API key をコマンドで取得する

key を設定ファイルに保存する代わりに、`api_key_cmd` で実行時にシークレット
マネージャー（1Password、`pass`、`gopass` など）から取得できます。前後の空白を
除いた 1 行の stdout が key になります。レガシーの `llm` ブロックにも同等の
`auth_token_cmd` があります。

```bash
ocr config set providers.anthropic.api_key_cmd "op read op://dev/anthropic/api-key"
```

OS 標準のキーリングも同じ方法で使えます。OS に付属するコマンドをそのまま指定
すれば、key は `config.json` ではなく Keychain や Secret Service に保存されます。

```bash
# macOS Keychain
ocr config set providers.anthropic.api_key_cmd \
  "security find-generic-password -s ocr-anthropic -w"

# Linux（Secret Service: GNOME Keyring、KWallet など）
ocr config set providers.anthropic.api_key_cmd \
  "secret-tool lookup service ocr-anthropic"
```

優先順位：静的な `api_key` が常に優先されます（両方設定されている場合はコマンドを
無視し、警告を表示します）。それ以外の場合は `api_key_cmd` を実行します。どちらも
設定されていない場合のみ、OCR は provider の環境変数にフォールバックします。

コマンドは `ocr` 実行ごとに 1 回実行され、成功する必要があります。非ゼロ終了、
空の出力、複数行の出力、64KiB を超える出力はいずれもハードエラーです（OCR が黙って
フォールバックすることはありません）。コマンドはプロンプトへの応答時間も含めて
60 秒以内に完了する必要があります。コマンドは端末の stdin と stderr を引き継ぐため、
対話的なプロンプト（pinentry、Touch ID）は表示も応答も可能です。コマンドが stdout
パイプを保持したままバックグラウンドのデーモン（`gpg-agent`、初回起動時の `op`
デーモン）を残すと、認証情報は取得できるものの `ocr` の実行ごとにパイプが閉じるのを
5 秒余分に待つことになるため、デーモンの出力をリダイレクト（`>/dev/null 2>&1`）
してください。

Windows ではコマンドは `sh` ではなく `cmd.exe` 経由で実行されるため、一方向けに
書いたコマンドは通常そのままでは移植できません。`%VAR%` と `^` は `cmd.exe` の
メタ文字であり、`$VAR` の展開や `\` によるエスケープは適用されません。引用符付きの
引数はそのまま渡されるため、`op read "op://Private/My Vault/api-key"` は記述どおりに
動作します。

この値は shell コマンドとして実行されるため、`config.json` は信頼された入力です。
自分の所有のまま、他のユーザーが書き込めない状態に保ってください（OCR は `0600`
で書き込みます）。

### 追加のリトライ対象ステータスコード

一部の LLM プロバイダーでは、レート制限に対して `403` や `400` を返すなど、
一時的なエラーを標準外の 4xx ステータスコードで表すことがあります。
`retry_codes` を使うと、OCR はこれらのリクエストに対して既存の SDK の
リトライ機構を使用します。

`retry_codes` は整数の配列です。`llm.retry_codes` または
`custom_providers.<name>.retry_codes` に設定できます。`ocr config set` では、
コードをカンマ区切りで指定します。

```bash
ocr config set llm.retry_codes 403,400
ocr config set custom_providers.my-gateway.retry_codes 403,400
```

指定できるのは 4xx の HTTP ステータスコードだけです。`408`、`409`、`429` は
SDK がすでにリトライするため、設定ファイルから読み込む際には無視されます。
`ocr config set` で指定した場合は、OCR が警告を出し、これらのコードを保存しません。
5xx のレスポンスも SDK がデフォルトでリトライするため、`retry_codes` には追加できません。

### リトライ回数

`max_retries` はレビュー全体ではなく、SDK 呼び出しごとに最初のリクエスト後の
リトライ回数を制限します。`0` から `10` までの整数を指定します（デフォルトは `5`）。
`0` はリトライを無効にし、`1` はリトライを 1 回、最初のリクエストを含めて合計 2 回まで
許可します。`retry_codes` で指定したステータスコードにも同じ上限が適用されます。
ChatGPT プラン経由の Responses リクエストは、この設定にかかわらずリトライされません。

従来の LLM エンドポイント、組み込みプロバイダー、または設定済みのカスタムプロバイダーに
上限を設定できます。

```bash
ocr config set llm.max_retries 1
ocr config set providers.openai.max_retries 1
ocr config set custom_providers.my-gateway.max_retries 1
```

リトライ回数の上限に OCR のデフォルト値を再び使うには、`5` に固定せず、保存したフィールドを削除します。
選択中のモデルを含め、ほかの設定は変わりません。組み込み、カスタムのどちらのプロバイダーでも
`providers` を使うと、名前にドットが含まれていてもエントリ全体を誤って削除せずに済みます。

```bash
ocr config unset llm.max_retries
ocr config unset providers.openai.max_retries
ocr config unset providers.my-gateway.max_retries
```

`timeout_sec`、`retry_codes`、`extra_body`、`extra_headers` も同じ書式で削除できます。
マップやリストの場合は、個々の要素ではなくフィールド全体が削除されます。

### プロンプト上限

`max_tokens` は、1 つのサブタスク（単一ファイル、または関連ファイルのまとまり）に対する
**プロンプト**（入力）上限です。組み込みテンプレートのデフォルトは `ocr review` が 200,000
トークン、`ocr scan` が 58,888 です。モデルのコンテキスト
ウィンドウに合わせて `max_tokens` を保存すれば、この上限を変更できます。

```bash
ocr config set max_tokens 400000
```

この設定は `ocr review` と `ocr scan` の両方に適用されます。保存済みの設定を
変更せずに一度だけ上書きするには `--max-tokens` を使用します。

```bash
ocr review --max-tokens 400000
ocr scan --max-tokens 120000
```

実行時のフラグは `max_tokens` より優先されます。どちらも設定されていない場合、
OCR は組み込みのタスクテンプレートのデフォルト値を使用します。この上限が制約するのは
**プロンプト**だけです。モデルの出力上限は別の `MAX_COMPLETION_TOKENS`（デフォルト
`16384`）が制御するため、`max_tokens` を上げても出力予算は一緒に広がりません。また、
実行全体のトークン使用量を制限する `--max-tokens-budget` とも独立しています。
組み込みのデフォルトに戻すには `ocr config unset max_tokens` を実行してください。

### レビューの労力プリセット（effort）

`effort` は、サブタスクごとに main ループを何ラウンド実行するかを決めます:
`low` = 1 ラウンド、`medium` = 2 ラウンド（デフォルト）、`high` = 3 ラウンド。
ラウンドが多いほど recall は上がりますが、時間とトークン消費も増えます。

```bash
ocr config set effort high     # 永続化
ocr review --effort low        # この実行のみ
ocr config unset effort        # デフォルトの medium に戻す
```

優先順位は `--effort` フラグ > 保存済みの `effort` > デフォルトの `medium` です。

### 接続性を検証する

```bash
ocr llm test
```

### 既存の環境変数を再利用する

Claude Code の `ANTHROPIC_*` や OCR 独自の `OCR_LLM_*` 環境変数をすでに
設定している場合、OCR はそれらを自動的に認識するため、設定ファイルを書く
必要はありません。

### CC-Switch を使う

[CC-Switch](https://github.com/farion1231/cc-switch) を
[ルーティングサービス](https://www.ccswitch.io/en/docs?section=proxy&item=service)
有効で使用している場合、プロバイダーの `url` をローカルプロキシに向けるだけで、
追加設定なしで利用できます：

```bash
# Claude（Anthropic 互換）
ocr config set providers.anthropic.url http://127.0.0.1:15721

# Codex / OpenAI 互換 — そのプロバイダーの url キーを設定
ocr config set providers.<name>.url http://127.0.0.1:15721/v1
```

`api_key` は任意の値で構いません。`extra_body`（およびその他のプロバイダー固有フィールド）は
引き続き有効です。

### ベンダー固有のフィールドを送信する

一部の provider は非標準のリクエストフィールド（Bedrock 風の `thinking` など）を
必要とします。`extra_body`（各リクエストにマージされます）を使えば、ソースコードを
変更せずにそれらを送信できます。

```bash
ocr config set providers.anthropic.extra_body '{"thinking":{"type":"disabled"}}'
```

### プロンプトキャッシュのセッションアフィニティ

OCR はすべての LLM 会話ごとに、レビューセッションとその中のタスクにスコープされた
プロンプトキャッシュ・アフィニティキー（`<セッションID>-<タスク種別>-<スコープハッシュ>`）を
導出します。プロンプトキャッシュはプレフィックス単位でマッチするため、会話ごとのキーは、
成長していく各会話（例：ファイルごとのレビューツールループ）を、実行全体を 1 つの
ホットキーに固定する代わりに、一貫したキャッシュノードに保ちます。キーのセッション ID
プレフィックスにより、プロバイダー側のキャッシュログを `ocr session` の記録と照合できます。

オプトインするには、プロバイダーがキーを期待する場所の `extra_headers` または
`extra_body` の値に `{ocr_session_key}` テンプレート変数を埋め込みます。OCR は
リクエストごとにその会話のキーに置換し、設定がなければ何も送信しません：

```bash
# OpenAI 形式のリクエストボディフィールドで渡す場合（例：prompt_cache_key）
ocr config set providers.openai.extra_body '{"prompt_cache_key": "{ocr_session_key}"}'

# HTTP ヘッダーで渡す場合（例：x-session-affinity）
ocr config set custom_providers.my-gateway.extra_headers "x-session-affinity={ocr_session_key}"
```

## レビュー言語を設定する

設定ファイルを変更せず、今回のレビューだけ日本語で出力するには、ファイル内の `language` を未設定または空にして次のように実行します。

```bash
OCR_LANGUAGE=Japanese ocr review
```

今後のレビューでも日本語を使う場合は、代わりに言語を保存します。

```bash
ocr config set language Japanese
```

保存した `language` が空でなければ、`OCR_LANGUAGE` より優先されます。どちらにも言語の指定がない場合、レビューコメントは英語になります。

- GitHub Actions：Action の入力に `language: Japanese` を指定します。
- GitLab CI、Bitbucket Pipelines、CodeUp CI、GitFlic CI：CI 変数に `OCR_LANGUAGE=Japanese` を設定します。GitLab の例では、旧バージョンの CLI との互換性を保つため、この値を設定ファイルにも書き込みます。
- Gerrit：サンプルが使用する OCR `1.14.0` は `OCR_LANGUAGE` を読み取りません。レビューの前に `ocr config set language Japanese` を実行してください。

## 関連項目

- [クイックスタート](../quickstart/)——最小限のセットアップと初回のレビュー。
- [CLI リファレンス](../cli-reference/)——review コマンドが受け入れる各引数。
