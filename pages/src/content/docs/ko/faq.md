---
title: FAQ
---

## 설정과 시작 {#configuration-startup}

### `no valid LLM endpoint configured` {#no-valid-llm-endpoint-configured}

터미널에서 `ocr config provider`를 실행하세요. 에이전트의 모델을 사용하려면 위임 모드를 선택하세요. [모델 설정](../configuration/) · [위임 모드](../integrations/delegate/)

### `ocr llm test`가 엉뚱한 출처를 가리킬 때 {#ocr-llm-test-shows-the-wrong-source}

`Source`를 확인하세요. 저장된 공급자가 엔드포인트 환경 변수보다 우선합니다. 일회성 변경은 `--provider`를 쓰세요. [고급 설정](../advanced-configuration/#configuration-file)

### `ocr llm test`에서 401 / 403이 날 때 {#401-403-from-ocr-llm-test}

선택한 공급자의 인증 정보, 만료 여부와 모델 권한을 확인하세요. 채팅이 아닌 로컬에서 다시 설정하세요.

```bash
ocr llm test
```

### `not a git repository` {#not-a-git-repository}

Git 저장소 안에서 실행하거나 `--repo /path/to/repo`를 지정하세요.

### "No tool calls parsed" (로컬 모델 / Ollama) {#no-tool-calls-parsed-local-models-ollama}

모델과 엔드포인트가 기본 도구 호출을 지원하는지 확인하세요. 로컬 모델이 느리면 시간 제한을 확인하세요. [고급 설정](../advanced-configuration/#timeouts)

## 필터링과 규칙 {#filtering-rules}

### 제 파일이 리뷰되지 않습니다 {#my-file-isn-t-being-reviewed}

같은 명령에 `--preview`를 붙여 모델 호출 없이 제외 사유를 확인하세요. 최근 커밋 예시:

```bash
ocr review --commit HEAD --preview
```

[리뷰 규칙](../review-rules/#how-files-are-filtered)

### 제가 만든 규칙이 안 걸립니다 {#my-custom-rule-isn-t-firing}

`Source`와 `Pattern`을 확인하세요. 첫 일치 규칙을 사용하므로 구체적인 경로를 먼저 배치하세요.

```bash
ocr rules check src/api/user.go
```

## 리뷰 {#reviews}

### 코멘트가 하나도 없는 파일, 정말 리뷰된 건가요? {#a-file-shows-zero-comments-was-it-actually-reviewed}

`ocr viewer`의 세션에서 **Files Reviewed**를 확인하세요. 검토한 파일에도 댓글이 없을 수 있습니다. [세션 뷰어](../viewer/)

### 토큰 임계값 초과 {#token-threshold-exceeded}

큰 변경을 작은 커밋으로 나누거나 생성 파일을 제외하세요. 한도를 올리기 전에 범위를 줄이세요.

### 리뷰 계획 수립을 켜려면 어떻게 해야 하나요? {#how-do-i-enable-review-planning}

리뷰 계획 수립은 기본적으로 꺼져 있습니다. `ocr review --plan`을 사용하면 OCR이 그룹별로 계획이 필요한지 판단합니다. 이 옵션은 이번 리뷰에만 적용됩니다.

### "Max tool requests reached" {#max-tool-requests-reached}

도구 호출 한도에 도달했습니다. `--max-tools`를 늘리기 전에 반복되는 오류를 확인하세요. [세션 뷰어](../viewer/)

### 결과가 있는데 왜 실패하나요? {#some-sub-agents-fail-why-is-the-exit-code-non-zero}

시간 초과나 공급자 오류로 일부 변경이 누락될 수 있습니다. 재시도 전에 경고와 `manifest.coverage.failed`를 확인하세요. [종료 코드](../cli-reference/#exit-codes)

## 출력과 연동 {#output-integration}

### `--audience agent`인데도 진행 상황이 찍힙니다 {#audience-agent-still-has-progress-lines}

`--audience agent`는 진행 표시만 숨기며 stderr 오류는 표시합니다. JSON만 저장하려면:

```bash
ocr review --audience agent --format json -o review.json
```

### `comments: []` {#json-output-is-filesreviewed-0-comments}

`skipped`는 검토하지 않았다는 뜻입니다. `complete`면 대상 파일을 검토했지만 문제가 보고되지 않았습니다. [JSON](../cli-reference/#json)

### 세션 JSONL은 어디에 있나요? {#where-do-session-jsonls-live}

`<OCR_HOME>/sessions/` (`~/.opencodereview/sessions/`) · [고급 설정](../advanced-configuration/)

## 성능과 비용 {#performance-cost}

### 토큰이 어디에 얼마나 쓰였는지 어떻게 알 수 있나요? {#how-can-i-tell-what-tokens-cost-what}

`ocr viewer` → **Token Usage** · [세션 뷰어](../viewer/) · [텔레메트리](../telemetry/)

### LLM 호출을 어떻게 줄이나요? {#how-do-i-reduce-llm-calls}

생성 파일을 제외하고 빠른 확인에는 `--effort low`를 쓰세요. 큰 변경은 토큰 예산을 설정하고 결과가 완전한지 확인하세요. [고급 설정](../advanced-configuration/)

```bash
ocr review --effort low --exclude '**/generated/**'
```

## 개인정보와 보안 {#privacy-security}

### OCR이 제 코드를 어딘가로 보내나요? {#does-ocr-send-my-code-anywhere}

`review`는 변경과 관련 코드를, `scan`은 전체 파일을 공급자에게 보냅니다. 위임은 에이전트 모델을 사용합니다. 로컬 로그에도 코드가 포함될 수 있습니다. [텔레메트리](../telemetry/#content-logging)

### LLM에 보내기 전에 비밀 값을 가릴 수 있나요? {#can-i-redact-secrets-before-they-re-sent-to-the-llm}

OCR은 파일의 비밀 정보를 자동으로 가리지 않습니다. 보내기 전에 변경 사항과 관련 문맥에서 삭제하고 공개 이슈에 민감한 로그를 올리지 마세요.

## 기타 {#misc}

### 변경 로그는 어디에 있나요? {#where-s-the-changelog}

[GitHub Releases](https://github.com/alibaba/open-code-review/releases)

### 어떻게 제거하나요? {#how-do-i-uninstall}

[설치](../installation/) · [고급 설정](../advanced-configuration/)
