---
title: 내장 도구
---

Review와 Scan 에이전트는 메인 루프에서 이 도구들을 호출합니다. Plan 단계에서는 도구를 호출할 수 없으며 Review의 계획 프롬프트에는 도구 설명만 들어갑니다.

## 도구 개요 {#tool-overview}

| 도구 | 용도 | Review | Scan |
|---|---|:---:|:---:|
| [`file_read`](#fileread) | 파일 내용 읽기 | ✓ | ✓ |
| [`file_read_diff`](#filereaddiff) | 변경 사항 확인 | ✓ | — |
| [`file_find`](#filefind) | 파일 이름 검색 | ✓ | ✓ |
| [`code_search`](#codesearch) | 코드 검색 | ✓ | ✓ |
| [`code_comment`](#codecomment) | 리뷰 의견 제출 | ✓ | ✓ |
| [`task_done`](#taskdone) | 루프 종료 | ✓ | ✓ |

`--analysis`는 별도 작업을 실행하며, `context_read`로 수집된 근거를 읽고 `submit_analysis`로 영향 보고서를 제출합니다.

[도구 정의](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json) · [MCP 서버](../mcp/)

## `file_read`

디렉터리가 아닌 파일을 줄 번호와 함께 읽습니다. 결과가 잘리면 `IS_TRUNCATED`가 표시됩니다. 500줄 또는 256 KiB 한도에 도달하면 `LINE_RANGE`의 마지막 줄 다음부터 이어서 읽을 수 있습니다. 한 줄은 최대 2,048바이트이며 줄 범위를 좁혀도 그 줄에서 잘린 부분은 읽을 수 없습니다.

| 매개변수 | 유형 | 기본값 | 설명 |
|---|---|---|---|
| `file_path` | string | 필수 | 저장소 루트 기준 상대 경로. |
| `start_line` | integer | `1` | 시작 줄(1부터). |
| `end_line` | integer | EOF | 마지막 줄 포함. |
| `side` | string | `new` | [Review 전용](#comparison-sides). `new` 또는 `old`. |

<details>
<summary>호출 예시: file_read</summary>

```json
{
  "name": "file_read",
  "input": {"file_path": "src/cart.go", "start_line": 10, "end_line": 12}
}
```

```text
File: src/cart.go (Total lines: 24)
IS_TRUNCATED: false
LINE_RANGE: 10-12
10|func first(items []Item) Item {
11|    return items[0]
12|}
```

</details>

## `file_read_diff`

같은 변경 집합의 패치를 읽습니다. 찾은 diff 뒤에 누락된 경로가 나옵니다. 각 줄은 diff 기호와 최대 2,048바이트의 본문만 보여 주므로 잘린 부분에 변경이 있을 수 있습니다.

| 매개변수 | 유형 | 기본값 | 설명 |
|---|---|---|---|
| `path_array` | string[] | 필수 | 변경된 경로 하나 이상. |

<details>
<summary>호출 예시: file_read_diff</summary>

```json
{
  "name": "file_read_diff",
  "input": {"path_array": ["src/cart.go", "src/cart_test.go"]}
}
```

</details>

## `file_find`

파일 이름과 일치하는 결과가 없으면 전체 저장소 상대 경로를 검색합니다. 최대 100개 경로를 반환합니다.

| 매개변수 | 유형 | 기본값 | 설명 |
|---|---|---|---|
| `query_name` | string | 필수 | 부분 문자열. glob 불가. |
| `case_sensitive` | boolean | `false` | 대소문자를 구분합니다. |
| `side` | string | `new` | [Review 전용](#comparison-sides). `new` 또는 `old`. |

<details>
<summary>호출 예시: file_find</summary>

```json
{
  "name": "file_find",
  "input": {"query_name": "src/cart"}
}
```

</details>

## `code_search`

`git grep`으로 파일 내용을 검색합니다. 모든 파일을 합쳐 최대 100개 일치 행을 반환하며 행당 최대 512바이트를 표시합니다. `file_patterns`를 좁혀 더 확인하세요.

| 매개변수 | 유형 | 기본값 | 설명 |
|---|---|---|---|
| `search_text` | string | 필수 | 공백만 입력할 수 없음. 일반 텍스트는 한 줄, UTF-8 최대 256바이트. |
| `file_patterns` | string[] | 모든 파일 | Git pathspec |
| `case_sensitive` | boolean | `false` | 대소문자를 구분합니다. |
| `use_perl_regexp` | boolean | `false` | 일반 텍스트 대신 PCRE 사용. |
| `side` | string | `new` | [Review 전용](#comparison-sides). `new` 또는 `old`. |

<details>
<summary>호출 예시: code_search · Git pathspec</summary>

```json
{
  "name": "code_search",
  "input": {
    "search_text": "first(",
    "file_patterns": ["*.go", ":(exclude)vendor/"]
  }
}
```

| 목적                        | `file_patterns`                                                    |
| --------------------------- | ------------------------------------------------------------------ |
| 파일 하나                   | `["src/main.go"]`                                                  |
| Go 파일 전체                | `["*.go"]`                                                         |
| 테스트를 뺀 Go 파일         | `["*.go", ":(exclude)*_test.go"]`                                  |
| 디렉터리 하나만             | `["src/api/"]`                                                     |
| 여러 확장자에서 vendor 제외 | `["*.go", "*.ts", ":(exclude)vendor/", ":(exclude)node_modules/"]` |

</details>

## `code_comment`

`comments` 객체 배열에 하나 이상의 의견을 제출합니다. 아래는 각 의견의 필드입니다. 참고용으로 읽은 파일은 리뷰 대상에 추가되지 않습니다.

| 매개변수 | 유형 | 기본값 | 설명 |
|---|---|---|---|
| `path` | string | 필수 | 이 그룹의 대상 파일. |
| `content` | string | 필수 | 발생 조건과 영향. |
| `existing_code` | string | 필수 | 의견의 위치를 지정할 코드를 그대로 복사합니다. Review에서는 diff에서 연속으로 추가된 줄만, Scan에서는 스캔 중인 파일의 줄을 사용합니다. |
| `category` | string | 필수 | `bug`, `security`, `performance`, `maintainability`, `test`, `style`, `documentation`, `other` |
| `severity` | string | 필수 | `critical`, `high`, `medium`, `low` |
| `suggestion_code` | string | — | 선택적 대체 코드. 자동 적용 안 됨. |

<details>
<summary>호출 예시: code_comment</summary>

```json
{
  "name": "code_comment",
  "input": {
    "comments": [
      {
        "path": "src/cart.go",
        "content": "An empty cart causes an index-out-of-range panic.",
        "existing_code": "return items[0]",
        "category": "bug",
        "severity": "high"
      }
    ]
  }
}
```

</details>

## `task_done`

현재 도구 루프만 종료하며 전체 리뷰는 종료하지 않습니다.

| 매개변수 | 유형 | 기본값 | 설명 |
|---|---|---|---|
| `state` | string | 필수 | 완료 시 `DONE`, 완료할 수 없으면 `FAILED`. |

<details>
<summary>호출 예시: task_done</summary>

```json
{"name": "task_done", "input": {"state": "DONE"}}
```

</details>

## 비교 대상 {#comparison-sides}

`file_read`, `file_find`, `code_search`는 diff와 같은 [고정 버전](../architecture/#review-inputs)을 사용합니다. `side`는 Review에서만 지원하며 Scan에서는 거부됩니다.

| `side` | 버전 | 용도 |
|---|---|---|
| `new` | 변경 후(기본값) | 새 경로와 줄 번호 |
| `old` | 변경 전 | 삭제된 파일 및 변경 전 경로 |

## 실행 및 오류 {#execution}

파일이 없어도 반대쪽에서 다시 찾지 않습니다. 경로나 인자가 잘못되면 모델에 오류가 반환되어 수정 후 재시도할 수 있습니다. 검색 결과가 없는 것은 오류가 아닙니다. `code_comment`는 의견을 [검증](../architecture/#findings) 대기열에 넣으므로 호출에 성공해도 최종 보고서에서 제외될 수 있습니다.

## OCR 확장 {#extending-ocr}

내장 도구는 OCR과 함께 배포됩니다. 실행 중에 비활성화하거나 변경할 수 없으며 같은 이름의 MCP 도구로 대체할 수도 없습니다.

| 목표 | 방법 |
|---|---|
| 프로젝트 리뷰 기준 설정 | [리뷰 규칙](../review-rules/) |
| 이번 리뷰에 배경 정보 추가 | `--background` 또는 `ocr review` 전용 `--background-file` |
| 지식 베이스 또는 외부 시스템 연결 | [MCP 서버](../mcp/) · 단일 커밋 및 범위 리뷰 전용 |
| 내장 도구 추가 또는 변경 | [기여하기](../contributing/) · 소스를 수정하고 다시 빌드한 후 테스트와 벤치마크를 실행하세요. |
