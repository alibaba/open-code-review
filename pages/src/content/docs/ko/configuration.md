---
title: 모델 설정
---

CLI 또는 기본 스킬은 한 번만 설정하세요. 에이전트에 리뷰를 위임하면 모델 설정이 필요 없습니다. [위임 모드](../integrations/delegate/)

## 모델 설정 {#configuring-a-model}

```bash
ocr config provider
```

공급자를 선택하고 인증한 뒤 모델을 선택하면 연결을 확인합니다. 나중에 모델을 바꾸려면 다음을 실행하세요.

```bash
ocr config model
```

## 연결 검증 {#verify-connectivity}

```bash
ocr llm test
```

[FAQ](../faq/) · [고급 설정](../advanced-configuration/)

## ChatGPT 로그인 미리보기

이 미리보기는 공개 Responses API용 내장 `chatgpt` provider를 추가합니다. API 키 환경 변수는 없습니다. 로그인, 동의 및 사용 제한은 [ChatGPT 미리보기 안내](../chatgpt-preview/)를 참조하세요.

## 리뷰 언어 설정 {#configuring-the-review-language}

설정 파일을 바꾸지 않고 이번 리뷰만 일본어로 받으려면 파일의 `language` 값을 지정하지 않거나 비워 둔 상태에서 다음 명령을 실행하세요.

```bash
OCR_LANGUAGE=Japanese ocr review
```

이후 리뷰에서도 한국어를 사용하려면 대신 언어를 설정 파일에 저장하세요.

```bash
ocr config set language Korean
```

저장된 `language` 값이 비어 있지 않으면 `OCR_LANGUAGE`보다 우선합니다. 둘 다 지정하지 않으면 리뷰 댓글은 영어로 작성됩니다.

- GitHub Actions: Action 입력에 `language: Japanese`를 지정하세요.
- GitLab CI, Bitbucket Pipelines, CodeUp CI, GitFlic CI, Azure Pipelines: CI 변수 `OCR_LANGUAGE=Japanese`를 설정하세요.
- Gerrit: [Jenkins 예제](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/Jenkinsfile)에서는 리뷰 전에 `ocr config set language Japanese`를 실행하세요.

## 내장 프로바이더 {#built-in-providers}

`ocr llm providers`로 설치된 CLI의 제공자, 프로토콜, 기본 URL을 확인하세요. 아래 표에는 API 키 환경 변수도 나와 있습니다.

`providers.<name>.api_key`가 설정되지 않으면 OCR이 해당 환경 변수를 확인합니다. `chatgpt`는 `ocr auth login`으로 로그인하세요.

<details>
<summary>제공자 설정 및 API 키 환경 변수</summary>

| 이름                  | 프로토콜          | Base URL                                                             | API 키 환경 변수                 |
| --------------------- | ----------------- | -------------------------------------------------------------------- | -------------------------------- |
| `anthropic`           | anthropic         | `https://api.anthropic.com`                                          | `ANTHROPIC_API_KEY`              |
| `bedrock`             | anthropic-bedrock | `aws_region`에서 결정                                                | — (AWS 자격 증명 체인)           |
| `chatgpt`             | openai-responses  | `https://api.openai.com/v1`                                          | 해당 없음 (Sign in with ChatGPT) |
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

## 비공개 게이트웨이 {#private-gateway}

비공개 게이트웨이의 API 루트와 모델 ID를 지정하세요. 아래는 도구 호출을 지원하는 OpenAI Chat Completions 예시입니다. 테스트 전에 URL과 모델을 바꾸세요.

```bash
ocr config set provider gateway
ocr config set custom_providers.gateway.url https://gateway.example.com/v1
ocr config set custom_providers.gateway.protocol openai
ocr config set custom_providers.gateway.model my-model
ocr config set custom_providers.gateway.api_key "$GATEWAY_API_KEY"
ocr llm test
```

[고급 설정](../advanced-configuration/) · [CLI 레퍼런스](../cli-reference/)
