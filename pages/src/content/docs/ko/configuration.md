---
title: 설정
sidebar:
  order: 5
---

기본 설정 파일은 `~/.opencodereview/config.json`에 있습니다. CLI에서 영구 볼륨을 사용하려면 `OCR_HOME`에 마운트 지점의 절대 경로(예: `/data/ocr`)를 지정하세요. `ocr config`, `ocr review`, `ocr viewer`가 같은 저장 디렉터리를 사용하면 뷰어에서 저장된 세션을 읽을 수 있습니다. 저장 위치 변경은 CLI에서 지원합니다.

`ocr review`, `ocr scan`, `ocr viewer` 등의 기본 CLI 명령은 `OCR_HOME`으로 마운트된 저장소를 사용할 수 있습니다. GitHub PR 도우미를 사용하려면 `OCR_HOME`을 설정하지 않거나 비워 두세요. 사용자 지정 저장소에서 `ocr review`는 로컬 변경 사항이나 명시적인 리비전을 검토하며 PR 번호는 받지 않습니다.

설정 파일을 편집하는 방법은 세 가지입니다.

- **대화형 TUI** — `ocr config provider` / `ocr config model`. 메뉴가 안내합니다.
- **커맨드라인** — `ocr config set <key> <value>`와 `ocr config unset <key>`. 스크립트와 CI에 적합합니다.
- **직접 편집(권장하지 않음)** — JSON 파일을 직접 수정합니다(다음 `ocr config set` 기록 때 다시 포맷됩니다).

## 모델 설정 {#configuring-a-model}

### 권장: 대화형 설정 {#recommended-interactive-setup}

```bash
ocr config provider
```

내장 프로바이더나 커스텀 프로바이더를 고르고 API 키를 입력한 뒤 모델을 선택하면, 명령이 모든 값을 설정 파일에 저장하고 `ocr llm test`를 한 번 실행해 엔드포인트를 검증합니다. 나중에 모델을 바꾸려면:

```bash
ocr config model
```

### 비대화형 설정 (CI / TUI가 없는 환경) {#non-interactive-setup-ci-no-tui-environments}

`ocr config set`으로 같은 설정 파일에 기록합니다:

```bash
ocr config set provider                    anthropic
ocr config set model                       claude-opus-5-5
ocr config set providers.anthropic.api_key sk-ant-xxxxxxxxxx
```

### 내장 프로바이더 {#built-in-providers}

다음 프로바이더는 Base URL과 프로토콜이 미리 설정된 채 OCR에 내장되어 있습니다. 대부분은 API 키가 필요하며, `providers.<name>.api_key`가 비어 있으면 OCR은 해당 환경 변수로 대체합니다. `chatgpt`는 대신 `ocr auth login`이 만든 ChatGPT 자격 증명을 사용합니다.

| 이름                  | 프로토콜          | Base URL                                                             | API 키 환경 변수                 |
| --------------------- | ----------------- | -------------------------------------------------------------------- | -------------------------------- |
| `anthropic`           | anthropic         | `https://api.anthropic.com`                                          | `ANTHROPIC_API_KEY`              |
| `bedrock`             | anthropic-bedrock | `aws_region`에서 결정                                                | — (AWS 자격 증명 체인)           |
| `chatgpt`             | openai-responses  | `https://api.openai.com/v1`                                          | 해당 없음 (Sign in with ChatGPT) |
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

베이징 리전에서 Alibaba Cloud Model Studio의 Token Plan을 구독했다면 `dashscope-tokenplan`을,
싱가포르 리전에서 QwenCloud의 Token Plan을 구독했다면 `qwen-cloud`를 선택하세요.
두 프리셋 모두 `qwen4-max`를 먼저 추천합니다. `--model`로 직접 지정하면 두 플랜 모두에서
`qwen3.6-flash`를 계속 사용할 수 있으며, `qwen-cloud`에서는 `qwen3.7-max`도 사용할 수 있습니다.

모델 선택 목록에는 내장 제공자별로 현재 권장 모델 몇 개가 표시됩니다. 도구를 호출하는
GPT-6 리뷰에는 `openai-responses`를 사용하세요. [OpenAI API 배포 체크리스트](https://developers.openai.com/api/docs/guides/deployment-checklist)

내장 프로바이더의 모델 목록은 `ocr config model`에서 선택할 때 제안하는 목록이며
`--model`을 제한하지 않습니다. 지정한 모델이 내장 목록과
`providers.<name>.models` 모두에 없으면 OCR은 stderr에 경고를 출력합니다.
모델의 유효성은 요청을 보낼 때 프로바이더가 확인합니다. 사용자 정의 프로바이더에는
기존 `--model` 검증 규칙이 적용됩니다.

`minimax`와 `minimax-cn`의 새 모델 선택에서는 `MiniMax-M4`, `MiniMax-M3`,
`MiniMax-M3.1-Flash` 순으로 추천합니다. OCR은 저장된 모델과 명시적으로 지정한 이전 모델 또는
사용자 정의 모델 ID를 계속 허용합니다. 게이트웨이는 자체 모델 ID를 사용하므로,
MiniMax 직접 연결용 ID가 게이트웨이에서도 제공된다는 의미는 아닙니다.

기본 요청은 `thinking`과 `reasoning_effort`를 생략하여
[MiniMax API 기본값](https://platform.minimax.io/docs/api-reference/text-openai-api)을 사용합니다.
M4와 Flash는 adaptive thinking이 필수이며 effort 기본값은 `max`입니다. `extra_body`에서
`thinking: {"type":"adaptive"}`와 `low`, `medium`, `high`, `xhigh`, `max` 중 하나의
`reasoning_effort`를 명시할 수 있습니다. M3는 `thinking: {"type":"disabled"}`도
지원합니다. 저장된 `extra_body`는 유지되므로 M4 또는 Flash로 전환하기 전에 thinking을
비활성화하는 설정을 제거하세요.

## ChatGPT 로그인 미리보기

이 미리보기는 공개 Responses API용 내장 `chatgpt` provider를 추가합니다. API 키 환경 변수는 없습니다. 로그인, 동의 및 사용 제한은 [ChatGPT 미리보기 안내](../chatgpt-preview/)를 참조하세요.

`ocr config set`으로 provider와 선택적 요청 필드를 설정합니다. `ocr llm models`에서 모델을 선택하거나 모델 slug를 직접 지정할 수 있습니다.

```bash
ocr auth login --provider chatgpt
ocr config set provider chatgpt
ocr config set providers.chatgpt.model <model-slug>
ocr config set providers.chatgpt.extra_body '{"reasoning":{"effort":"low"}}'
ocr llm test
```

계정별 목록에 없는 모델도 명시하면 전송됩니다. `extra_body`는 `reasoning`, `text`, `prompt_cache_key`만 받으며 엔드포인트, 프로토콜, 자격 증명 재정의는 거부됩니다.

### 내장 프로바이더의 Base URL 재정의 {#overriding-a-built-in-provider-s-base-url}

모든 내장 프로바이더에는 미리 설정된 Base URL이 있습니다(위 표 참고). 내장 프로바이더를 다른 엔드포인트로 보내려면 `providers.<name>.url`을 설정합니다(예: 자체 호스팅 LiteLLM 게이트웨이는 미리 설정된 기본값 `http://localhost:4000/v1`에 있는 경우가 드뭅니다):

`chatgpt` 미리보기는 예외입니다. 공개 엔드포인트는 고정되어 있으며 URL 재정의를 거부합니다.

```bash
ocr config set provider                   litellm
ocr config set model                      openai/gpt-5.5
ocr config set providers.litellm.api_key  "$LITELLM_API_KEY"
ocr config set providers.litellm.url      https://gateway.internal:8000/v1
```

설정한 `url`이 미리 설정된 Base URL보다 우선합니다. `providers.<name>.url`이 비어 있으면(또는 지우면) OCR은 기본값으로 돌아가므로, 엔드포인트가 다를 때만 설정하면 됩니다.

### AWS Bedrock {#aws-bedrock}

`bedrock`은 기본 `anthropic-bedrock` 프로토콜에서 `anthropic`과 같은 Messages API를 사용하지만, 요청에 API 키를 싣는 대신 표준 AWS 자격 증명 체인으로 SigV4 서명을 하며 호스트는 리전이 결정합니다. 설정할 `api_key`가 없고, 서명을 대신할 키도 받지 않습니다:

```bash
ocr config set provider                      bedrock
ocr config set model                         us.anthropic.claude-sonnet-5-5
ocr config set providers.bedrock.aws_region  us-west-2
ocr config set providers.bedrock.aws_profile example-profile
```

OpenAI 호환 게이트웨이에 연결하려고 `providers.bedrock.protocol`을 `openai`로 설정했다면, `providers.bedrock.url`에 게이트웨이 URL을 설정하고 `providers.bedrock.api_key` 또는 `providers.bedrock.api_key_cmd`로 게이트웨이의 API 키를 제공하세요. `ocr config provider`에서 모델을 변경해도 저장된 API 키는 유지됩니다.

| 필드                            | 의미                                                                                                  |
| ------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `providers.bedrock.aws_region`  | 요청을 처리할 `bedrock-runtime` 호스트의 리전. 비어 있으면 `AWS_REGION`이나 활성 프로필로 대체합니다. |
| `providers.bedrock.aws_profile` | 자격 증명을 가져올 명명 프로필. 비어 있으면 `AWS_PROFILE`이나 환경의 자격 증명 체인으로 대체합니다.   |

두 필드 모두 선택 사항이며, 비워 두면 다른 AWS 도구와 마찬가지로 표준 체인이 결정합니다. 값을 고정해 두면 `AWS_PROFILE`을 먼저 내보내지 않아도 실행을 재현할 수 있는데, 기본 프로필이 다른 CI 러너에서 특히 유용합니다.

모델 식별자는 계정 **과** 리전 단위로 정해지므로 OCR이 제공하는 목록은 닫힌 집합이 아니라 출발점입니다. 목록에 없더라도 계정에서 유효한 추론 프로필 ID나 애플리케이션 추론 프로필 ARN이면 그대로 받습니다. 계정에서 무엇을 쓸 수 있는지는 `aws bedrock list-inference-profiles --region <region>`으로 확인하세요. 최신 계열에서는 `-v1:0` 같은 버전 접미사가 유효하지 않습니다.

기본 `anthropic-bedrock` 프로토콜에서는 리전이 호스트를 결정하므로, `ocr llm test`는 URL 대신 리전과 프로필을 표시합니다:

```
Source: provider:bedrock
Region: us-east-1
Profile: example-profile
Model:  us.anthropic.claude-sonnet-5-5
✓ Connection test successful
```

Bedrock은 `llm.protocol`이나 `OCR_LLM_PROTOCOL`로는 사용할 수 **없습니다**. 이 블록은 URL 하나와 토큰 하나를 기술하는 구조라 리전이나 프로필을 담을 자리가 없고, bedrock은 이 블록이 담는 두 값 중 어느 것도 쓰지 않습니다. 그래서 이 조합은 받아들인 뒤 무시하는 대신 거부합니다.

### 프로바이더 이름 매칭 {#provider-name-matching}

읽기, 선택, 필드 수정 시 해당 프로바이더 설정 섹션에서 저장된 키를 해석합니다.

- 대소문자까지 정확히 일치하는 키가 우선합니다. 정확한 일치가 없으면 대소문자를 무시한 일치가 하나뿐일 때 저장된 키와 표기를 유지합니다.
- 저장된 일치 항목이 없으면 기존 생성/찾을 수 없음 규칙을 따릅니다. 내장 프로바이더 설정을 처음 저장할 때는 레지스트리 표기(`openai`)를, 새 커스텀 프로바이더는 입력한 표기(`My-Gateway`)를 사용합니다.
- 여러 항목이 일치하면 저장된 표기를 정확히 입력하세요. 예를 들어 이전 `OpenAI`와 `openai` 항목이 함께 있으면 `OPENAI`는 이름을 정렬해 모호성 오류를 보고하고 설정 쓰기나 모델 요청 전에 중단합니다. 커스텀 프로바이더에도 같은 규칙이 적용됩니다.

항목을 읽거나 선택하거나 수정하는 것은 이름 변경이 아닙니다. OCR은 키를 조용히 마이그레이션하거나 병합하지 않으며 모델 ID도 변경하지 않습니다. 커스텀 프로바이더를 명시적으로 생성하거나 이름을 바꿀 때는 대소문자를 무시한 다른 프로바이더와의 충돌을 거부합니다. 두 작업 모두에서 내장 이름은 예약되어 있습니다.

TUI의 Official 탭은 프리셋마다 한 행만 표시하며 이전 저장 키마다 별도 행을 표시하지 않습니다. 대소문자만 다른 이전 내장 항목 사이를 전환하려면 `ocr config set provider <name>`에 저장된 표기를 정확히 입력하세요.

### 커스텀 프로바이더 {#custom-providers}

`mimo-v2.6-flash`, `foo.api_key`처럼 점이 포함된 이름을 사용할 수 있습니다. 새로운 이름에 점이 있다면 필드를 설정하기 전에 `ocr config set provider <name>`으로 생성하고 선택하세요. 이 명령은 현재 프로바이더를 변경합니다. 기존 항목은 선택하지 않고도 `providers.<name>.<field>` 또는 `custom_providers.<name>.<field>`로 수정할 수 있습니다. `ocr config set`으로 새 이름을 지정할 때는 이름의 처음이나 끝에 점을 쓰거나 점을 연속해서 쓸 수 없습니다. 점으로 구분된 각 부분은 비어 있거나 앞뒤에 공백이 있어서는 안 됩니다. 기존 키에 이런 공백이 있다면 공백까지 포함해 저장된 그대로 입력하세요. 점이 없는 이름은 필드 설정 시 계속 자동으로 생성됩니다.

`ocr config unset custom_providers.<name>`에서는 점을 포함한 저장된 전체 이름이 정확히 일치하면 이를 우선합니다. 대소문자를 무시한 전체 이름 일치가 이미 저장된 프로바이더의 유효한 보조 필드 경로와 경합하면 모호한 것으로 거부합니다. 설정되지 않은 프리셋만으로는 경합하는 필드 경로가 되지 않습니다. `providers.<name>.<field>`는 항상 필드만 삭제합니다.

위 표에 없는 프로바이더 이름은 커스텀으로 취급하며 최소한 `url`과 `protocol`을 지정해야 합니다(`protocol`은 `anthropic`, `openai`, `openai-responses`, `anthropic-bedrock` 중 하나):

Chat Completions를 구현하는 원격 OpenAI 호환 프로바이더는 `protocol openai`를 사용합니다.
`url`에는 서비스 문서에 나온 API 루트를 지정하며, 보통 `/v1`로 끝납니다. OCR은 요청을 보낼
때 `/chat/completions`를 뒤에 추가합니다. 다음 예시는 OpenAI의 공개 Chat Completions
엔드포인트를 커스텀 이름으로 등록합니다.

```bash
ocr config set provider                                      openai-chat-gateway
ocr config set custom_providers.openai-chat-gateway.url      https://api.openai.com/v1
ocr config set custom_providers.openai-chat-gateway.protocol openai
ocr config set custom_providers.openai-chat-gateway.model    gpt-4.1
ocr config set custom_providers.openai-chat-gateway.api_key  "$OPENAI_API_KEY"
```

다른 원격 OpenAI 호환 서비스도 같은 필드를 사용합니다. `url`은 서비스 문서의 API 루트로,
`model`은 해당 서비스 모델 카탈로그의 정확한 ID로 바꾸세요. 선택한 모델과 엔드포인트는
네이티브 도구 호출을 지원해야 합니다. OCR이 Chat Completions를 통해 도구를 보내기
때문입니다. 커스텀 프로바이더는 API 키를 환경 변수에서 자동으로 가져오지 않으므로
`api_key`를 명시적으로 설정하거나 `api_key_cmd`를 구성하세요. `ocr config set provider <name>`으로
프로바이더를 선택하면 활성 프로바이더와 OCR이 사용하는 프로바이더 설정이 바뀝니다.

프로바이더나 모델이 OpenAI Responses API(`/v1/responses`)를 요구하면 `openai-responses`를 사용합니다:

```bash
ocr config set provider                                               openai-responses-gateway
ocr config set custom_providers.openai-responses-gateway.url          https://api.openai.com/v1
ocr config set custom_providers.openai-responses-gateway.protocol     openai-responses
ocr config set custom_providers.openai-responses-gateway.model        gpt-6.2-sol
ocr config set custom_providers.openai-responses-gateway.api_key      "$OPENAI_API_KEY"
```

`anthropic-bedrock` 프로토콜을 쓰는 커스텀 프로바이더는 호스트를 리전이 결정하므로 `url`이 필요 없고, 내장 프로바이더와 같은 AWS 필드를 받습니다. 두 번째 리전이나 프로필에 별도 항목을 주려면 이렇게 합니다:

```bash
ocr config set provider                                bedrock-eu
ocr config set custom_providers.bedrock-eu.protocol    anthropic-bedrock
ocr config set custom_providers.bedrock-eu.aws_region  eu-west-1
ocr config set custom_providers.bedrock-eu.aws_profile eu-profile
ocr config set custom_providers.bedrock-eu.model       eu.anthropic.claude-sonnet-5-5
```

`url`은 API Base URL이든 전체 `/responses` 엔드포인트든 상관없습니다. OCR이 어느 쪽이든 정규화합니다.

Ollama로 서빙하는 로컬 모델도 로컬 OpenAI 호환 엔드포인트를 가리키는 커스텀 프로바이더일 뿐입니다:

```bash
ocr config set provider                          ollama
ocr config set custom_providers.ollama.url       http://127.0.0.1:11434/v1
ocr config set custom_providers.ollama.protocol  openai
ocr config set custom_providers.ollama.model     qwen3:32b
ocr config set custom_providers.ollama.api_key   ollama
```

Ollama는 API 키를 무시하지만 커스텀 프로바이더에는 비어 있지 않은 `api_key`가 필요하므로(커스텀 프로바이더에는 환경 변수 대체가 없음) 아무 자리 표시자 값이나 설정하세요. 모델 자체는 네이티브 도구 호출을 지원해야 합니다. 모델을 고르기 전에 FAQ의 ["No tool calls parsed" (local models / Ollama)](../faq/#no-tool-calls-parsed-local-models-ollama)를 참고하세요.

### 타임아웃 {#timeouts}

태스크 타임아웃과 개별 요청 타임아웃은 서로 독립적입니다:

- `ocr review --timeout`과 `ocr scan --timeout`은 동시 실행 태스크의 시간 예산을
  **분** 단위로 설정합니다(기본값 **15**, `0`이면 태스크 기한을 비활성화).
  이 예산에는 태스크의 모든 LLM 호출, 도구 실행, 재시도 대기가 포함됩니다.
  review에서는 effort의 리뷰 라운드 수만큼 예산을 늘립니다.
- 개별 HTTP 요청 타임아웃은 **초** 단위입니다(기본값 **300**).
  `--timeout`을 늘려도 요청 타임아웃은 바뀌지 않으며, 태스크 기한을 비활성화해도
  요청 타임아웃은 비활성화되지 않습니다. 태스크의 남은 예산이 더 짧으면 그 예산이 우선합니다.

LLM 요청마다 HTTP 타임아웃이 있으며 기본값은 **300초**입니다. 느린 로컬 모델(또는 큰 파일)에는 더 필요할 수 있습니다. 범위가 좁은 것부터 세 가지 설정이 있습니다:

- `providers.<name>.timeout_sec` / `custom_providers.<name>.timeout_sec` — 프로바이더별, 초 단위.
- `llm.timeout_sec` — 레거시 `llm` 섹션용, 초 단위.
- `OCR_LLM_TIMEOUT` 환경 변수 — 정수 초. 모든 해석 경로에서 설정 파일 값보다 우선합니다.

두 `timeout_sec` 키 모두 `ocr config set`으로 설정할 수 있습니다:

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

예를 들어 `OCR_LLM_TIMEOUT=900 ocr review --timeout 30`은 태스크 예산 내에서
개별 요청을 최대 15분까지 허용합니다. 이 환경 변수나 `timeout_sec`를 설정하지 않으면
`--timeout 30`을 지정해도 요청은 5분 후에 타임아웃됩니다.

개별 요청 기한이 만료되면 요청을 자동으로 다시 보내지 않고 호출을 종료합니다.
응답 본문이나 스트림을 읽는 도중 타임아웃된 경우도 마찬가지입니다. 지속적으로 느린
요청은 같은 제한 시간으로 재시도하기보다 요청 타임아웃을 늘려야 합니다.
기존 SDK 재시도 정책은 바뀌지 않습니다. 재시도 가능한 연결 및 HTTP 오류는 백오프와
프로바이더의 `Retry-After` 지시에 따라 최대 5회 재시도합니다. SDK의 각 시도 기한은
재시도 대기 시간에도 적용됩니다. 취소되거나 태스크 기한이 만료되면 요청과 재시도 대기가
모두 중단됩니다.

진단 메시지는 `LLM request timeout`(`OCR_LLM_TIMEOUT` 또는 프로바이더의 `timeout_sec` 확인)과
`caller deadline exceeded`를 구분합니다. 후자는 호출한 작업의 컨텍스트 기한이 만료되었다는
뜻입니다. review/scan 태스크 기한이 만료된 경우에는 `--timeout`을 확인하세요.
백그라운드 메모리 압축이나 `ocr llm test` 같은 다른 작업에는 각각 독립적인 기한이 있습니다.

### 명령으로 API 키 가져오기 {#api-key-from-a-command}

키를 설정 파일에 저장하는 대신 `api_key_cmd`가 실행 시점에 비밀 관리자(1Password, `pass`, `gopass` 등)에서 가져옵니다. 앞뒤 공백을 제거한 한 줄짜리 stdout이 키가 됩니다. 레거시 `llm` 블록에서는 같은 옵션을 `auth_token_cmd`로 사용할 수 있습니다.

```bash
ocr config set providers.anthropic.api_key_cmd "op read op://dev/anthropic/api-key"
```

OS 키링도 이미 설치된 도구를 통해 같은 방식으로 동작하므로, 키가 `config.json`이 아니라 Keychain이나 Secret Service에 남습니다:

```bash
# macOS Keychain
ocr config set providers.anthropic.api_key_cmd \
  "security find-generic-password -s ocr-anthropic -w"

# Linux (Secret Service: GNOME Keyring, KWallet 등)
ocr config set providers.anthropic.api_key_cmd \
  "secret-tool lookup service ocr-anthropic"
```

우선순위: 정적 `api_key`가 항상 이깁니다(둘 다 설정하면 명령은 무시되고 경고가 출력됩니다). 그다음 `api_key_cmd`가 실행되며, 둘 다 없을 때만 OCR이 프로바이더의 환경 변수로 대체합니다.

명령은 `ocr` 실행마다 한 번 돌고 반드시 성공해야 합니다. 0이 아닌 종료 코드, 빈 출력, 여러 줄 출력, 64KiB 초과 출력은 하드 에러입니다(OCR은 조용히 대체하지 않습니다). 프롬프트에 응답하는 시간을 포함해 60초 안에 끝나야 합니다. 명령은 터미널의 stdin과 stderr를 물려받으므로 대화형 프롬프트(pinentry, Touch ID)가 표시되고 응답할 수 있습니다. 명령이 stdout 파이프를 잡고 있는 백그라운드 데몬(`gpg-agent`, 최초 실행 시의 `op` 데몬)을 남기면 자격 증명은 도착하지만 `ocr` 실행마다 그 파이프가 닫히길 기다리며 5초씩 멈춥니다. 데몬의 출력을 리다이렉트(`>/dev/null 2>&1`)하면 대기가 사라집니다.

Windows에서는 명령이 `sh`가 아니라 `cmd.exe`로 실행되므로 한쪽용으로 작성한 명령이 다른 쪽에서 그대로 돌지 않는 경우가 많습니다. `%VAR%`와 `^`는 `cmd.exe` 메타 문자이고, `$VAR` 확장과 `\` 이스케이프는 거기서 적용되지 않습니다. 따옴표로 감싼 인자는 그대로 전달되므로 `op read "op://Private/My Vault/api-key"`는 그대로 동작합니다.

값이 셸 명령으로 실행되므로 `config.json`은 신뢰된 입력입니다. 소유자를 본인으로 유지하고 다른 사용자가 쓸 수 없게 하세요(OCR은 `0600` 권한으로 기록합니다).

### 추가 재시도 상태 코드 {#additional-retry-status-codes}

일부 LLM 프로바이더는 일시적 오류에 비표준 4xx 상태 코드를 사용합니다. 예를 들어 레이트 리밋에 `403`이나 `400`을 반환하기도 합니다. `retry_codes`를 설정하면 OCR이 기존 SDK 재시도 메커니즘으로 이런 요청을 재시도합니다.

`retry_codes`는 정수 배열이며 `llm.retry_codes` 또는 `custom_providers.<name>.retry_codes`로 설정할 수 있습니다. `ocr config set`을 쓸 때는 코드를 쉼표로 구분해 전달합니다:

```bash
ocr config set llm.retry_codes 403,400
ocr config set custom_providers.my-gateway.retry_codes 403,400
```

4xx HTTP 상태 코드만 허용됩니다. `408`, `409`, `429`는 SDK가 이미 재시도합니다. 설정 파일에서 읽을 때 이런 중복 코드는 무시되며, `ocr config set`으로 전달하면 OCR이 경고를 출력하고 저장 값에서 제외합니다. 5xx 응답은 모두 SDK가 이미 재시도하므로 `retry_codes`에 추가할 수 없습니다.

### 재시도 횟수 {#retry-attempts}

`max_retries`는 전체 리뷰가 아니라 각 SDK 호출에서 최초 요청 이후의 재시도 횟수를 제한합니다.
`0`부터 `10`까지의 정수를 지정하며 기본값은 `5`입니다. `0`은 재시도를 비활성화하고,
`1`은 한 번만 재시도하므로 최초 요청을 포함해 최대 두 번 시도합니다.
`retry_codes`에 지정한 상태 코드에도 같은 제한이 적용됩니다. ChatGPT 요금제로 보내는
Responses 요청은 이 설정과 관계없이 재시도하지 않습니다.

기존 LLM 엔드포인트, 내장 프로바이더 또는 이미 설정한 커스텀 프로바이더에 상한을 지정할 수 있습니다:

```bash
ocr config set llm.max_retries 1
ocr config set providers.openai.max_retries 1
ocr config set custom_providers.my-gateway.max_retries 1
```

재시도 횟수 상한에 OCR의 기본값을 다시 적용하려면 `5`로 고정하지 말고 저장된 필드를 삭제하세요.
선택한 모델을 비롯한 다른 설정은 그대로 유지됩니다. 내장 프로바이더와 커스텀 프로바이더 모두
`providers`를 사용하면 이름에 점이 있어도 항목 전체를 실수로 삭제하는 일을 피할 수 있습니다.

```bash
ocr config unset llm.max_retries
ocr config unset providers.openai.max_retries
ocr config unset providers.my-gateway.max_retries
```

같은 구문으로 `timeout_sec`, `retry_codes`, `extra_body`, `extra_headers`도 삭제할 수 있습니다.
맵이나 목록의 경우 개별 요소가 아니라 필드 전체가 삭제됩니다.

### 프롬프트 상한 {#prompt-limit}

`max_tokens`는 서브태스크 하나(파일 하나 또는 관련된 파일 묶음)에 대한 **프롬프트**(입력) 상한입니다. 내장 템플릿의 기본값은 `ocr review` 200,000토큰, `ocr scan` 58,888토큰입니다. 컨텍스트 윈도가 다른 모델에서는 `max_tokens`를 저장해 바꿉니다:

```bash
ocr config set max_tokens 400000
```

이 설정은 `ocr review`와 `ocr scan` 모두에 적용됩니다. 저장된 설정을 바꾸지 않고 일회성으로 재정의하려면 `--max-tokens`를 사용합니다:

```bash
ocr review --max-tokens 400000
ocr scan --max-tokens 400000
```

실행별 플래그가 `max_tokens`보다 우선하고, 둘 다 없으면 OCR은 내장 작업 템플릿 기본값을 사용합니다. 이 상한은 모델의 **출력** 상한(`MAX_COMPLETION_TOKENS`, 두 템플릿 모두 `16384`)이나 실행 전체 토큰 사용량을 제한하는 `--max-tokens-budget`과는 별개입니다. `ocr config unset max_tokens`로 내장 기본값을 복원합니다.

### 리뷰 강도 (effort) {#review-effort}

`effort`는 서브태스크마다 리뷰를 몇 라운드 돌릴지 정합니다. `low` = 1라운드, `medium`(기본값) = 2라운드, `high` = 3라운드입니다. 라운드가 늘어나면 더 많은 문제를 찾지만 비용도 그만큼 늘어납니다.

```bash
ocr config set effort high
ocr config unset effort      # 기본값 medium으로 복귀
```

`--effort low|medium|high`는 한 번의 실행에 한해 저장된 값을 재정의합니다.

### 연결 검증 {#verify-connectivity}

```bash
ocr llm test
```

### 기존 환경 변수 재사용 {#reuse-existing-environment-variables}

Claude Code의 `ANTHROPIC_*` 또는 OCR 자체의 `OCR_LLM_*` 환경 변수를 이미 설정해 두었다면 OCR이 자동으로 인식합니다. 설정 파일이 필요 없습니다.

### CC-Switch 사용 {#using-cc-switch}

[CC-Switch](https://github.com/farion1231/cc-switch)를 [라우팅 서비스](https://www.ccswitch.io/en/docs?section=proxy&item=service)와 함께 사용 중이라면, 프로바이더 `url`을 로컬 프록시로 향하게 하면 됩니다. 다른 설정은 필요 없습니다:

```bash
# Claude (Anthropic 호환)
ocr config set providers.anthropic.url http://127.0.0.1:15721

# Codex / OpenAI 호환 — 해당 프로바이더의 url 키를 설정
ocr config set providers.<name>.url http://127.0.0.1:15721/v1
```

`api_key`는 아무 값이어도 됩니다. `extra_body`(및 다른 프로바이더별 필드)는 평소처럼 적용됩니다.

### 벤더 고유 필드 전송 {#send-vendor-specific-fields}

일부 프로바이더는 비표준 요청 필드를 요구합니다(Bedrock 스타일의 `thinking` 등). 소스를 고치지 않고 보내려면 모든 요청에 병합되는 `extra_body`를 사용합니다:

```bash
ocr config set providers.anthropic.extra_body '{"thinking":{"type":"disabled"}}'
```

### 프롬프트 캐싱을 위한 세션 어피니티 {#session-affinity-for-prompt-caching}

OCR은 LLM 대화마다 리뷰 세션과 그 안의 작업 범위로 한정된 프롬프트 캐시 어피니티 키(`<session-id>-<task-type>-<scope-hash>`)를 만듭니다. 프롬프트 캐시는 접두사로 매칭되므로, 대화별 키는 실행 전체를 핫 키 하나에 고정하는 대신 늘어나는 각 대화(파일 하나의 리뷰 도구 루프 등)를 일관된 캐시 노드에 붙잡아 둡니다. 세션 ID 접두사 덕분에 프로바이더 쪽 캐시 로그를 `ocr session` 기록과 대조할 수 있습니다.

사용하려면 프로바이더가 키를 기대하는 자리의 `extra_headers`나 `extra_body` 값에 `{ocr_session_key}` 템플릿 변수를 넣습니다. OCR이 요청마다 해당 대화의 키로 치환하며, 넣지 않으면 아무것도 보내지 않습니다:

```bash
# OpenAI 스타일 요청 본문 필드로 전달(예: prompt_cache_key)
ocr config set providers.openai.extra_body '{"prompt_cache_key": "{ocr_session_key}"}'

# HTTP 헤더로 전달(예: x-session-affinity)
ocr config set custom_providers.my-gateway.extra_headers "x-session-affinity={ocr_session_key}"
```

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
- GitLab CI, Bitbucket Pipelines, CodeUp CI, GitFlic CI: CI 변수 `OCR_LANGUAGE=Japanese`를 설정하세요. GitLab 예제는 이전 CLI 버전과의 호환성을 위해 이 값을 설정 파일에도 저장합니다.
- Gerrit: 예제에서 사용하는 OCR `1.14.0`은 `OCR_LANGUAGE`를 읽지 않습니다. 리뷰 전에 `ocr config set language Japanese`를 실행하세요.

## 관련 문서 {#see-also}

- [빠른 시작](../quickstart/) — 최소 설정과 첫 리뷰.
- [CLI 레퍼런스](../cli-reference/) — review 명령이 받는 모든 플래그.
