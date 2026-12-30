---
title: モデル設定
---

CLI またはネイティブスキルを使う場合は一度だけ設定します。エージェントにレビューを委託する場合は不要です。 [デリゲーションモード](../integrations/delegate/)

## モデルを設定する

```bash
ocr config provider
```

プロバイダーを選択し、認証してモデルを選ぶと接続が確認されます。後からモデルを変更するには：

```bash
ocr config model
```

## 接続性を検証する {#verify-connectivity}

```bash
ocr llm test
```

[FAQ](../faq/) · [詳細設定](../advanced-configuration/)

## ChatGPT サインインのプレビュー

このプレビューでは公開 Responses API 用の組み込み `chatgpt` provider が追加されます。API key 環境変数はありません。 サインイン、同意、利用制限は[ChatGPT プレビューガイド](../chatgpt-preview/)を参照してください。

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
- GitLab CI、Bitbucket Pipelines、CodeUp CI、GitFlic CI、Azure Pipelines：CI 変数に `OCR_LANGUAGE=Japanese` を設定します。
- Gerrit：[Jenkins の例](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/Jenkinsfile)ではレビューの前に `ocr config set language Japanese` を実行します。

## 組み込み provider

`ocr llm providers` を実行すると、インストール済みの CLI が対応するプロバイダー、プロトコル、ベース URL を確認できます。表には API キーの環境変数も示します。

`providers.<name>.api_key` が未設定の場合、OCR は対応する環境変数を確認します。`chatgpt` では `ocr auth login` を使います。

<details>
<summary>プロバイダーの設定と API キーの環境変数</summary>

| 名称                  | プロトコル        | Base URL                                                             | API key 環境変数                 |
| --------------------- | ----------------- | -------------------------------------------------------------------- | -------------------------------- |
| `anthropic`           | anthropic         | `https://api.anthropic.com`                                          | `ANTHROPIC_API_KEY`              |
| `bedrock`             | anthropic-bedrock | `aws_region` から決定                                                | —（AWS 認証情報チェーン）        |
| `chatgpt`             | openai-responses  | `https://api.openai.com/v1`                                          | 該当なし（Sign in with ChatGPT） |
| `openai`              | openai            | `https://api.openai.com/v1`                                          | `OPENAI_API_KEY`                 |
| `openai-responses`    | openai-responses  | `https://api.openai.com/v1`                                          | `OPENAI_RESPONSES_API_KEY`       |
| `openrouter`          | openai            | `https://openrouter.ai/api/v1`                                       | `OPENROUTER_API_KEY`             |
| `edenai`              | openai            | `https://api.edenai.run/v3`                                          | `EDENAI_API_KEY`                 |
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
| `z-ai-coding`         | openai            | `https://open.bigmodel.cn/api/coding/paas/v4`                        | `Z_AI_CODING_API_KEY`            |
| `mimo`                | openai            | `https://api.xiaomimimo.com/v1`                                      | `MIMO_API_KEY`                   |
| `minimax`             | openai            | `https://api.minimax.io/v1`                                          | `MINIMAX_GLOBAL_API_KEY`         |
| `minimax-cn`          | openai            | `https://api.minimaxi.com/v1`                                        | `MINIMAX_API_KEY`                |
| `baidu-qianfan`       | openai            | `https://qianfan.baidubce.com/v2`                                    | `QIANFAN_API_KEY`                |
| `ollama-cloud`        | openai            | `https://ollama.com/v1`                                              | `OLLAMA_API_KEY`                 |
| `siliconflow`         | openai            | `https://api.siliconflow.com/v1`                                     | `SILICONFLOW_GLOBAL_API_KEY`     |
| `siliconflow-cn`      | openai            | `https://api.siliconflow.cn/v1`                                      | `SILICONFLOW_API_KEY`            |
| `mistral`             | openai            | `https://api.mistral.ai/v1`                                          | `MISTRAL_API_KEY`                |
| `novita`              | openai            | `https://api.novita.ai/openai`                                       | `NOVITA_API_KEY`                 |
| `xai`                 | openai            | `https://api.x.ai/v1`                                                | `XAI_API_KEY`                    |
| `litellm`             | openai            | `http://localhost:4000/v1`                                           | `LITELLM_API_KEY`                |

</details>

## プライベートゲートウェイ {#private-gateway}

プライベートゲートウェイの API ルートとモデル ID を指定します。次はツール呼び出し対応の OpenAI Chat Completions の例です。テスト前に URL とモデルを置き換えます。

```bash
ocr config set provider gateway
ocr config set custom_providers.gateway.url https://gateway.example.com/v1
ocr config set custom_providers.gateway.protocol openai
ocr config set custom_providers.gateway.model my-model
ocr config set custom_providers.gateway.api_key "$GATEWAY_API_KEY"
ocr llm test
```

[詳細設定](../advanced-configuration/) · [CLI リファレンス](../cli-reference/)
