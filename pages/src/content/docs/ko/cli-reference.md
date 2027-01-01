---
title: CLI 레퍼런스
---

## 명령 요약 {#command-summary}

[공통 옵션](#shared-options) · [JSON](#json) · [종료 코드](#exit-codes)

| 명령 | 하는 일 |
| --- | --- |
| [`ocr review`](#ocr-review) | Git 변경 사항 리뷰 |
| [`ocr scan`](#ocr-scan) | 전체 파일 검사 |
| [`ocr session`](#ocr-session) | 리뷰 조회, 비교, 내보내기, 삭제 |
| [`ocr viewer`](#ocr-viewer) | 세션 뷰어 |
| [`ocr rules`](#ocr-rules) | 리뷰 규칙 |
| [`ocr config`](#ocr-config) | 모델 설정 |
| [`ocr auth`](#ocr-auth) | ChatGPT 로그인 미리보기 |
| [`ocr llm`](#ocr-llm) | 공급자 목록 및 연결 테스트 |
| [`ocr delegate`](#ocr-delegate) | 위임 모드 |
| [`ocr completion`](#ocr-completion) | Bash, Zsh, Fish, PowerShell |
| [`ocr version`](#ocr-version) | 버전, 커밋, 플랫폼, 빌드 날짜, GitHub URL을 출력합니다. |

## 전역 플래그 {#global-flags}

`ocr <명령> --help`로 지원 옵션을 확인하세요. `--color`는 `auto`(기본), `always`, `never` 중 선택합니다. 자동 모드는 파이프와 파일에서 색상을 끕니다.

## `ocr review` {#ocr-review}

`ocr review [flags]` · `ocr r` · [코드 리뷰](../review/) · [공통 옵션](#shared-options)

리비전을 생략하면 시작 시점의 스테이징된 변경, 스테이징되지 않은 변경, 무시되지 않은 새 파일을 리뷰합니다. 이후 편집은 제외됩니다. 커밋과 범위는 함께 지정할 수 없습니다.

| 플래그 | 기본값 | 설명 |
| --- | --- | --- |
| `--commit <sha>` `-c` | — | 리뷰할 단일 커밋(부모 커밋과의 diff). |
| `--from <ref>` | — | 비교 기준 브랜치 또는 리비전. |
| `--to <ref>` | `HEAD` | `--from` 필수. 분기 후 커밋한 변경만 포함. |
| `--background-file <path>` `-B` | — | 저장소 루트 기준. `--background`보다 우선. |
| `--effort <level>` | `medium` | `low`, `medium`, `high` 순으로 최대 1, 2, 3회. |
| `--plan` | `false` | 이번 리뷰에서 필요한 그룹에만 계획 수립을 허용합니다. |
| `--no-filter` | `false` | 서브태스크별 댓글 필터링 생략. |
| `--analysis` | 꺼짐 | [동작 및 영향 보고서](../review/#analysis) (`text`, `json`) |
| `--analysis-max-tokens-budget <n>` | `0`(무제한) | 분석 전용 소프트 토큰 한도. |

**함께 사용 불가:** `--analysis` + (`--preview`, `--resume`, `--format sarif`)

<details>
<summary>워크스페이스 모드(기본값) · .gitignore · MCP</summary>

작업 공간에서는 MCP를 시작하지 않습니다. 8 MiB를 넘는 새 파일은 미리 보기에서 `snapshot_size_limit`을 확인하세요. 충돌을 해결한 후 재시도하세요. 커밋과 범위에서는 대상 `.gitignore`가 변경 목록만 거릅니다. 분석의 경로 읽기를 막으려면 `--exclude`를 사용하세요.

</details>

## `ocr scan` {#ocr-scan}

`ocr scan [flags]` · `ocr s` · [전체 파일 스캔](../scan/) · [공통 옵션](#shared-options)

| 플래그 | 기본값 | 설명 |
| --- | --- | --- |
| `--path <list>` | 저장소 전체 | 루트 기준 경로를 쉼표로 구분. 없는 경로는 오류. |
| `--batch <strategy>` | `by-language` | `none`, `by-language`, `by-directory` |
| `--no-plan` | `false` | 파일별 계획 생략. |
| `--no-dedup` | `false` | 배치 내 중복 제거 생략. |
| `--no-summary` | `false` | 프로젝트 요약 생략. |

```bash
ocr scan --path src,lib --preview
```

## 공통 옵션 (`review`, `scan`) {#shared-options}

### 범위 및 규칙 {#modes}

| 플래그 | 기본값 | 설명 |
| --- | --- | --- |
| `--repo <path>` | 현재 디렉터리 | Git 저장소 루트. |
| `--rule <path>` | — | 커스텀 JSON 리뷰 규칙 파일 경로. 프로젝트 수준과 전역 `rule.json`을 덮어씁니다. |
| `--exclude <patterns>` | — | 쉼표로 구분한 패턴을 `rule.json` 제외 목록에 추가. |
| `--background <text>` `-b` | — | 이번 작업의 배경 정보. |
| `--preview` `-p` | `false` | 모델 호출 없이 파일과 제외 사유 표시. SARIF 불가. |
| `--resume <session-id>` | — | 호환 세션 재개. `--preview`와 함께 사용 불가. |

### 모델 및 리소스 한도 {#per-run-llm-selection}

| 플래그 | 기본값 | 설명 |
| --- | --- | --- |
| `--provider <name>` | — | 이 실행에 쓸 프로바이더를 고릅니다. `providers`와 `custom_providers` 양쪽의 이름을 모두 받습니다. |
| `--model <name>` | — | 이번 실행에만 모델 지정. |
| `--concurrency <n>` | `8` | 병렬로 리뷰할 서브태스크의 최대 개수. |
| `--max-git-procs <n>` | `16` | 리뷰와 분석의 동시 Git 프로세스 한도. |
| `--timeout <minutes>` | `15` | 서브태스크별 분 단위. 리뷰는 설정 라운드 수를 곱함. `0`은 무제한. |
| `--max-tools <n>` | `review` 100 / `scan` 60 | 서브태스크별 도구 호출 라운드. `0` 기본값, `1`~`49`는 `50`. |
| `--max-tokens <n>` | `review` 200000 / `scan` 58888 | 서브태스크별 입력 토큰 한도. `0` 설정값 또는 기본값. |
| `--max-tokens-budget <n>` | `0`(무제한) | 총 입출력 소프트 한도. 일부 결과만 반환될 수 있음. |

[고급 설정](../advanced-configuration/)

### 중단된 리뷰 이어서 하기 {#resuming-interrupted-reviews}

기존 범위와 입력을 유지하세요(스캔은 `--path` 포함). 변경 사항이 달라지면 새로 시작하세요. 리뷰 재개 시 공급자나 모델을 바꾸려면 `--provider` 또는 `--model`을 명시하세요.

```bash
ocr session list
ocr review --from main --resume <session-id>
```

## 출력 {#output}

| 플래그 | 기본값 | 설명 |
| --- | --- | --- |
| `--format <fmt>` `-f` | `text` | `text`, `json`, `sarif` (SARIF 2.1.0) |
| `--audience <who>` | `human` | `human`은 진행 상황 표시(JSON/SARIF는 stderr). `agent`는 형식 변경 없이 진행 숨김. |
| `--output <path>` `-o` | stdout | 색상 없는 UTF-8 파일. `-`는 표준 출력. |

### JSON {#json}

```bash
ocr review --format json --audience agent -o review.json
```

최종 보고서는 JSON 객체 하나입니다. `comments`가 비어도 완료를 뜻하지 않습니다. `status`와 `summary.files_reviewed`를 확인하세요. 건너뛴 경우 `summary`나 `manifest`가 없을 수 있습니다. 미리 보기는 형식이 다릅니다.

| 필드 | 설명 |
| --- | --- |
| `status` | `complete`, `partial`, `failed`, `skipped`. `manifest`가 없으면 `success`, `completed_with_warnings`, `completed_with_errors`. |
| `comments[]` | `path`, `start_line`, `end_line`, `content` · 선택: `severity`, `category`, `existing_code`, `suggestion_code` |
| `summary` | `files_reviewed`, `comments`, `input_tokens`, `output_tokens`, `total_tokens`, `cache_read_tokens`, `cache_write_tokens`, `elapsed`, `budget_exceeded` |
| `manifest.coverage` | `selected`, `completed`, `reused`, `failed`, `excluded`, `waived` |
| `tool_calls` | `total`, `by_tool`, `failure`, `failure_by_tool`, `failure_details` |
| `session_id`, `resume` | `--resume <session-id>` · `resumed_from`, `reused_files`, `rerun_files`, `previous_model`, `current_model` |
| `llm`, `trace_id` | `llm.model`, `llm.provider` · OpenTelemetry |
| `groups`, `project_summary` | 리뷰 그룹과 선택적 스캔 요약. |
| `message`, `warnings`, `retry_report` | 요약, 미완료 작업 및 재시도. |
| `analysis`, `analysis_meta` | `--analysis` → `schema_version`, `review_status`, `analysis` (Markdown), `analysis_raw`, `analysis_meta.execution_status`, `analysis_meta.usage`, `analysis_meta.elapsed` |

### 종료 코드 (`ocr review`) {#exit-codes}

| 코드 | 뜻 |
| --- | --- |
| `0` | 결과 유무와 무관하게 완료, 건너뜀 또는 예산으로 인한 부분 완료. |
| `1` | 실패 또는 시간 초과, 공급자, 설정 오류로 미완료. 일부 결과가 있을 수 있음. |

엄격한 CI에서는 `status`가 `complete`이고 `tool_calls.failure_by_tool.code_comment`가 0이거나 없는지 확인하세요. 심각도는 별도로 확인하세요. 분석 실패는 리뷰 종료 코드에 영향을 주지 않습니다.

## `ocr session` {#ocr-session}

| 명령 | 별칭 | 하는 일 |
| --- | --- | --- |
| [`ocr session list`](#ocr-session-list) | `ocr sessions list`, `ocr session ls` | 저장된 리뷰 세션을 나열합니다. |
| [`ocr session show <id>`](#ocr-session-show) | `ocr sessions show <id>` | 세션 하나와 파일별 체크포인트를 살펴봅니다. |
| [`ocr session comments <id>`](#ocr-session-comments) | `ocr sessions comments <id>` | 세션에 기록된 리뷰 코멘트를 출력합니다. |
| [`ocr session compare <before> <after>`](#ocr-session-compare) | `ocr session diff <before> <after>` | 두 세션의 지적을 비교합니다: 새로 생긴 것, 남아 있는 것, 해결된 것, 리뷰하지 않은 것. |
| [`ocr session export [id]`](#ocr-session-export) | — | 세션 하나를 단일 HTML 파일로 내보냅니다. |
| [`ocr session rm <id>`](#ocr-session-rm) | `ocr session delete <id>`, `ocr session remove <id>` | 저장된 리뷰 세션 하나를 삭제합니다. |

### `ocr session list` {#ocr-session-list}

```bash
ocr session list --branch main --limit 5
```

| 플래그 | 기본값 | 설명 |
| --- | --- | --- |
| `--repo <path>` | 현재 디렉터리 | 세션을 나열할 저장소. |
| `--json` | `false` | 세션 요약을 JSON으로 출력합니다. |
| `--limit <n>` | `20` | 나열할 세션 수를 제한합니다. `0`이면 제한이 없습니다. |
| `--branch <name>` | — | 대소문자 구분, 정확한 이름으로 `--limit` 적용 전 필터링. |

### `ocr session show` {#ocr-session-show}

```bash
ocr session show <id> --json
```

| 플래그 | 기본값 | 설명 |
| --- | --- | --- |
| `--repo <path>` | 모든 저장소 | 세션 검색 범위를 지정한 저장소 디렉터리로 제한합니다. 해당 디렉터리는 실제로 존재해야 합니다. |
| `--json` | `false` | 세션 메타데이터와 파일별 항목을 JSON으로 출력합니다. |

### `ocr session comments` {#ocr-session-comments}

```bash
ocr session comments <id> --severity critical,high
```

| 플래그 | 기본값 | 설명 |
| --- | --- | --- |
| `--repo <path>` | 현재 디렉터리 | 살펴볼 세션이 속한 저장소. |
| `--json` | `false` | 코멘트를 JSON 배열로 출력합니다. |
| `--severity <list>` | 전체 | 포함할 심각도(쉼표 구분): `critical`, `high`, `medium`, `low`. |
| `--category <list>` | 전체 | 포함할 분류(쉼표 구분). 예: `bug`, `security`. |

### `ocr session compare` {#ocr-session-compare}

```bash
ocr session compare <before> <after> --json
```

같은 저장소의 세션을 비교합니다. 이후 검토하지 않은 파일의 이전 문제는 `resolved`가 아니라 `not_reviewed`입니다.

| 플래그 | 기본값 | 설명 |
| --- | --- | --- |
| `--repo <path>` | 현재 디렉터리 | 비교할 세션이 속한 저장소. |
| `--json` | `false` | 비교 결과를 JSON으로 출력합니다(`new`, `persisting`, `resolved`, `not_reviewed`). |

### `ocr session export` {#ocr-session-export}

```bash
ocr session export -o review.html
```

ID를 생략하면 최신 세션을 내보냅니다. HTML에 소스 코드가 포함될 수 있으니 공유 전에 확인하세요.

| 플래그 | 기본값 | 설명 |
| --- | --- | --- |
| `--repo <path>` | 현재 디렉터리 | 내보낼 세션이 속한 저장소. |
| `--output <path>`, `-o` | 표준 출력 | HTML을 표준 출력 대신 파일로 씁니다. |

### `ocr session rm` {#ocr-session-rm}

세션과 분석 데이터를 삭제합니다. ID 중복 시 `--repo`를 지정하세요. 비대화형 stdin에서는 `--yes`(`-y`)가 없으면 삭제하지 않습니다.

| 플래그 | 기본값 | 설명 |
| --- | --- | --- |
| `--repo <path>` | 모든 저장소 | 이 저장소 아래에서만 세션을 찾습니다. |
| `--yes`, `-y` | `false` | 확인 프롬프트를 건너뜁니다. |

`ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --yes`

## `ocr rules` {#ocr-rules}

주어진 파일 경로에 어떤 규칙이 적용되는지, 그 규칙이 어디서 왔는지 보여줍니다. [리뷰 규칙](../review-rules/)

```text
ocr rules check [--repo <path>] [--rule <path>] <file>
```

## `ocr config` {#ocr-config}

[모델 설정](../configuration/) · [고급 설정](../advanced-configuration/) · [프로바이더 이름 매칭](../advanced-configuration/#provider-name-matching)

| 명령 | 하는 일 |
| --- | --- |
| `ocr config set <key> <value>` | 설정값을 `~/.opencodereview/config.json`에 저장합니다. |
| [`ocr config unset <key>`](../advanced-configuration/#reset-settings) | 저장된 설정값을 지우거나 커스텀 프로바이더 또는 MCP 서버를 삭제합니다. |
| `ocr config provider` | 대화형 프로바이더 설정 TUI입니다. |
| `ocr config model` | 대화형 모델 선택 TUI입니다. |

## `ocr auth` {#ocr-auth}

[ChatGPT 로그인 미리보기](../chatgpt-preview/)

```text
ocr auth login [--no-browser] [--new-account | --enable-plan] [--account <id>]
ocr auth status [--account <id>]
ocr auth select <saved-client-id>
ocr auth logout [--account <id>]
```

기본값은 `--provider chatgpt`. `--no-browser`는 로컬 URL을 표시하고 `--enable-plan`은 저장한 계정의 동의를 요청합니다. 장치 코드 미지원.

## `ocr llm` {#ocr-llm}

| 명령 | 하는 일 |
| --- | --- |
| `ocr llm test` | 설정된 엔드포인트를 확인하려고 작은 채팅 요청을 보냅니다. |
| `ocr llm providers [--json]` | 내장 LLM 프로바이더를 모두 나열합니다. |
| `ocr llm models` | 현재 ChatGPT 계정의 모델 목록. |

## `ocr delegate` {#ocr-delegate}

[위임 모드](../integrations/delegate/) · `ocr d` · `--format text` / `--format json`

```bash
ocr delegate preview --from main
ocr delegate rule --from main src/app.ts
```

## `ocr viewer` {#ocr-viewer}

[세션 뷰어](../viewer/)

`ocr v` · `--addr localhost:5483` · `--open auto`

```text
ocr viewer [--addr <host:port>] [--open auto|always|never]
```

## `ocr version` {#ocr-version}

`ocr version` · `ocr --version` · `ocr -V`

## `ocr completion` {#ocr-completion}

현재 셸에서 자동 완성을 사용하세요.

**Bash**

```bash
source <(ocr completion bash)
```

**Zsh**

```zsh
autoload -Uz compinit && compinit
source <(ocr completion zsh)
```

**Fish**

```fish
ocr completion fish | source
```

**PowerShell**

```powershell
ocr completion powershell | Out-String | Invoke-Expression
```

## 팁과 주의점 {#tips-gotchas}

짧은 요구 사항은 `--background`, 긴 요구 사항은 `--background-file`을 사용하세요. CI는 stdout에서 JSON을 읽고 stderr는 진단용으로 남기세요.

[요구사항에 따른 리뷰](../reviewing-requirements/) · [CI/CD](../integrations/ci/) · [FAQ](../faq/)
