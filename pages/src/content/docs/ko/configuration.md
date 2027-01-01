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
<!-- docs:provider-rows -->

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
