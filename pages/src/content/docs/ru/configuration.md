---
title: Настройка модели
---

Для CLI и нативного навыка настройте модель один раз. При делегировании агенту настройка не нужна. [Режим делегирования](../integrations/delegate/)

## Настройка модели {#configuring-a-model}

```bash
ocr config provider
```

Выберите провайдера, пройдите авторизацию и выберите модель. OCR проверит соединение. Чтобы сменить модель:

```bash
ocr config model
```

## Проверка подключения {#verify-connectivity}

```bash
ocr llm test
```

[FAQ](../faq/) · [Расширенные настройки](../advanced-configuration/)

## Предварительная версия входа через ChatGPT

В предварительной версии добавлен встроенный провайдер `chatgpt` для публичного API Responses. Переменной окружения API-ключа нет. Условия входа, согласия и использования описаны в [руководстве по предварительной версии ChatGPT](../chatgpt-preview/).

## Настройка языка ревью {#configuring-the-review-language}

Чтобы получить комментарии на японском только для одного ревью, не меняя файл конфигурации, оставьте параметр `language` в файле незаданным или пустым:

```bash
OCR_LANGUAGE=Japanese ocr review
```

Если для последующих ревью нужен русский язык, сохраните его в файле конфигурации:

```bash
ocr config set language Russian
```

Непустое значение `language` в файле имеет приоритет над `OCR_LANGUAGE`. Если язык не указан ни там, ни там, комментарии будут на английском.

- GitHub Actions: задайте входной параметр `language: Japanese`.
- GitLab CI, Bitbucket Pipelines, CodeUp CI и GitFlic CI: задайте переменную CI `OCR_LANGUAGE=Japanese`.
- Gerrit: в [примере для Jenkins](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/Jenkinsfile) перед проверкой выполните `ocr config set language Japanese`.

## Встроенные провайдеры {#built-in-providers}

Команда `ocr llm providers` показывает провайдеров, протоколы и базовые URL установленной версии CLI. В таблице также указаны переменные окружения для ключей API.

Если `providers.<name>.api_key` не задан, OCR проверяет соответствующую переменную окружения. Для `chatgpt` используйте `ocr auth login`.

<details>
<summary>Настройки провайдеров и переменные окружения для ключей API</summary>

| Имя                   | Протокол          | Базовый URL                                                          | Переменная окружения для API-ключа    |
| --------------------- | ----------------- | -------------------------------------------------------------------- | ------------------------------------- |
| `anthropic`           | anthropic         | `https://api.anthropic.com`                                          | `ANTHROPIC_API_KEY`                   |
| `bedrock`             | anthropic-bedrock | определяется `aws_region`                                            | — (цепочка учётных данных AWS)        |
| `chatgpt`             | openai-responses  | `https://api.openai.com/v1`                                          | не применяется (Sign in with ChatGPT) |
| `openai`              | openai            | `https://api.openai.com/v1`                                          | `OPENAI_API_KEY`                      |
| `openai-responses`    | openai-responses  | `https://api.openai.com/v1`                                          | `OPENAI_RESPONSES_API_KEY`            |
| `openrouter`          | openai            | `https://openrouter.ai/api/v1`                                       | `OPENROUTER_API_KEY`                  |
| `edenai`              | openai            | `https://api.edenai.run/v3`                                          | `EDENAI_API_KEY`                      |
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
| `z-ai-coding`         | openai            | `https://open.bigmodel.cn/api/coding/paas/v4`                        | `Z_AI_CODING_API_KEY`                 |
| `mimo`                | openai            | `https://api.xiaomimimo.com/v1`                                      | `MIMO_API_KEY`                        |
| `minimax`             | openai            | `https://api.minimax.io/v1`                                          | `MINIMAX_GLOBAL_API_KEY`              |
| `minimax-cn`          | openai            | `https://api.minimaxi.com/v1`                                        | `MINIMAX_API_KEY`                     |
| `baidu-qianfan`       | openai            | `https://qianfan.baidubce.com/v2`                                    | `QIANFAN_API_KEY`                     |
| `ollama-cloud`        | openai            | `https://ollama.com/v1`                                              | `OLLAMA_API_KEY`                      |
| `siliconflow`         | openai            | `https://api.siliconflow.com/v1`                                     | `SILICONFLOW_GLOBAL_API_KEY`          |
| `siliconflow-cn`      | openai            | `https://api.siliconflow.cn/v1`                                      | `SILICONFLOW_API_KEY`                 |
| `mistral`             | openai            | `https://api.mistral.ai/v1`                                          | `MISTRAL_API_KEY`                     |
| `novita`              | openai            | `https://api.novita.ai/openai`                                       | `NOVITA_API_KEY`                      |
| `xai`                 | openai            | `https://api.x.ai/v1`                                                | `XAI_API_KEY`                         |
| `litellm`             | openai            | `http://localhost:4000/v1`                                           | `LITELLM_API_KEY`                     |

</details>

## Частные шлюзы {#private-gateway}

Укажите корневой адрес API и ID модели своего шлюза. Пример для OpenAI Chat Completions с вызовами инструментов. Замените адрес и модель перед проверкой.

```bash
ocr config set provider gateway
ocr config set custom_providers.gateway.url https://gateway.example.com/v1
ocr config set custom_providers.gateway.protocol openai
ocr config set custom_providers.gateway.model my-model
ocr config set custom_providers.gateway.api_key "$GATEWAY_API_KEY"
ocr llm test
```

[Расширенные настройки](../advanced-configuration/) · [Справочник CLI](../cli-reference/)
