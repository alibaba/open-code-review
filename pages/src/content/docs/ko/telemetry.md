---
title: 텔레메트리
---

텔레메트리는 **기본적으로 꺼져 있습니다**. 여러 리뷰의 시간, 토큰 사용량, 오류를 추적하려면 OpenTelemetry를 켜세요. 한 번의 리뷰는 `ocr viewer`의 **Token Usage**에서 확인할 수 있습니다.

## 켜기 및 끄기 {#enabling-telemetry}

기본 콘솔 내보내기는 표준 출력에 기록합니다. 수집기 주소가 이미 설정된 경우 해당 주소로 보냅니다.

```bash
OCR_ENABLE_TELEMETRY=1 ocr review --commit HEAD
```

계속 사용하려면 `ocr config set telemetry.enabled true`를 실행하세요. 끌 때는 환경 변수도 해제하세요.

```bash
unset OCR_ENABLE_TELEMETRY
ocr config set telemetry.enabled false
```

## OTLP 수집기 연결 {#endpoint-format}

주소 설정 후 텔레메트리도 켜세요. HTTP 기본 URL에는 `/v1/traces`와 `/v1/metrics`가 추가됩니다. gRPC는 경로 없이 지정합니다. `https://`와 `host:port`는 TLS, `http://`는 평문입니다.

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_SERVICE_NAME=open-code-review
export OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
ocr review --commit HEAD
```

<details>
<summary>OTLP/gRPC</summary>

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_SERVICE_NAME=open-code-review
export OTEL_EXPORTER_OTLP_PROTOCOL=grpc
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4317
ocr review --commit HEAD
```

</details>

| 필드 | 기본값 | 설명 |
| --- | --- | --- |
| `telemetry.enabled` | `false` | `OCR_ENABLE_TELEMETRY=1` |
| `telemetry.exporter` | `console` | `console` / `otlp` |
| `telemetry.otlp_endpoint` | — | `OTEL_EXPORTER_OTLP_ENDPOINT` → `otlp` |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `grpc` | `grpc` (4317) · `http/protobuf`, `http/json` (4318) |
| `OTEL_SERVICE_NAME` | `open-code-review` | `service.name` |
| `OTEL_METRICS_EXPORTER` | — | `none`: 트레이스만 |

## 무엇이 나가나 {#what-gets-exported}

모델별 사용량은 `ocr.llm.tokens_used`, 소요 시간은 `ocr.review.duration_seconds`, 상태별 요청 수는 `ocr.llm.requests_total`로 확인하세요.

### 메트릭 {#metrics}

<details>
<summary>Metric · 레이블</summary>

| 메트릭 | 종류 | 단위 | 레이블 |
| --- | --- | --- | --- |
| `ocr.review.duration_seconds` | 히스토그램 | `s` | — |
| `ocr.files_reviewed_total` | 카운터 | — | — |
| `ocr.comments_generated_total` | 카운터 | — | — |
| `ocr.llm.requests_total` | 카운터 | — | `model`, `status`(`ok` / `error`) |
| `ocr.llm.request_duration_seconds` | 히스토그램 | `s` | `model` |
| `ocr.llm.tokens_used` | 카운터 | — | `model`, `type`(지금은 언제나 `total`) |
| `ocr.tool.calls_total` | 카운터 | — | `tool.name`, `status`(`ok` / `error`), `task.type`(`review` / `scan` / `analysis`) |
| `ocr.tool.execution_duration_seconds` | 히스토그램 | `s` | `tool.name`, `task.type`(`review` / `scan` / `analysis`) |

</details>

### 스팬 {#spans}

<details>
<summary>Span · 주요 속성</summary>

| 스팬 | 주요 속성 |
| --- | --- |
| `review.run` | `error`(실행이 실패했을 때 설정됨) |
| `diff.parse` | `files.changed`, `lines.inserted`, `lines.deleted` |
| `subtask.execute.group.<group-key>` | `group.label`, `group.file_count`, `lines.changed`, `lines.changed.max_file` |
| `main.loop` | `group.label`, `round` |
| `llm.request` | `llm.model`, `llm.duration_ms`, `llm.total_tokens`, `llm.status` |
| `tool.execute.<tool-name>` | `tool.name`, `tool.duration_ms`, `tool.status` |
| `event.review.started` | `file.count`, `review.count`, `repo.dir` |
| `event.review.skipped` | `reason`(`too_large` / `snapshot_size_limit` / `unchanged` / `deleted` / `no_supported_files`), `file.count`, `too_large.count`(토큰 한도 초과), `not_captured.count`(워크스페이스 스냅샷 생성 시 크기 제한 초과), `unchanged.count` |
| `event.grouping.skipped` | `strategy`, `file.count`, `lines.changed`, `threshold.files`, `threshold.lines` |
| `event.plan.skipped` | `group.label`, `group.file_count`, `lines.changed`, `lines.changed.max_file`, `threshold`, `threshold.group` |
| `event.plan.failed` | `group.label`, `message` |
| `event.token.threshold.exceeded` | `group.label`, `tokens`, `max_tokens`, `round` |
| `event.subtask.error` | `group.label`, `error` |

</details>

### 이벤트 {#events}

<details>
<summary>event.*</summary>

| 이벤트 | 뜻 |
| --- | --- |
| `review.started` | diff를 다 읽어 리뷰할 파일이 몇 개인지 알게 됐습니다. |
| `no.files.changed` | diff를 풀어 보니 파일이 하나도 없었습니다. |
| `review.skipped` | 선택 결과 리뷰할 파일이 남지 않았습니다. 토큰 한도 초과와 스냅샷 크기 제한 초과가 모두 발생하면 `reason`에는 `too_large`가 우선 표시됩니다. 두 사유의 파일 수는 따로 집계합니다. |
| `grouping.skipped` | 로컬에서 그룹화했습니다. `strategy`는 `bundle_all`, `per_file` 또는 혼합 그룹의 경우 `local`입니다. 단일 파일은 항상 `per_file`이며 터미널에 출력하지 않습니다. |
| `plan.skipped` | `--plan`으로 계획 수립을 켰지만 이 그룹에서는 건너뛰었습니다. |
| `plan.failed` | plan 단계에서 오류가 나 main 루프가 계획 없이 돌았습니다. |
| `token.threshold.exceeded` | 프롬프트 토큰이 `MAX_TOKENS`(입력 상한)의 80%를 넘어 그룹을 건너뛰었습니다. |
| `subtask.error` | 그룹별 서브태스크에서 오류가 났습니다. 스팬 상태 `Error`와 함께 나옵니다. |

</details>

## 콘텐츠 로깅 {#content-logging}

텔레메트리에는 모델 이름, 저장소 경로와 오류가 포함되지만 프롬프트와 응답 본문은 포함되지 않습니다. `telemetry.content_logging`과 `OCR_CONTENT_LOGGING`은 예약된 설정입니다. 로컬 세션에는 코드가 포함될 수 있습니다. [세션 뷰어](../viewer/)

> 원본 HTTP 로그는 별도이며 기본적으로 꺼져 있습니다. `OCR_RAW_LOGGING=1`은 헤더를 가리지만 재시도를 포함한 요청과 응답 본문은 그대로 저장합니다. 파일 접근을 제한하고 디버깅 후 변수를 해제하세요.

`~/.opencodereview/raw/<encoded-repo>/<session-id>.jsonl` · `OCR_HOME`

## 문제 해결 {#troubleshooting}

트레이스가 없으면 활성화 여부, 프로토콜, 포트, TLS를 확인하고 `service.name=open-code-review`를 검색하세요. 메트릭만 없으면 수집기 파이프라인과 `OTEL_METRICS_EXPORTER`를 확인하세요.

[고급 설정](../advanced-configuration/) · [OpenTelemetry](https://opentelemetry.io/docs/collector/)
