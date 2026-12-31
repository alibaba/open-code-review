---
title: 아키텍처
---

`ocr review`는 모델을 호출하기 전에 비교 대상을 확정합니다. 관련 파일은 대화를 공유하지만 파일별로 담당 그룹은 하나뿐입니다. `ocr review --preview`로 모델 호출 없이 리뷰 범위를 확인할 수 있습니다.

## 리뷰 흐름 {#review-pipeline}

```mermaid
---
config:
  flowchart:
    rankSpacing: 24
    padding: 8
---
flowchart TD
    A["Git diff"] --> B["필터 및 규칙"]
    B --> C["그룹 병렬 처리"]
    C -.-> P["Plan"] --> M["Main"]
    C --> M
    M <--> T["도구"]
    M --> D["검토 결과 검증"]
    D --> E["Text / JSON / SARIF"]
```

## 변경 수집 및 파일 필터링 {#review-inputs}

| 리뷰 입력 | 새 쪽 | 이전 쪽 |
| --- | --- | --- |
| `--from BASE --to HEAD` | 고정된 head 커밋 | 고정된 양 끝점의 merge-base이며 대상 브랜치의 최신 커밋이 아님 |
| `--commit COMMIT` | 고정된 커밋 | 첫 번째 부모 커밋이며 병합 커밋도 동일 |
| 루트 커밋 | 고정된 커밋 | 빈 트리 |
| 작업 공간 리뷰 | 작업 공간 스냅샷 | 초기화 시 고정한 HEAD이며 부모 커밋이 아님 |
| 첫 커밋 전 작업 공간 | 작업 공간 스냅샷 | 빈 트리 |

작업 공간 리뷰는 시작 시점의 HEAD(첫 커밋 전에는 빈 트리)를 이전 쪽으로 고정하고, Git이 무시하지 않는 미추적 파일까지 포함해 새 쪽의 스냅샷을 한 번만 만듭니다. 이후 편집한 내용은 패치, 도구가 읽는 소스, 댓글의 줄 번호에 영향을 주지 않습니다. 파일을 잠그거나 감시할 필요가 없습니다. 스냅샷을 만들지 못하면 리뷰를 중단합니다. 외부 MCP 도구는 읽기 대상을 고정할 수 없어 시작하지 않습니다. HEAD의 부모는 필요하지 않으므로 HEAD를 읽을 수 있는 얕은 클론도 지원합니다.

**필터 순서가 중요합니다.** `include`는 기본 경로 및 확장자 필터를 재정의할 수 있지만 바이너리, 보호된 민감 경로, 명시적인 `exclude` 또는 diff 수집 시 이미 제외된 디렉터리에는 적용되지 않습니다. 삭제된 파일과 예산을 넘는 패치는 리뷰 대상으로 배정하지 않습니다. [리뷰 규칙](../review-rules/)을 참고하세요.

필터링 후 `selectFiles`는 hunk가 없는 Git diff를 `unchanged`로 표시합니다. 파일은 프롬프트의 변경 목록에 남습니다. OCR은 해당 파일을 제외 항목으로 기록하고 비용 추정과 리뷰를 건너뜁니다.

## 의미 기반 그룹화 및 동시 실행 {#grouping}

API와 호출부를 함께 보면 개별 diff에서는 안 보이던 불일치가 드러납니다. 반면 모든 호출부를 넣으면 핵심 코드를 담을 공간이 줄어듭니다. OCR은 경로, 소스와 테스트 쌍, diff 안의 참조를 바탕으로 파일을 묶습니다.

기본적으로 OCR은 파일이 2~3개이면 로컬에서 그룹을 정합니다. 추가와 삭제가 총 200줄 미만이면 대개 함께 검토하고, 200줄 이상이면 연관성이 높은 파일은 묶고 나머지는 개별 검토합니다. 파일이 4개 이상이고 그룹을 정하기 어려우면 `GROUPING_TASK`가 번호가 붙은 전체 파일 목록과 선택적인 변경 단서를 최대 한 번 보냅니다. 패치 본문은 보내지 않습니다.

모델 요청이 실패해도 로컬에서 최종 그룹을 결정하고 그룹당 파일 10개 제한과 프롬프트 예산을 확인합니다. `--concurrency`로 동시 실행 그룹 수(기본값 8)를 제한하며 각 그룹에는 독립된 대화가 있습니다.

각 파일의 검토는 한 그룹만 담당합니다. OCR은 로컬에서 확인한 그룹 간 관계를 바탕으로 다른 그룹의 관련 파일을 최대 2개까지 읽기 전용 컨텍스트로 제공할 수 있습니다. 이 부분은 800토큰과 프롬프트 예산의 10% 중 작은 값을 넘지 않습니다. 패치가 너무 크면 diff를 잘라 내는 대신 경로만 표시합니다. 계획 단계와 메인 검토 단계 모두 예산이 부족하면 계획 지침을 빼거나 검토를 건너뛰기 전에 이 부분부터 제거합니다. `code_comment`로 코멘트를 남기거나 다른 파일로 옮길 때는 해당 그룹이 담당하는 파일만 대상으로 삼을 수 있습니다.

## 에이전트 실행 루프 {#agent-loop}

1. **Plan** — 기본적으로 꺼져 있습니다. `--plan`을 켜면 변경 규모에 따라 그룹당 한 번 체크리스트를 요청합니다. 도구 설명만 참고하고 호출할 수 없습니다. 계획에 실패해도 리뷰는 계속됩니다.
2. **Main** — 모델은 [내장 도구](../tools/)로 근거를 수집하고 `code_comment`로 의견을 제출한 후 `task_done`으로 라운드를 종료합니다.
3. **`--effort`** — `low`, `medium`(기본값), `high`는 각각 최대 1, 2, 3회 리뷰합니다. 이후 라운드에는 계획 대신 확인된 결과를 전달합니다. 새 결과가 없으면 해당 그룹을 종료합니다.

`--max-tools`는 **한 라운드 안에서** 도구를 사용하는 턴 수를 제한합니다. 취소, 연속 3회 유효한 결과 없음, 예산 소진으로 일찍 종료될 수 있습니다. 결과가 비어 있으면 경고를 먼저 확인하세요.

## 컨텍스트와 토큰 예산 {#token-budgets}

OCR은 초기 지시를 유지하고 오래된 대화를 요약하며 최근 도구 결과가 포함된 온전한 턴을 최대한 보존합니다. 다음 기준은 제공자의 실제 집계가 아닌 로컬 추정치입니다.

| 한도 | 동작 |
|---|---|
| `--max-tokens` | 작업별 입력 한도. 출력은 `MAX_COMPLETION_TOKENS`로 별도 제한. |
| > 60% | 백그라운드 압축 시작. |
| ≥ 80% | 동기 압축 후에도 80% 이상이면 루프 중지. |
| `--max-tokens-budget` | 전체 리뷰의 입출력 합계에 대한 소프트 한도. `0`이어도 압축은 유지. |

## 의견 처리 및 결과 출력 {#findings}

에이전트가 실행되는 동안 워커가 `existing_code`를 diff와 대조합니다. 실패하면 모델에 위치를 다시 찾도록 요청할 수 있습니다. 줄 번호 `0`은 위치 미확정을 뜻합니다. 워커가 끝나면 필터가 diff와 비교하여 명백한 오탐을 제거합니다.

`--format`으로 텍스트, JSON 또는 SARIF를 선택하세요. `--analysis`는 동작과 영향을 병렬로 분석합니다(텍스트, JSON만 지원). 상태는 따로 확인하세요. [세션 뷰어](../viewer/)에서 JSONL 세션을 확인하거나 [텔레메트리](../telemetry/)로 단계를 추적하세요.

<details>
<summary>리뷰를 재개할 수 있는 조건 (<code>--resume</code>)</summary>

리뷰를 재개하면 완료된 파일의 결과를 재사용하고 나머지만 검토합니다. 선택한 변경 사항이 같고 OCR이 다음 조건을 확인할 수 있어야 합니다.

- **작업 공간**: `HEAD`와 리뷰 입력이 저장된 세션과 일치합니다.
- **커밋 또는 범위**: 비교 양쪽의 리비전이 저장된 세션과 일치합니다. 패치만 같아서는 충분하지 않습니다.

확인할 수 없다면 새 리뷰를 시작하세요.

</details>

## 핵심 모듈 {#modules}

| 소스 | 역할 |
|---|---|
| [`cmd/opencodereview`](https://github.com/alibaba/open-code-review/tree/main/cmd/opencodereview) | CLI 및 출력 |
| [`internal/diff`](https://github.com/alibaba/open-code-review/tree/main/internal/diff) | Git 비교 |
| [`internal/agent`](https://github.com/alibaba/open-code-review/tree/main/internal/agent) | 선택, 그룹화 및 배정 |
| [`internal/config/template`](https://github.com/alibaba/open-code-review/tree/main/internal/config/template) | 작업 프롬프트 및 한도 |
| [`internal/config/rules`](https://github.com/alibaba/open-code-review/tree/main/internal/config/rules) | [리뷰 규칙](../review-rules/) |
| [`internal/llmloop`](https://github.com/alibaba/open-code-review/tree/main/internal/llmloop) | 도구 루프 및 압축 |
| [`internal/tool`](https://github.com/alibaba/open-code-review/tree/main/internal/tool) | [내장 도구](../tools/) |
| [`internal/session`](https://github.com/alibaba/open-code-review/tree/main/internal/session) | 세션 저장 및 체크포인트 |

[기여하기](../contributing/) · [CLI 레퍼런스](../cli-reference/)
