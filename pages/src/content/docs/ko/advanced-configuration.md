---
title: 고급 설정
---

대화형 설정: [모델 설정](../configuration/) · [공통 옵션](../cli-reference/#shared-options)

## 설정 파일과 우선순위 {#configuration-file}

`ocr config set`은 기본적으로 `~/.opencodereview/config.json`에 저장합니다. `--provider`와 `--model`은 이번 실행에만 적용됩니다.

`--provider`가 우선입니다. 지정하지 않으면 저장된 설정, `OCR_LLM_*`, Claude Code 환경 변수, 셸 설정 순서로 확인합니다. `ocr llm test`로 출처를 확인하세요.

`ocr config set effort low`로 저장하고 `ocr config unset effort`로 기본값을 복원합니다.

## 비대화형 설정 (CI / TUI가 없는 환경) {#non-interactive-setup-ci-no-tui-environments}

저장된 설정이 없는 CI에서는 주소, 토큰, 모델을 함께 설정하세요. 토큰은 CI 비밀 변수로 주입하고 엔드포인트에 맞는 프로토콜을 선택하세요.

```bash
export OCR_LLM_URL="https://api.openai.com/v1/chat/completions"
export OCR_LLM_TOKEN="$OPENAI_API_KEY"
export OCR_LLM_MODEL="gpt-4.1"
export OCR_LLM_PROTOCOL=openai
ocr llm test
```

### 기존 환경 변수 재사용 {#reuse-existing-environment-variables}

| 필드 | 설명 |
| --- | --- |
| `OCR_LLM_URL` | API 엔드포인트 |
| `OCR_LLM_TOKEN` | API key |
| `OCR_LLM_MODEL` | 모델 ID |
| `OCR_LLM_PROTOCOL` | `anthropic` / `openai` / `openai-responses` · `OCR_USE_ANTHROPIC`보다 우선. |
| `OCR_LLM_AUTH_HEADER` | Anthropic: `x-api-key` / `Authorization` |
| `OCR_LLM_EXTRA_HEADERS` | `key=value,key2=value2` |
| `OCR_LLM_TIMEOUT` | 요청 제한 시간(초). `timeout_sec`보다 우선. |
| `OCR_LANGUAGE` | `language`가 비어 있을 때의 언어. |
| `OCR_HOME` | `~/.opencodereview` · OCR이 상태를 저장하는 위치 |

Claude Code: `ANTHROPIC_BASE_URL` + `ANTHROPIC_AUTH_TOKEN` + `ANTHROPIC_MODEL`.

## 공급자별 설정 {#provider-options}

기본 공급자는 `providers.<name>`, 자체 게이트웨이는 `custom_providers.<name>`을 씁니다. 이름에 점이 있으면 먼저 공급자를 선택하세요.

### 내장 프로바이더의 Base URL 재정의 {#overriding-a-built-in-provider-s-base-url}

인증 정보와 코드가 전송되므로 신뢰하는 게이트웨이만 사용하세요. ChatGPT 엔드포인트는 변경할 수 없습니다. [ChatGPT 로그인 미리보기](../chatgpt-preview/)

```bash
ocr config set providers.openai.url https://gateway.example.com/v1
```

### 커스텀 프로바이더 {#custom-providers}

| `protocol` | API | `url` |
| --- | --- | --- |
| `openai` | Chat Completions | `https://api.openai.com/v1` |
| `openai-responses` | Responses | `https://api.openai.com/v1` |
| `anthropic` | Messages | `https://api.anthropic.com` |
| `anthropic-bedrock` | Amazon Bedrock | `aws_region` |

요청 경로가 아닌 API 루트를 입력하세요. 도구 호출을 지원하는 Ollama 예시입니다.

```bash
ocr config set provider ollama
ocr config set custom_providers.ollama.protocol openai
ocr config set custom_providers.ollama.url http://127.0.0.1:11434/v1
ocr config set custom_providers.ollama.model qwen3:32b
ocr config set custom_providers.ollama.api_key ollama
ocr llm test
```

### AWS Bedrock {#aws-bedrock}

기본 `anthropic-bedrock`은 API 키 대신 AWS 자격 증명을 사용합니다. 리전에서 사용할 수 있는 모델이나 추론 프로필을 선택하세요.

| 필드 | 의미 |
| --- | --- |
| `providers.bedrock.aws_region` | 요청을 처리할 `bedrock-runtime` 호스트의 리전. 비어 있으면 `AWS_REGION`이나 활성 프로필로 대체합니다. |
| `providers.bedrock.aws_profile` | 자격 증명을 가져올 명명 프로필. 비어 있으면 `AWS_PROFILE`이나 환경의 자격 증명 체인으로 대체합니다. |

<details>
<summary>AWS CLI · Bedrock</summary>

```bash
aws bedrock list-inference-profiles --region us-west-2
```

선택한 프로필 ID를 `BEDROCK_MODEL_ID`로 설정하세요.

```bash
ocr config set provider bedrock
ocr config set providers.bedrock.aws_region us-west-2
ocr config set model "$BEDROCK_MODEL_ID"
```

</details>

### CC-Switch 사용 {#using-cc-switch}

- Anthropic: `ocr config set providers.anthropic.url http://127.0.0.1:15721`
- OpenAI: `ocr config set providers.openai.url http://127.0.0.1:15721/v1`

## 명령으로 API 키 가져오기 {#api-key-from-a-command}

API 키 우선순위는 `api_key` → `api_key_cmd` → 기본 공급자의 환경 변수입니다. 사용자 지정 공급자는 환경 변수를 자동으로 읽지 않습니다.

셸 명령이 실행되므로 신뢰하는 설정 파일만 사용하세요. 60초 이내에 성공하고 비어 있지 않은 한 줄(최대 64 KiB)을 출력해야 합니다. 실패하면 다른 키를 시도하지 않습니다.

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

## 타임아웃 {#timeouts}

더 짧은 제한이 우선합니다. `LLM request timeout`은 `--timeout`만 늘려서는 해결되지 않습니다.

| 플래그 | 기본값 | 설명 |
| --- | --- | --- |
| `--timeout` | 15 분 | 재시도 포함 작업 단위. 리뷰 강도에 따라 15/30/45분. `0`은 제한 없음. |
| `timeout_sec` | 300 초 | 모델 요청 한 번. `0`은 기본값. |
| `OCR_LLM_TIMEOUT` | — | 공급자의 요청 제한 시간(초)을 재정의합니다. |

```bash
ocr config set providers.openai.timeout_sec 600
```

### 재시도 횟수 {#retry-attempts}

`max_retries`는 요청별 재시도 횟수(0~10, 기본 5)입니다. `0`은 재시도하지 않습니다. ChatGPT 플랜 요청과 시간 초과 요청은 재시도하지 않습니다. 모델이 느리면 `timeout_sec`를 늘리세요.

```bash
ocr config set providers.openai.max_retries 1
```

### 추가 재시도 상태 코드 {#additional-retry-status-codes}

408, 409, 429 및 5xx는 이미 재시도합니다. 공급자가 일시적 오류에 다른 4xx를 쓰는 경우에만 추가하세요.

`ocr config set custom_providers.gateway.retry_codes 400,403`

## 프롬프트 상한 {#prompt-limit}

`max_tokens`는 서브태스크별 입력 제한이며 출력이나 총비용에는 적용되지 않습니다. CLI 옵션은 이번 실행에만 우선합니다.

기본값은 `review` 200,000토큰, `scan` 58,888토큰입니다.

리뷰와 분석의 예산은 별도입니다. `0`은 무제한. 결과가 완전한지 확인하세요.

```bash
ocr review --analysis --max-tokens-budget 100000 --analysis-max-tokens-budget 30000
```

### 리뷰 강도 (effort) {#review-effort}

`low` / `medium` / `high` · [코드 리뷰](../review/#effort)

```bash
ocr review --effort high
```

## 벤더 고유 필드 전송 {#send-vendor-specific-fields}

`extra_body`는 JSON 객체, `extra_headers`는 쉼표로 구분한 `key=value`입니다. 공급자가 지원하는 필드만 쓰세요.

### 프롬프트 캐싱을 위한 세션 어피니티 {#session-affinity-for-prompt-caching}

두 필드에서 `{ocr_session_key}`를 사용하면 대화별 고정 키를 보냅니다.

```bash
ocr config set providers.openai.extra_body '{"prompt_cache_key":"{ocr_session_key}"}'
```

```bash
ocr config set custom_providers.gateway.extra_headers "x-session-affinity={ocr_session_key}"
```

## `ocr config unset` {#reset-settings}

개별 설정은 사용자 지정 공급자도 `providers.<name>.<field>`를 쓰세요. `unset custom_providers.<name>`은 항목 전체를 삭제하고 `unset provider`는 공급자와 모델 선택을 지웁니다.

`timeout_sec` · `max_retries` · `retry_codes` · `extra_body` · `extra_headers`

```bash
ocr config unset providers.openai.timeout_sec
```

## OCR이 상태를 저장하는 위치 {#where-ocr-stores-state}

시작 전에 `OCR_HOME`을 절대 경로로 지정하고 설정, 리뷰, 뷰어에 같은 디렉터리를 쓰세요. 기존 데이터는 자동 이전되지 않습니다. GitHub PR 도우미는 `OCR_HOME`을 비우거나 해제해야 합니다.

| 필드 | 설명 |
| --- | --- |
| `config.json` | [모델 설정](../configuration/) |
| `rule.json` | [리뷰 규칙](../review-rules/) |
| `sessions/` | [세션 뷰어](../viewer/) |
| `raw/` | [`OCR_RAW_LOGGING`](../telemetry/#content-logging) |

`OCR_HOME`은 프로젝트 규칙과 npm 업데이트 파일을 이동하지 않습니다. [설치](../installation/)
