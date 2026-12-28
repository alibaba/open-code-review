---
title: Model Configuration
---

Connect a model once to use the CLI or the native skill. If your coding agent performs the review itself, skip provider setup. [Delegation Mode](../integrations/delegate/)

## Configuring a model

```bash
ocr config provider
```

Choose a provider, authenticate and select a model. OCR checks the connection. To switch models later:

```bash
ocr config model
```

## Verify connectivity

```bash
ocr llm test
```

[FAQ](../faq/) · [Advanced Configuration](../advanced-configuration/)

## Sign in with ChatGPT preview

This preview adds the `chatgpt` built-in provider for the public Responses API. It has no API-key environment variable. See the [ChatGPT preview guide](../chatgpt-preview/) for sign-in, consent and usage restrictions.

To [pin a review to a ChatGPT registration](../chatgpt-preview/#accounts-and-sign-out), set `expected_chatgpt_registration` to the active registration ID at the top level of your private `config.json`. Both reviews and scans check this setting for the current run. Only `review --resume` checks the saved binding.

## Configuring the review language

To request Japanese for one review without changing the config file, leave
`language` unset or empty in that file:

```bash
OCR_LANGUAGE=Japanese ocr review
```

Alternatively, save a language for future reviews:

```bash
ocr config set language Chinese
```

A non-empty saved `language` takes precedence over `OCR_LANGUAGE`. If neither
supplies a language, review comments default to English.

- GitHub Actions: set the Action input `language: Japanese`.
- GitLab CI, Bitbucket Pipelines, CodeUp CI and GitFlic CI: set the CI variable `OCR_LANGUAGE=Japanese`. The GitLab example also writes it to the config file for compatibility with older CLI versions.
- Gerrit: the example pins OCR `1.14.0`, which does not read `OCR_LANGUAGE`. Use `ocr config set language Japanese` before the review.

## Built-in providers

The following providers ship with OCR, with the Base URL and protocol
preset. Most require an API key. If `providers.<name>.api_key` is unset,
OCR falls back to the corresponding environment variable. The `chatgpt`
provider instead uses the ChatGPT credentials created by `ocr auth login`.

| Name                  | Protocol          | Base URL                                                             | API key env var                       |
| --------------------- | ----------------- | -------------------------------------------------------------------- | ------------------------------------- |
| `anthropic`           | anthropic         | `https://api.anthropic.com`                                          | `ANTHROPIC_API_KEY`                   |
| `bedrock`             | anthropic-bedrock | derived from `aws_region`                                            | — (AWS credential chain)              |
| `chatgpt`             | openai-responses  | `https://api.openai.com/v1`                                          | not applicable (Sign in with ChatGPT) |
| `openai`              | openai            | `https://api.openai.com/v1`                                          | `OPENAI_API_KEY`                      |
| `openai-responses`    | openai-responses  | `https://api.openai.com/v1`                                          | `OPENAI_RESPONSES_API_KEY`            |
| `openrouter`          | openai            | `https://openrouter.ai/api/v1`                                       | `OPENROUTER_API_KEY`                  |
| `gemini`              | openai            | `https://generativelanguage.googleapis.com/v1beta/openai`            | `GEMINI_API_KEY`                      |
| `dashscope`           | openai            | `https://dashscope.aliyuncs.com/compatible-mode/v1`                  | `DASHSCOPE_API_KEY`                   |
| `dashscope-tokenplan` | openai            | `https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1` | `DASHSCOPE_TOKENPLAN_KEY`             |
| `qwen-cloud`          | openai            | `https://token-plan.maas.qwencloudapi.com/compatible-mode/v1`        | `QWEN_CLOUD_API_KEY`                  |
| `volcengine`          | openai            | `https://ark.cn-beijing.volces.com/api/v3`                           | `ARK_API_KEY`                         |
| `deepseek`            | openai            | `https://api.deepseek.com`                                           | `DEEPSEEK_API_KEY`                    |
| `tencent-tokenhub`    | openai            | `https://tokenhub.tencentmaas.com/v1`                                | `TENCENT_TOKENHUB_API_KEY`            |
| `hy-tokenplan`        | openai            | `https://tokenhub.tencentmaas.com/plan/v3`                           | `TENCENT_HUNYUAN_TOKENPLAN_KEY`       |
| `iflytek`             | openai            | `https://spark-api-open.xf-yun.com/v1`                               | `SPARK_API_KEY`                       |
| `kimi`                | openai            | `https://api.moonshot.cn/v1`                                         | `MOONSHOT_API_KEY`                    |
| `kimi-global`         | openai            | `https://api.moonshot.ai/v1`                                         | `MOONSHOT_GLOBAL_API_KEY`             |
| `z-ai`                | openai            | `https://open.bigmodel.cn/api/paas/v4`                               | `Z_AI_API_KEY`                        |
| `mimo`                | openai            | `https://api.xiaomimimo.com/v1`                                      | `MIMO_API_KEY`                        |
| `minimax`             | openai            | `https://api.minimax.io/v1`                                          | `MINIMAX_GLOBAL_API_KEY`              |
| `minimax-cn`          | openai            | `https://api.minimaxi.com/v1`                                        | `MINIMAX_API_KEY`                     |
| `baidu-qianfan`       | openai            | `https://qianfan.baidubce.com/v2`                                    | `QIANFAN_API_KEY`                     |
| `siliconflow`         | openai            | `https://api.siliconflow.com/v1`                                     | `SILICONFLOW_GLOBAL_API_KEY`          |
| `siliconflow-cn`      | openai            | `https://api.siliconflow.cn/v1`                                      | `SILICONFLOW_API_KEY`                 |
| `novita`              | openai            | `https://api.novita.ai/openai`                                       | `NOVITA_API_KEY`                      |
| `xai`                 | openai            | `https://api.x.ai/v1`                                                | `XAI_API_KEY`                         |

## Private gateways {#private-gateway}

For a private gateway, use its API root and exact model ID. This example assumes OpenAI Chat Completions with tool calling. Replace the URL and model before testing.

```bash
ocr config set provider gateway
ocr config set custom_providers.gateway.url https://gateway.example.com/v1
ocr config set custom_providers.gateway.protocol openai
ocr config set custom_providers.gateway.model my-model
ocr config set custom_providers.gateway.api_key "$GATEWAY_API_KEY"
ocr llm test
```

[Advanced Configuration](../advanced-configuration/) · [CLI Reference](../cli-reference/)
