---
title: CLI 레퍼런스
sidebar:
  order: 6
---

모든 `ocr` 하위 명령과 플래그, 종료 동작을 정리한 레퍼런스입니다.

## 전역 사용법 {#global-usage}

```text
OpenCodeReview - AI-Powered Code Review CLI

Usage:
  ocr [command]

Commands:
  review, r    Start a code review
  rules        Inspect and debug review rules
  config       Manage configuration settings
  llm          LLM utility commands
  viewer       Start the WebUI session viewer
  session, sessions  List and inspect saved review sessions
  version      Show version information

Examples:
  ocr review --from master --to dev        Review diff range
  ocr review --commit abc123               Review a single commit
  ocr review --background "Focus on auth"                                           Review with inline context
  ocr review -B ./docs/requirements.md                                              Review with context file
  ocr config provider                      Interactive provider setup
  ocr config model                         Interactive model selection
  ocr config set llm.model opus-4-6        Set a config value
  ocr llm test                             Test LLM connectivity
  ocr llm providers                        List built-in providers
  ocr session list                         List saved review sessions
  ocr version                              Show version info

Use "ocr review -h" for more information about review.
Use "ocr rules -h" for more information about rules.
Use "ocr config" for more information about config.
Use "ocr llm" for more information about LLM utilities.
Use "ocr session -h" for more information about session inspection.

GitHub: https://github.com/alibaba/open-code-review
```

## 전역 플래그 {#global-flags}

모든 명령에서 쓸 수 있으며, 하위 명령 앞뒤 어디에 붙여도 됩니다
(`ocr --color=never review`와 `ocr review --color=never`는 같습니다).

| 플래그                          | 기본값 | 하는 일                                                                                                                                                                                                |
| ------------------------------- | ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `--color <auto\|always\|never>` | `auto` | ANSI 색을 언제 출력할지 정합니다. `auto`는 stdout이 터미널일 때만 색을 입히므로, 파이프나 리다이렉트로 넘기면 일반 텍스트가 나옵니다. `always`는 파이프를 거쳐도 색을 유지합니다(`\| less -R`에 유용). |

stdout이 터미널이 아니면 텍스트 출력에 색이 들어가지 않으므로 그대로 파이프로
넘길 수 있습니다:

```bash
ocr review --commit HEAD | gh issue comment 123 --body-file -
```

`TERM=dumb`으로도 색을 끌 수 있습니다.

## 명령 요약 {#command-summary}

| 명령                                       | 별칭                                                 | 하는 일                                                                               |
| ------------------------------------------ | ---------------------------------------------------- | ------------------------------------------------------------------------------------- |
| `ocr review`                               | `ocr r`                                              | 코드 리뷰를 실행하고 코멘트를 출력합니다.                                             |
| `ocr scan`                                 | `ocr s`                                              | Git diff 없이 파일 전체를 스캔합니다.                                                 |
| `ocr rules check <file>`                   | —                                                    | 주어진 파일 경로에 어떤 규칙이 적용되는지, 그 규칙이 어디서 왔는지 보여줍니다.        |
| `ocr config set <key> <value>`             | —                                                    | 설정값을 `~/.opencodereview/config.json`에 저장합니다.                                |
| `ocr config unset custom_providers.<name>` | —                                                    | 커스텀 프로바이더를 삭제합니다(활성 상태였다면 `provider`/`model`도 함께 지웁니다).   |
| `ocr config provider`                      | —                                                    | 대화형 프로바이더 설정 TUI입니다.                                                     |
| `ocr config model`                         | —                                                    | 대화형 모델 선택 TUI입니다.                                                           |
| `ocr llm test`                             | —                                                    | 설정된 엔드포인트를 확인하려고 작은 채팅 요청을 보냅니다.                             |
| `ocr llm providers`                        | —                                                    | 내장 LLM 프로바이더를 모두 나열합니다.                                                |
| `ocr session list`                         | `ocr sessions list`, `ocr session ls`                | 저장된 리뷰 세션을 나열합니다.                                                        |
| `ocr session show <id>`                    | `ocr sessions show <id>`                             | 세션 하나와 파일별 체크포인트를 살펴봅니다.                                           |
| `ocr session comments <id>`                | `ocr sessions comments <id>`                         | 세션에 기록된 리뷰 코멘트를 출력합니다.                                               |
| `ocr session compare <before> <after>`     | `ocr session diff <before> <after>`                  | 두 세션의 지적을 비교합니다: 새로 생긴 것, 남아 있는 것, 해결된 것, 리뷰하지 않은 것. |
| `ocr session export [id]`                  | —                                                    | 세션 하나를 단일 HTML 파일로 내보냅니다.                                              |
| `ocr session rm <id>`                      | `ocr session delete <id>`, `ocr session remove <id>` | 저장된 리뷰 세션 하나를 삭제합니다.                                                   |
| `ocr viewer`                               | —                                                    | 지난 리뷰 세션을 볼 수 있는 로컬 웹 UI를 띄웁니다(`localhost:5483`).                  |
| `ocr version`                              | —                                                    | 버전, 커밋, 플랫폼, 빌드 날짜, GitHub URL을 출력합니다.                               |

`ocr`과 `ocr -h`는 최상위 사용법을 출력합니다. 각 하위 명령도 `-h` / `--help`를
받습니다.

## `ocr review` {#ocr-review}

핵심 명령입니다. Git diff를 해석하고, 변경된 파일을 의미 단위로 묶고, 그룹마다 서브
Agent를 하나씩 붙여 리뷰 코멘트를 모아 출력합니다.
`review`와 `scan`의 최종 보고서는 텍스트, JSON, SARIF 형식 모두에서 지적 사항을
심각도가 낮은 순서(`low`, `medium`, `high`, `critical`)로 나열합니다. 심각도가 없거나
그 값을 인식할 수 없는 지적 사항은 `low`보다 앞에 표시됩니다. 심각도가 같으면 수집된
순서를 유지하지만, 병렬 처리로 인해 이 순서는 실행할 때마다 달라질 수 있습니다.

### 명령 형식 {#synopsis}

```text
ocr review [flags]
ocr r      [flags]   (alias)
```

플래그를 하나도 주지 않으면 **워크스페이스 모드**로 동작합니다. 현재 디렉터리가 속한
저장소의 스테이징된 변경, 스테이징되지 않은 변경, 추적되지 않은 파일을 모두
리뷰합니다.

### 플래그 {#flags}

| 플래그                             | 단축 | 기본값                  | 설명                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| ---------------------------------- | ---- | ----------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--repo <path>`                    | —    | 현재 디렉터리           | Git 저장소 루트.                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `--from <ref>`                     | —    | —                       | diff를 시작할 원본 ref(예: `main`).                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `--to <ref>`                       | —    | —                       | diff가 끝나는 대상 ref(예: `feature-branch`). 지정하면 OCR이 `merge-base(from, to)..to`를 계산합니다. `--from`만 지정하고 `--to`를 생략하면 `HEAD`가 기본값이 됩니다(커밋된 변경만 리뷰, `git diff <from>...HEAD`와 동일).                                                                                                                                                                                                                                                  |
| `--commit <sha>`                   | `-c` | —                       | 리뷰할 단일 커밋(부모 커밋과의 diff).                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `--preview`                        | `-p` | `false`                 | 필터 파이프라인만 돌리고 LLM은 호출하지 않습니다. 파일 목록과 제외 사유를 출력합니다. `--format json`은 지원하지만 `--format sarif`는 지원하지 않습니다(미리 보기에는 내보낼 완료된 지적이 없습니다).                                                                                                                                                                                                                                                                       |
| `--no-filter` | — | `false` | 전체 코멘트 검증과 중복 제거를 건너뛰고 모든 리뷰 코멘트를 남깁니다. |
| `--resume <session-id>`            | —    | —                       | 호환되는 이전 range, commit 또는 워크스페이스 리뷰 세션에서 이어서 실행합니다.                                                                                                                                                                                                                                                                                                                                                                                              |
| `--format <fmt>`                   | `-f` | `text`                  | `text`(사람이 읽는 형식), `json`(기계가 읽는 코멘트 배열), `sarif`(GitHub Code Scanning용 SARIF 2.1.0 리포트).                                                                                                                                                                                                                                                                                                                                                              |
| `--output <path>`                  | `-o` | stdout                  | 리뷰 결과를 UTF-8 파일로 씁니다(`-`는 stdout). 첫 쓰기 시점에 파일을 만들므로 실패한 실행은 기존 파일을 건드리지 않습니다. text 형식에서는 ANSI 색 코드를 자동으로 제거합니다.                                                                                                                                                                                                                                                                                              |
| `--audience <who>`                 | —    | `human`                 | `human`은 진행 상황을 흘려보냅니다(`--format`이 `json`/`sarif`이면 stderr로 보내 stdout이 파싱 가능한 문서 하나로 유지됩니다). `agent`는 진행 상황을 아예 끄고 최종 요약이나 JSON만 출력합니다.                                                                                                                                                                                                                                                                             |
| `--background <text>`              | `-b` | —                       | plan과 main 프롬프트에 넣을 요구사항 또는 비즈니스 맥락(선택).                                                                                                                                                                                                                                                                                                                                                                                                              |
| `--background-file <path>`         | `-B` | —                       | 리뷰 배경으로 쓸 Markdown 파일 경로. `--background`와 함께 지정하면 이쪽이 우선합니다.                                                                                                                                                                                                                                                                                                                                                                                      |
| `--exclude <patterns>`             | —    | —                       | 제외할 gitignore 형식 패턴(쉼표 구분). `rule.json`의 `excludes` 항목과 합쳐집니다.                                                                                                                                                                                                                                                                                                                                                                                          |
| `--concurrency <n>`                | —    | `8`                     | 병렬로 리뷰할 서브태스크의 최대 개수.                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `--timeout <minutes>`              | —    | `15`                    | LLM 호출, 도구 실행, 재시도 대기를 포함한 서브태스크별 시간 예산. `0`이면 태스크 기한을 비활성화하지만 요청 타임아웃은 끄지 않습니다. 개별 요청 타임아웃은 `OCR_LLM_TIMEOUT` 또는 프로바이더의 `timeout_sec`로 독립적으로 설정하며 초 단위입니다(기본값 `300`). effort의 리뷰 라운드 수에 비례해 선형 확장됩니다(예: low/medium/high에서 15/30/45분).                                                                                                                       |
| `--effort <level>`                 | —    | `medium`                | 리뷰 강도 프리셋: `low`(라운드 1회), `medium`(2회), `high`(3회). 라운드를 늘리면 놓치는 지적이 줄지만 비용도 그만큼 늘어납니다. 이 실행에 한해 저장된 `effort` 설정을 덮어씁니다.                                                                                                                                                                                                                                                                                           |
| `--rule <path>`                    | —    | —                       | 커스텀 JSON 리뷰 규칙 파일 경로. 프로젝트 수준과 전역 `rule.json`을 덮어씁니다.                                                                                                                                                                                                                                                                                                                                                                                             |
| `--max-tools <n>`                  | —    | 템플릿 기본값           | 서브태스크당 최대 도구 호출 라운드 수. `0`이면 템플릿 기본값(`100`)을 쓰고, 1~49는 `50`으로 올려 맞춥니다. 검증된 양수 값은 상한으로 정확히 적용됩니다.                                                                                                                                                                                                                                                                                                                     |
| `--max-tokens <n>`                 | —    | 설정 또는 템플릿 기본값 | Review와 Analysis 모두에 적용되는 서브태스크당 프롬프트(입력) 토큰 상한입니다. 템플릿 기본값은 `200000`입니다. 이번 실행에 한해 저장된 `max_tokens` 설정을 덮어씁니다. 출력 상한은 바뀌지 않습니다. `MAX_COMPLETION_TOKENS`를 참고하세요.                                                                                                                                                                                                                                   |
| `--analysis`                       | —    | 꺼짐                    | 워크스페이스, 단일 커밋 또는 커밋 범위의 새 리뷰와 함께 동작 변화와 그 영향을 분석합니다. 워크스페이스에서는 Review와 Analysis가 시작 시점의 스냅샷을 공유합니다. 스냅샷을 만들 수 없으면 두 작업 모두 시작하지 않습니다. `text`와 `json` 출력만 지원하며 SARIF, `--preview`, `--resume`과는 함께 쓸 수 없습니다. Analysis는 `--max-tools`와 관계없이 최대 300라운드까지 조사합니다. 예산을 소진하면 보고서 제출만을 위해 최대 한 라운드를 더 쓸 수 있습니다. Analysis가 실패하거나 건너뛰더라도 Review의 종료 상태는 바뀌지 않습니다. |
| `--analysis-max-tokens-budget <n>` | —    | `0`(무제한)             | Analysis에만 적용되는 소프트 한도로, 입력과 출력 토큰 수의 합계를 기준으로 합니다. Analysis는 Review와 동시에 모델 요청을 한 건 더 실행할 수 있습니다. JSON 출력의 `analysis_meta.usage`와 `analysis_meta.execution_status`에서 사용량과 실행 상태를 확인하세요.                                                                                                                                                                                                            |
| `--max-tokens-budget <n>`          | —    | `0`(무제한)             | 리뷰 전체의 입력+출력 토큰 사용량을 제한합니다. LLM 라운드마다 먼저 확인하며, 이미 예산을 넘긴 하위 작업은 발견 사항을 제출할 마지막 라운드를 한 번 받고 `failed(budget)`로 보고됩니다. 이후 하위 작업은 전달되지 않지만 그때까지의 결과는 그대로 내보냅니다.                                                                                                                                                                                                               |
| `--provider <name>`                | —    | —                       | 이 실행에 쓸 프로바이더를 고릅니다. `providers`와 `custom_providers` 양쪽의 이름을 모두 받습니다.                                                                                                                                                                                                                                                                                                                                                                           |
| `--model <name>`                   | —    | —                       | 이 실행에 한해 해석된 LLM 모델을 덮어씁니다(예: `claude-opus-5-5`).                                                                                                                                                                                                                                                                                                                                                                                                         |
| `--max-git-procs <n>`              | —    | `16`                    | Review와 Analysis를 합쳐 동시에 실행할 수 있는 Git 서브프로세스의 최대 개수.                                                                                                                                                                                                                                                                                                                                                                                                |

> 모드 플래그는 함께 쓸 수 없습니다. `--from`/`--to`, `--commit`, 아무것도 주지
> 않기(워크스페이스 모드) 중 하나만 고르세요. 섞어 쓰면 오류로 중단됩니다.
> 워크스페이스 리뷰는 매번 추적 중인 파일과 Git이 무시하지 않는 미추적 파일의 스냅샷을 한 번만 만듭니다. 인덱스, 참조, 객체 저장소는 변경하지 않습니다. 패치, 소스 도구가 읽는 내용, 댓글의 줄 번호는 모두 같은 스냅샷을 기준으로 하며 이후 편집은 다음 리뷰에 반영됩니다. 외부 MCP 서버를 시작하거나 설정 명령을 실행하지 않습니다.
> 8 MiB를 초과하는 미추적 파일은 기준 버전에 해당 경로가 없을 때만 제외합니다. 미리 보기와 리뷰 결과에는 경로가 표시되며 JSON의 제외 사유는 `snapshot_size_limit`입니다. 기준 버전에 같은 경로가 있거나 크기 제한을 초과한 파일이 어느 디렉터리에서든 `.gitattributes`라면 스냅샷 생성을 중단합니다. Git 속성을 제외하면 다른 파일의 리뷰에 영향을 줄 수 있기 때문입니다. 해결되지 않은 병합 충돌, 서브모듈, `skip-worktree` 항목, 분할 인덱스, 지원하지 않는 Git 뷰 재정의도 여전히 스냅샷 생성을 막습니다. 작업 트리를 직접 읽는 방식으로 전환하지 않습니다.

워크스페이스 리뷰(`--preview`와 `--resume` 포함)는 추적하지 않는 중첩 Git 저장소를 건너뜁니다. 소스 도구에서도 해당 저장소의 파일을 읽을 수 없습니다. 중첩 저장소가 기준 버전의 파일이나 디렉터리를 대체한 경우에는 스냅샷 생성을 중단합니다. 추적 중인 서브모듈은 여전히 지원하지 않습니다.

워크스페이스 `--preview`는 임시 스냅샷에서 리뷰와 같은 기준으로 파일을 선택합니다. `node_modules/`처럼 제외 대상인 의존성 디렉터리에 새로 추가된 일반 파일은 복사하지 않습니다. 세션을 만들거나 모델을 호출하지 않습니다.

워크스페이스 리뷰는 시작할 때 코드 스냅샷과 별개로 프로젝트 규칙을 불러오고 참조가 유효한지 확인합니다. Git이 무시하는 규칙 입력도 적용되지만 소스 코드로 노출되지는 않습니다. 잘못된 참조가 있으면 리뷰를 중단합니다. 참조를 해석한 규칙 본문과 필터는 실행 중에 변경되지 않으며 규칙 구성 다이제스트에 포함됩니다. 전역 규칙과 `--rule`로 명시한 규칙도 시작할 때 한 번만 불러옵니다.

> `--resume`은 range, commit, 워크스페이스 리뷰를 지원하며 `--preview`와 함께 쓸 수 없습니다.

### 실행 단위 LLM 선택 {#per-run-llm-selection}

`review`와 `scan` 모두 `--provider`와 `--model`을 받습니다. 이 값은 해당 실행에만
적용되며 저장된 설정을 바꾸지 않습니다:

```bash
ocr review --provider anthropic --model claude-opus-5-5 --format json
ocr scan --provider openai-responses --model gpt-6.2-sol --format json
```

`--provider`를 명시하면 일반적인 소스 해석에 앞서 `providers`나 `custom_providers`에
저장된 항목을 고릅니다. `--provider`가 없으면 OCR은 기존 소스 순서를 그대로
따릅니다. 저장된 설정, 완전한 `OCR_LLM_*` 환경 변수 설정, 완전한 Claude Code 환경
변수 설정, 그다음 셸 rc 파일 순입니다. `--model`은 어떤 소스가 선택되든 그 안에서
모델만 덮어쓰며, 소스 순서 자체는 바꾸지 않습니다. 조건을 다 갖추지 못한 방식은
섞이지 않고 그대로 다음으로 넘어갑니다. 내장 프로바이더를 골랐다면 자격 증명은
여전히 해당 프로바이더가 지원하는 환경 변수에서 올 수 있습니다.

내장 프로바이더에서는 `--model`로 `ocr config model`의 제안 목록에 없는 모델도
지정할 수 있습니다. 모델이 내장 목록과 `providers.<name>.models` 모두에 없으면
OCR은 stderr에 경고를 출력하고 검증은 프로바이더에 맡깁니다. 사용자 정의
프로바이더에는 기존 `--model` 검증 규칙이 적용됩니다.

### 모드 {#modes}

#### 워크스페이스 모드(기본값) {#workspace-mode-default}

```bash
ocr review
```

OCR은 워크스페이스 스냅샷을 `HEAD`와 비교합니다. 첫 커밋 전에는 빈 트리가 기준입니다. 스냅샷에는 스테이징된 변경, 스테이징되지 않은 변경, Git이 무시하지 않는 미추적 파일이 포함됩니다. 스테이징한 뒤 다시 편집한 파일은 스냅샷을 만들 때의 내용으로 리뷰합니다. diff가 비어 있어도 인덱스로 되돌아가지 않습니다. `--preview`로 어떤 파일이 선택될지 확인할 수 있습니다.

#### range 모드 {#range-mode}

```bash
ocr review --from main --to feature-branch
```

OCR이 `merge-base(main, feature-branch)..feature-branch`를 계산하므로, 브랜치를 딴 뒤
`main`에 들어온 무관한 변경은 빠지고 그 기능 브랜치가 _만들어 낸_ diff만 보입니다.

#### commit 모드 {#commit-mode}

```bash
ocr review --commit abc123
ocr review -c abc123
```

`git show abc123`이 만드는 diff, 즉 그 커밋 하나가 도입한 변경을 리뷰합니다.

단일 커밋이나 커밋 범위를 리뷰할 때 Review와 Analysis는 모두 대상 커밋(`--commit`으로 지정한 커밋 또는 `--to`가 가리키는 커밋)의 루트에 있는 `.gitignore`를 기준으로 변경 목록을 거릅니다. 현재 작업 트리의 규칙은 사용하지 않습니다. Analysis는 목록에서 제외한 파일도 맥락을 파악하기 위해 읽을 수 있습니다. 읽기까지 막으려면 `--exclude`를 사용하세요.

부분 클론에서는 Analysis가 먼저 로컬 객체를 읽습니다. 필요한 blob이 없으면 Git의 지연 가져오기 및 전송 설정이 허용하는 경우에만 Git이 설정된 promisor 원격 저장소에서 해당 객체를 가져옵니다. 맥락을 파악하려고 변경되지 않은 파일을 읽을 때도 마찬가지입니다. Analysis는 Git 자체의 인증 정보 입력 프롬프트를 비활성화합니다. 사용자 지정 SSH 명령이나 자격 증명 도우미를 사용한다면 입력을 요청하지 않도록 설정하세요. Analysis는 파일을 체크아웃하거나 전체 이력을 가져오지 않습니다. 별도의 OCR 옵션은 필요 없습니다.

`--analysis`를 사용하면 `ocr viewer`에서 하나의 세션 ID로 보고서 하나를 열고 **Review** 탭과 **Analysis** 탭을 전환할 수 있습니다. **Analysis** 탭에는 실행 상태, 분석 범위에 포함된 변경 파일 수(읽은 파일 수가 아님), 모델의 자체 평가, 인용한 근거가 표시됩니다. 본문의 인용 번호를 선택하면 해당 근거를 볼 수 있습니다. **Evidence**를 펼치면 인용 여부에 관계없이 모든 조사 기록을 확인할 수 있습니다.

**Conversations**를 펼치면 기록된 Analysis 요청별로 모델 응답, 도구 호출과 그 결과를 확인할 수 있습니다. 이 대화 기록은 HTML 내보내기에 포함되지 않습니다. 보고서의 Markdown, 결과 메타데이터, 근거, 실행 로그는 `~/.opencodereview/sessions/<encoded-repo>/<session-id>/analysis/` 아래에 저장됩니다. 근거와 로그에는 소스 코드가 포함될 수 있습니다. 분석이 끝나지 않았다면 최종 상태가 기록되지 않았을 수 있습니다.

OCR 빌드 버전은 `analysis/result.json`의 `ocr_version` 또는 통합 보고서 JSON의 `manifest.execution.ocr_version`에서 확인할 수 있습니다. `--background` 항목의 `content_hash`는 입력 텍스트 전체의 SHA-256 해시입니다.

`OCR_RAW_LOGGING=1`을 설정하면 Review와 Analysis의 모든 HTTP 요청 시도가 OCR 저장 디렉터리의 같은 [원시 로그 파일](../telemetry/) `raw/<encoded-repo>/<session-id>.jsonl`에 기록됩니다. 이 파일은 Analysis 실행 로그와 별개입니다.

### 리뷰 코멘트 검증 {#comment-verification}

모든 그룹과 라운드의 리뷰가 끝나면 Review는 후보 코멘트를 모아 검증 여부를 결정합니다. `--no-filter`는 검증을 끕니다. 후보가 없으면 검증을 요청하지 않으며, 1개뿐이면 변경 줄 수와 관계없이 검증하지 않고 그대로 유지합니다.

후보가 여러 개일 때는 **다음 세 조건을 모두 충족하면** 검증을 건너뛰고 후보를 모두 유지합니다.

- 후보가 2~5개입니다.
- 리뷰 대상으로 선택된 파일의 변경 줄 수가 총 100줄 이상입니다. 추가 줄과 삭제 줄을 합산하며, 파일 전체가 삭제되었거나 필터로 제외된 경우는 세지 않습니다.
- 후보 경로와 일치하는 현재 리뷰 그룹이 최대 하나입니다. 일치하지 않는 경로는 그룹 수에 포함하지 않습니다. 두 그룹과 일치하면 나머지 경로의 소속을 몰라도 검증합니다.

Verify는 오류나 중복 가능성을 먼저 살피고 구체적인 의문이 있을 때만 코드를 추가로 읽습니다. 소스 코드와 모순되는 지적은 제외하고 서로 다른 파일에 달렸더라도 중복으로 확인된 코멘트는 원본 하나만 남깁니다. 조사하지 않았거나 판단하기 어려운 지적은 `uncertain`으로 유지합니다. 코멘트 내용이나 줄 위치는 바꾸지 않습니다.

Verify는 리뷰와 같은 대상을 비교합니다. 범위 리뷰와 단일 커밋 리뷰에서는 고정된 커밋을 사용하고, 루트 커밋은 빈 트리와 비교합니다. 작업 공간 리뷰에서는 리뷰 시작 시 캡처한 동일한 스냅샷을 사용하며 이후 수정 사항은 반영하지 않습니다. 첫 요청에는 후보 전체와 변경 경로 목록이 들어가며, 리뷰 배경을 지정했다면 함께 전달합니다. 코드와 패치는 필요할 때 읽습니다. 검증이 도중에 중단되어도 이미 받은 유효한 판정은 적용하고 나머지 후보는 유지합니다. 중복 코멘트는 대표 코멘트가 타당하다고 판정되어 유지될 때만 제거합니다. 조사 횟수를 모두 쓰더라도 토큰 예산이 남으면 판정만 제출하는 마지막 요청을 한 번 보낼 수 있습니다. 컨텍스트가 차면 이력을 압축하지만 누적 토큰 예산을 소진한 뒤에는 새 요청을 보내지 않습니다.

Verify와 Analysis는 같은 두 버전을 비교하고 같은 파일 접근 규칙을 따르지만 변경 파일 목록은 다를 수 있습니다. 단일 커밋이나 커밋 범위를 리뷰할 때 Verify는 Review에서 Git이 감지한 이름 변경을 그대로 사용합니다. 추가되거나 삭제된 경로 중 하나라도 허용 범위를 벗어나면 Analysis는 제외된 파일을 읽지 않도록 내용이 완전히 같은 경우에만 이름 변경으로 인식합니다. 따라서 제외된 경로가 이름 변경과 무관하더라도 이름과 내용을 함께 바꾼 파일이 삭제와 추가로 나뉘어 표시될 수 있습니다.

제외된 파일은 목록에 경로와 제외 사유만 표시될 수 있으며 내용은 표시되지 않습니다. 목록을 줄여야 할 때는 후보 코멘트와 관련된 경로를 우선합니다.

세션에서 내보내는 코멘트는 최종 결과입니다. 리뷰를 재개하면 파일별 체크포인트의 필터링 전 후보와 새 리뷰의 후보를 합쳐 같은 규칙을 적용합니다. 재사용하는 파일의 변경 줄 수도 합계에 포함하지만 해당 파일을 다시 그룹화하지는 않습니다. 검증을 건너뛰면 이전에 기각한 코멘트가 다시 나타날 수 있습니다.

JSON 보고서의 `comments`에는 최종 게시된 코멘트만 들어갑니다. `verification`은 `status`, 초 단위로 반올림한 `elapsed`, `tokens`와 `input`, `kept`, `rejected`, `duplicates` 건수를 기록합니다. `decisions`는 적용된 판정만 후보 순서대로 나열하며, `kept`에는 미판정 후보도 포함됩니다. 각 판정에는 실행 내 `id`, 원본 `comment`, 사실 판단 `fact`(`supported`, `refuted`, `uncertain`), 처리 결과 `action`(`keep`, `reject`, `duplicate`)이 있으며 개별 사유는 없습니다. `duplicate_of`는 `comments`의 인덱스가 아니라 유지된 후보의 ID입니다.

`complete`는 모든 후보에 유효한 판정이 있음을 뜻합니다. `partial`에는 경고와 `reason`이 있으며 적용된 판정이 없을 수도 있습니다. `skipped`는 `elapsed: "0s"`이며 판정이 없습니다. `verification.reason`은 `disabled`, `no_candidates`, `review_incomplete`, `sparse_findings` 중 하나입니다. 단일 후보와 위 세 조건을 충족하는 복수 후보 모두 `sparse_findings`로 기록합니다.

### 중단된 리뷰 이어서 하기 {#resuming-interrupted-reviews}

`ocr review`는 실행할 때마다 세션 로그를 `~/.opencodereview/sessions/` 아래에
남깁니다. 텍스트 출력이 정상적으로 끝나면 리뷰 결과에만 집중하도록 세션 ID를 찍지
않습니다. 저장된 세션을 찾으려면 `ocr session list/show`를 쓰거나, `--format json`으로
기계가 읽는 출력에 `session_id`를 포함시키세요. 리뷰가 중간에 끊겼다면
저장된 세션을 나열한 뒤 같은 리뷰 대상을 가진 세션에서 이어서 실행합니다:

```bash
ocr session list
ocr session show <session-id>
ocr session comments <session-id>
ocr review --from main --to feature-branch --resume <session-id>
ocr review --commit abc123 --resume <session-id>
ocr review --resume <session-id>   # 워크스페이스(모드 플래그 없음)
```

이어서 하기는 의도적으로 엄격합니다. 이어받은 실행이 원래 실행과 똑같은 대상을 리뷰할
때만 체크포인트를 재사용합니다.

- 워크스페이스 리뷰를 재개하려면 기준 커밋과 선택한 미커밋 변경 사항이 부모 세션과 일치해야 합니다. `--resume`은 새 스냅샷을 한 번만 만들어 선택한 패치를 검증하고 같은 스냅샷으로 남은 Review 작업을 수행합니다. 이전 스냅샷이나 임시 커밋 SHA는 필요하지 않습니다.
  작업 트리를 직접 읽던 이전 버전의 세션도 기록된 입력을 검증할 수 있으면 재개할 수 있습니다. 이번에 제외된 파일을 이전 버전에서 선택했을 가능성이 있으면 재개할 수 없습니다. Git 속성 때문에 추가된 줄이 검증된 이전 체크포인트와 다르면 해당 파일을 다시 리뷰합니다. 재개할 때 Analysis를 시작하거나 소스를 작업 트리에서 직접 읽지 않습니다.
  검증 대상은 선택해 파싱한 diff이지 작업 트리의 바이트 전체가 아닙니다. 새 일반 텍스트 파일을 스테이징하거나 마지막 개행을 추가·삭제해도 정규화된 diff는 바뀌지 않습니다. 텍스트의 줄바꿈만 LF와 CRLF 사이에서 바꿔도 재개할 수 있습니다. 단, 심볼릭 링크의 대상 경로에 포함된 개행은 구분합니다. 내용이 실질적으로 바뀌면 재개할 수 없습니다.
- 리뷰 모드가 같아야 합니다. range 세션을 commit 리뷰로 이어받을 수 없습니다.
- 해석된 입력이 같아야 합니다. ref를 *어떻게 적었는지*는 따지지 않습니다. `abc1234`와
  `abc1234def`는 같은 커밋을 가리킵니다. 다만 같은 ref가 지금은 다른 diff로
  해석되거나, 규칙이나 필터가 선택 파일 집합을 바꿨다면 일부만 재사용하지 않고 이어서
  하기 자체를 거부합니다.
- 프로바이더나 모델을 바꾸려면 `--provider` / `--model`로 명시해야 합니다. 설정이나
  환경 변수를 통해 들어온 변경은 거부합니다.
- 원래 실행에 run manifest가 있어야 하며, 입력은 이 manifest와 대조해 검증합니다. 파일
  전달이 시작된 뒤에는 Ctrl-C를 눌러도 리뷰가 정상적으로 종료되면서 manifest를
  남기므로, 완료된 체크포인트는 계속 이어받을 수 있습니다. 정상 종료 전에 강제로 죽은
  프로세스와 run manifest보다 오래된 세션에는 manifest가 없습니다.
- 첫 라운드를 마치기 전에 그룹이 중단되면 후보 코멘트를 남겼더라도 그룹의 모든 파일을 다시 리뷰합니다. 이후 라운드에서 도구 호출 횟수나 토큰 한도에 도달하거나 제공업체 오류로 중단되면 체크포인트에는 마지막으로 완료한 라운드까지의 후보만 남습니다. 중단된 라운드의 후보도 이번 보고서에 표시될 수 있습니다. 완료된 그룹은 Verify가 모든 후보를 기각했더라도 재사용할 수 있습니다. 체크포인트가 없거나 읽을 수 없으면 해당 파일만 다시 리뷰합니다.
- 입력이 같더라도 이전 세션이 필터링된 댓글을 저장하는 구형 형식이나 알 수 없는 형식을 사용했다면 경고를 표시하고, 이전 댓글을 가져오지 않고 다시 리뷰합니다. 형식 변경은 소스 변경으로 간주하지 않습니다.
- `--preview`와 `--resume`은 함께 쓸 수 없습니다.

이어서 하기가 거부되면 아무것도 남지 않습니다. 세션도, manifest도, LLM 호출도
없습니다.

### 출력 {#output}

#### 텍스트(기본값, `--audience human`) {#text-default-audience-human}

리뷰가 진행되는 동안 진행 상황이 흘러나오고, 이어서 코멘트마다 블록이 하나씩
출력됩니다(흐린 유니코드 선으로 그린 `path:start-end` 머리글, 100칸으로 줄바꿈한
코멘트 본문, 그리고 제안이 있으면 색을 입힌 인라인 diff). 마지막에 실행 요약이
stdout에 남습니다:

```
[ocr] 17 file(s) changed, reviewing 9 in /path/to/repo
[ocr] Skipping image.png — filtered by path/extension rules
[ocr]   ▶ file_read "src/foo.go"
[ocr]   ✔ file_read (12ms)
[ocr] Plan completed for src/foo.go
…

─── src/foo.go:42-47 ───
Concurrent map access without a lock — wrap with sync.RWMutex.

- m[k] = v
+ mu.Lock(); defer mu.Unlock(); m[k] = v

…
[ocr] Summary: 9 file(s) reviewed, 14 comment(s), ~21344 token(s) used (input: ~18012, output: ~3332), 1m12s elapsed
```

#### 텍스트(agent, `--audience agent`) {#text-agent-audience-agent}

코멘트 출력은 같지만, 내부의 끌 수 있는 stdout writer로 진행 상황만 억제합니다
([`internal/stdout`](https://github.com/alibaba/open-code-review/blob/main/internal/stdout/stdout.go)).
CI에서 쓰거나 다른 Agent로 파이프할 때 이 모드를 쓰세요.

#### JSON {#json}

```bash
ocr review --format json --audience agent
```

문서는 언제나 stdout에 단독으로 나갑니다. 기본값인 `--audience human`에서는 리뷰가
도는 동안 `[ocr]` 진행 상황이 **stderr**로 흘러가므로, 오래 걸리는 실행을 지켜보면서도
stdout을 그대로 파서에 넘길 수 있습니다:

```bash
ocr review --format json > result.json   # 진행 상황은 터미널에 계속 보입니다
ocr review --format json | jq .summary   # stdout은 JSON 문서 하나입니다
```

진행 상황을 아예 없애려면 `--audience agent`를, 셸에서 버리려면 `2>/dev/null`을
쓰세요.

```json
{
  "status": "success",
  "llm": {
    "provider": "anthropic",
    "model": "claude-opus-5-5"
  },
  "summary": {
    "files_reviewed": 9,
    "comments": 1,
    "total_tokens": 21344,
    "input_tokens": 18012,
    "output_tokens": 3332,
    "elapsed": "1m12s"
  },
  "comments": [
    {
      "path": "src/foo.go",
      "content": "Concurrent map access without a lock — wrap with sync.RWMutex.",
      "start_line": 42,
      "end_line": 47,
      "existing_code": "m[k] = v",
      "suggestion_code": "mu.Lock(); defer mu.Unlock(); m[k] = v",
      "thinking": "Looking at line 42, the map …"
    }
  ]
}
```

최상위 필드:

| 필드         | 설명                                                                                                                                                                                                                                      |
| ------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `status`     | 출력에 `manifest` 필드가 있으면 그 터미널 상태입니다: `complete`, `partial`, `failed`, `skipped`. 없으면 `success`, `completed_with_warnings`, `completed_with_errors` 중 하나입니다. `skipped`는 리뷰할 파일이 없는 경우에도 사용됩니다. |
| `llm`        | 해석된 LLM 정보입니다. 정규화한 `model`은 항상 있고, `provider`는 이름이 있는 설정된 프로바이더일 때만 나옵니다.                                                                                                                          |
| `message`    | 선택. 사람이 읽는 요약입니다(예: `"No comments generated. Looks good to me."`).                                                                                                                                                           |
| `summary`    | 선택. 실행 집계입니다: `files_reviewed`, `comments`, `total_tokens`, `input_tokens`, `output_tokens`, `cache_read_tokens`(omitempty), `cache_write_tokens`(omitempty), `elapsed`. `skipped` 실행에서는 나오지 않습니다.                   |
| `comments`   | 항상 있으며 비어 있을 수 있습니다. 코멘트별 필드는 위 예시와 같습니다.                                                                                                                                                                    |
| `verification` | Review 전용. [코멘트 검증](#comment-verification) 상태, 소요 시간, 건수, 적용된 판정 및 원본 코멘트. |
| `tool_calls` | 도구 호출 합계에는 각 리뷰 그룹과 전체 검증 단계의 호출(`submit_verdicts` 포함)이 모두 포함됩니다. 재시도가 성공해도 이전에 실패한 호출은 합계에 포함됩니다. 실패 내역의 호출 번호는 두 단계에 걸쳐 순서대로 매겨지며, 검증 단계의 작업 키는 `__verify__`입니다. |
| `warnings`   | 선택. 서브 Agent가 하나 이상 실패했을 때 나오며, 각 항목이 해당 파일과 오류를 설명합니다.                                                                                                                                                 |
| `session_id` | 선택. 세션을 남긴 실행에 나옵니다. 호환되는 리뷰를 다시 시도할 때 `ocr review --resume <session-id>`에 넘기세요.                                                                                                                          |
| `resume`     | 선택. 이어서 한 실행에 나오며 `resumed_from`, `reused_files`, `rerun_files`, `previous_model`, `current_model`을 담습니다.                                                                                                                |

리뷰 대상 파일이 하나도 없으면 JSON 모드는 대신 `skipped` 응답을 내보냅니다. 호출한
쪽에서 "변경 없음"과 "지적 없음"을 구분할 수 있습니다:

```json
{
  "status": "skipped",
  "message": "No supported files changed.",
  "llm": {
    "provider": "anthropic",
    "model": "claude-opus-5-5"
  },
  "comments": []
}
```

### 종료 코드 {#exit-codes}

| 코드 | 뜻                                                                                                                                                         |
| ---- | ---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `0`  | 리뷰가 완료되었거나 건너뛰었습니다(코멘트가 없거나 치명적이지 않은 경고가 있을 수 있습니다). 설정된 예산 한도만으로 중단된 부분 리뷰도 `0`으로 종료됩니다. |
| `1`  | 치명적 오류 또는 시간 초과, 프로바이더 오류, 잘못된 설정과 같은 그룹별 실행 실패입니다. 오류를 반환하기 전에 부분 결과를 출력합니다.                       |

경고는 실행 중에 출력되며 JSON 모드에서는 `warnings` 배열에 추가됩니다.
실패한 파일과 실패 유형은 `manifest.coverage.failed`에서 확인할 수 있습니다.

**자동 검사.** `complete`는 파일 검토 범위를 나타냅니다. `code_comment` 호출이
거부되어도 리뷰는 `status: complete`와 종료 코드 `0`으로 끝날 수 있습니다.
같은 작업에서도 이후에 성공한 호출이 다른 문제를 보고했을 수 있으므로 앞서
거부된 의견을 다시 제출했다는 증거가 되지는 않습니다.

CI에서 전체 파일 검토와 댓글 제출 거부 0건을 요구한다면 `status`가 `complete`이고
`tool_calls.failure_by_tool.code_comment` 값이 0이거나 해당 키가 없는지 확인하세요.
개별 실패 내역은 `tool_calls.failure_details`에서 확인할 수 있습니다. 이 정책에서는
`code_search` 호출이 실패했다는 이유만으로 리뷰를 차단하지 않습니다.

## `ocr scan` {#ocr-scan}

Git diff 없이 파일 전체를 리뷰합니다. 각 파일의 현재 내용을 작업 트리에서 읽어 LLM에
보냅니다. 익숙하지 않은 코드베이스를 감사하거나 의미 있는 diff가 없는 디렉터리를 볼 때
유용합니다.

```text
ocr scan [flags]
ocr s      [flags]   (alias)
```

`--path`를 주지 않으면 저장소 전체를 스캔합니다.

### 플래그 {#flags}

| 플래그                  | 단축 | 기본값      | 설명                                                                                                                                                                                                                                                                                                                                                                                                                              |
| ----------------------- | ---- | ----------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--path <list>`         | -    | 저장소 전체 | 스캔할 저장소 기준 상대 디렉터리나 파일(쉼표 구분). 예: `internal/agent`, `internal/llm/client.go`. 선택자는 작업 트리의 실제 경로로 해석됩니다. 입력한 철자의 일치를 우선하므로 `src`가 같은 위치의 `SRC/`까지 선택하지 않으며, 대소문자를 구분하지 않는 파일 시스템(Windows, 기본 macOS)에서는 파일 시스템이 해석할 수 있는 다른 철자로도 해당 파일을 선택합니다. 존재하지 않는 경로를 지정하면 빈 스캔이 아니라 오류가 됩니다. |
| `--exclude <patterns>`  | -    | -           | 건너뛸 gitignore 형식 패턴(쉼표 구분). 예: `**/generated/*,*.pb.go`. `rule.json`의 excludes와 합쳐집니다.                                                                                                                                                                                                                                                                                                                         |
| `--output <path>`       | `-o` | stdout      | 스캔 결과를 UTF-8 파일로 씁니다(`-`는 stdout). 첫 쓰기 시점에 파일을 만들므로 실패한 실행은 기존 파일을 건드리지 않습니다. text 형식에서는 ANSI 색 코드를 자동으로 제거합니다.                                                                                                                                                                                                                                                    |
| `--preview`             | `-p` | `false`     | LLM을 호출하지 않고 파일을 나열하고 필터링합니다. 파일 목록, 리뷰 대상과 제외 대상 개수, 전체 라인 수, 파일별 제외 사유를 출력합니다. `--format json`은 지원하지만 `--format sarif`는 지원하지 않습니다.                                                                                                                                                                                                                          |
| `--resume <session-id>` | -    | -           | 이전 스캔을 재개합니다. `ocr session list`에서 세션 ID를 확인하고 기존 `--path` 범위를 그대로 사용합니다.                                                                                                                                                                                                                                                                                                                         |

```bash
ocr scan --preview                              # 무엇을 스캔할지 확인
ocr scan --path internal/agent                  # 디렉터리 하나만 스캔
ocr scan --path internal/agent,internal/llm/client.go
ocr scan --exclude '**/generated/*,*.pb.go'
```

전체 플래그 목록은 `ocr scan -h`로 확인하세요.

## `ocr session` {#ocr-session}

`~/.opencodereview/sessions/` 아래에 저장된 로컬 리뷰 세션 로그를 나열하고 살펴봅니다.
세션 ID를 찾거나, 파일별 체크포인트 상태를 확인하거나, 중단된 range·commit 리뷰를
이어서 할 때 씁니다.

```text
ocr session <sub-command>
ocr sessions <sub-command>   (alias)

Sub-commands:
  list, ls        List recent review sessions for the current repo
  show <id>       Show one session's metadata and per-file items
  comments <id>   Show the review comments recorded in one session
```

### `ocr session list` {#ocr-session-list}

```bash
ocr session list
ocr session list --limit 50
ocr session list --json
```

| 플래그          | 기본값        | 설명                                                  |
| --------------- | ------------- | ----------------------------------------------------- |
| `--repo <path>` | 현재 디렉터리 | 세션을 나열할 저장소.                                 |
| `--json`        | `false`       | 세션 요약을 JSON으로 출력합니다.                      |
| `--limit <n>`   | `20`          | 나열할 세션 수를 제한합니다. `0`이면 제한이 없습니다. |

### `ocr session show` {#ocr-session-show}

기본적으로 저장된 모든 저장소의 세션에서 ID를 검색합니다. `--repo .`을 지정하면
기존처럼 현재 디렉터리 범위로 검색을 제한할 수 있습니다.

기본 전역 검색에서는 ID가 유일하면 worktree를 전환하거나 원래 체크아웃을 삭제한 후에도
세션을 확인할 수 있습니다. 여러 저장소에 같은 ID가 저장되어 있으면 후보 저장소를 나열하며,
`--repo`로 하나를 선택해야 합니다. 현재 `--repo`에는 실제로 존재하는 저장소 디렉터리를
지정해야 하므로, ID가 중복되고 확인하려는 세션의 원래 체크아웃이 삭제된 경우에는
해당 세션을 선택할 수 없습니다.

이어서 한 실행이라면 어떤 실행을 이어받았는지, 그 과정에서 프로바이더나 모델이 바뀌었다면
무엇에서 무엇으로 바뀌었는지도 함께 출력합니다.

```bash
ocr session show <session-id>
ocr session show --json <session-id>
ocr session show --repo . <session-id>
ocr session show --repo /path/to/repo <session-id>
```

| 플래그          | 기본값      | 설명                                                                                          |
| --------------- | ----------- | --------------------------------------------------------------------------------------------- |
| `--repo <path>` | 모든 저장소 | 세션 검색 범위를 지정한 저장소 디렉터리로 제한합니다. 해당 디렉터리는 실제로 존재해야 합니다. |
| `--json`        | `false`     | 세션 메타데이터와 파일별 항목을 JSON으로 출력합니다.                                          |

### `ocr session comments` {#ocr-session-comments}

세션에 저장된 리뷰 코멘트를 모두 출력하며, `ocr review`의 터미널 출력과 같은
형식으로 보여줍니다(경로, 라인 범위, 심각도 배지, 제안 diff).

```bash
ocr session comments <session-id>
ocr session comments --json <session-id>
ocr session comments --severity high <session-id>
ocr session comments --severity critical,high --category bug,security <session-id>
```

| 플래그              | 기본값        | 설명                                                           |
| ------------------- | ------------- | -------------------------------------------------------------- |
| `--repo <path>`     | 현재 디렉터리 | 살펴볼 세션이 속한 저장소.                                     |
| `--json`            | `false`       | 코멘트를 JSON 배열로 출력합니다.                               |
| `--severity <list>` | 전체          | 포함할 심각도(쉼표 구분): `critical`, `high`, `medium`, `low`. |
| `--category <list>` | 전체          | 포함할 분류(쉼표 구분). 예: `bug`, `security`.                 |

### `ocr session compare` {#ocr-session-compare}

두 세션의 지적을 네 갈래로 묶습니다. **새로 생긴 것**(뒤 세션에만 있음), **남아 있는
것**(양쪽에 있음), **해결된 것**(앞 세션에만 있음), **리뷰하지 않은 것**(앞 세션에는
있지만 뒤 세션이 아예 보지 않은 파일이라 해결된 것으로 세지 않음)입니다.

지적은 라인 번호가 아니라 경로와 분류, 문제가 된 코드 조각으로 대조합니다. 그래서
파일 안에서 위치만 밀린 지적은 여전히 남아 있는 것으로 잡힙니다. after 세션의 실행
매니페스트에 파일 이름 변경이 기록되어 있으면 대조 전에 이전 경로를 새 경로로 바꿉니다.

```bash
ocr session compare <before-session-id> <after-session-id>
ocr session diff <before-session-id> <after-session-id>
ocr session compare --json <before-session-id> <after-session-id>
```

두 세션은 같은 저장소에 속해야 하며, 그렇지 않으면 명령이 실패합니다. 리뷰 모드가
다를 때는 stderr에 경고만 출력하므로 `--json` 출력은 그대로 파이프할 수 있습니다.

| 플래그          | 기본값        | 설명                                                                              |
| --------------- | ------------- | --------------------------------------------------------------------------------- |
| `--repo <path>` | 현재 디렉터리 | 비교할 세션이 속한 저장소.                                                        |
| `--json`        | `false`       | 비교 결과를 JSON으로 출력합니다(`new`, `persisting`, `resolved`, `not_reviewed`). |

### `ocr session export` {#ocr-session-export}

세션 하나를 단일 HTML 파일로 렌더링합니다. 뷰어의 스타일시트와 스크립트가
인라인으로 들어가므로, 결과물은 네트워크 접근 없이 `file://`로 열리며 CI가
리뷰 결과를 빌드 아티팩트로 보관할 수 있습니다.

```bash
ocr session export -o review.html
ocr session export 20250601-100000-abc123 -o review.html
```

세션 id를 주지 않으면 해당 저장소의 가장 최근 세션을 내보냅니다. 성공한
`ocr review`는 세션 id를 출력하지 않기 때문에 이것이 기본값입니다. `-o`를 주지
않으면 HTML은 표준 출력으로 나갑니다.

내보낸 페이지에는 세션이 기록한 리뷰 대상 소스 발췌가 들어 있습니다. 공개하기
전에 저장소 자체와 같은 수준으로 주의해서 다루세요.

| 플래그                  | 기본값        | 설명                                 |
| ----------------------- | ------------- | ------------------------------------ |
| `--repo <path>`         | 현재 디렉터리 | 내보낼 세션이 속한 저장소.           |
| `--output <path>`, `-o` | 표준 출력     | HTML을 표준 출력 대신 파일로 씁니다. |

### `ocr session rm` {#ocr-session-rm}

`~/.opencodereview/sessions/`에 저장된 세션 하나를 삭제합니다. 세션에 Analysis 보고서가 있으면 해당 보고서와 근거, 로그도 함께 삭제됩니다.

```bash
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --yes
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --repo ~/work/my-project
```

id만으로 충분하므로 어느 디렉터리에서든 실행할 수 있습니다. 같은 id가 여러
저장소에 저장되어 있으면 후보를 보여주고 아무것도 삭제하지 않습니다. `--repo`로
하나를 지정하세요.

세션의 저장소, 브랜치, 시작 시각, 파일 수, 댓글 수를 출력하고 확인을 요청합니다.
**비대화형 stdin은 "아니오"로 처리되므로**, 파이프라인이나 CI 작업에서 프롬프트를
건너뛰려면 `--yes`(`-y`)를 전달해야 합니다.

메타데이터를 해석할 수 없는 세션도 삭제할 수 있습니다. 아예 읽을 수 없는 경우에는
삭제하지 않고 오류를 보고합니다. `--repo`를 지정하면 다른 저장소를 기록했거나
저장소를 기록하지 않은 세션은 거부됩니다. 그때는 id만으로 삭제하세요.

| 플래그          | 기본값      | 설명                                  |
| --------------- | ----------- | ------------------------------------- |
| `--repo <path>` | 모든 저장소 | 이 저장소 아래에서만 세션을 찾습니다. |
| `--yes`, `-y`   | `false`     | 확인 프롬프트를 건너뜁니다.           |

## `ocr rules` {#ocr-rules}

규칙을 들여다보는 명령입니다. 하위 명령은 하나뿐입니다:

```text
ocr rules check [flags] <file-path>

Flags:
  --repo <path>    검사할 프로젝트 디렉터리(기본값: 현재 디렉터리).
                   Git 작업 트리 안에서는 작업 트리의 루트에서 규칙을 불러옵니다.
  --rule <path>    Path to a custom rule JSON file
```

주어진 파일 경로를 받으면 OCR은 다음을 수행합니다.

1. 네 겹의 규칙 사슬(커스텀 → 프로젝트 → 전역 → 시스템)을 따라갑니다.
2. 처음 일치하는 규칙을 고릅니다.
3. **출처 계층**, 일치한 **glob 패턴**, 해석된 **규칙 내용**을 출력합니다.

```bash
$ ocr rules check src/main/java/com/example/Foo.java
File: src/main/java/com/example/Foo.java
Source: System built-in
Pattern: **/*.java
Rule:
────────────────────────────────────────
<contents of internal/config/rules/rule_docs/java.md>
────────────────────────────────────────
```

"내 커스텀 규칙이 왜 안 걸리지?"를 파헤칠 때 유용합니다. 우선순위 전체는
[리뷰 규칙](../review-rules/)을 참고하세요.

## `ocr config` {#ocr-config}

키를 `~/.opencodereview/config.json`에 저장하고 대화형 설정 TUI를 제공합니다. 하위
명령은 네 가지입니다:

```text
ocr config set <key> <value>
ocr config unset <key>                     Clear a saved key
ocr config provider                        Interactive provider setup
ocr config model                           Interactive model selection
```

- **`set`** — 설정값 하나를 대화 없이 기록합니다. `effort`는 `low` / `medium` /
  `high`를 받아 모든 실행의 기본 리뷰 강도를 정하며, `--effort`가 실행 단위로 이를
  덮어씁니다.
- **`unset`** — 저장된 키를 지웁니다. `provider`, `max_tokens`, `effort`,
  `custom_providers.<name>`, `mcp_servers.<name>`을 지원합니다. `effort`를 지우면
  기본값인 `medium` 프리셋으로 돌아갑니다. 지운 프로바이더가 활성 상태였다면
  `provider`와 `model`도 함께 지워지므로, `ocr config provider`로 새로 고르세요.
- **`provider`** — 대화형 프로바이더 설정 TUI를 띄웁니다(추가 인자 없음. 대화 없이
  설정하려면 `ocr config set provider <name>`을 쓰세요).
- **`model`** — 대화형 모델 선택 TUI를 띄웁니다(추가 인자 없음. 대화 없이 설정하려면
  `ocr config set model <name>`을 쓰세요).

키 전체 목록과 스키마, 예시는 [설정](../configuration/)을 참고하세요.

## `ocr auth` {#ocr-auth}

`ocr auth login`, `status`, `logout`은 기본적으로 Sign in with ChatGPT를 사용합니다. 명시적인 `--provider chatgpt`도 계속 지원합니다.

`chatgpt` provider는 공개 Sign in with ChatGPT 흐름을 사용합니다. [ChatGPT 미리보기 안내](../chatgpt-preview/)를 참조하세요.

```bash
ocr auth login --provider chatgpt
ocr auth login --provider chatgpt --no-browser
ocr auth login --provider chatgpt --enable-plan
ocr auth login --provider chatgpt --new-account
ocr auth status --provider chatgpt
ocr auth select <saved-client-id> --provider chatgpt
ocr auth logout --provider chatgpt --account <saved-client-id>
ocr llm models
```

`ocr auth`는 `--provider chatgpt` 및 `--account <client-id>`를 받으며 `login`은 `--no-browser`, `--new-account`, `--enable-plan`도 받습니다. ChatGPT는 `--device`를 지원하지 않습니다. `--enable-plan`은 저장된 등록에 대한 동의를 요청하며 `--new-account`와 함께 사용할 수 없습니다. 모델 목록은 계정별로 다르며 목록에 없어도 명시적 모델을 사용할 수 있습니다. 이 provider의 `extra_body`는 `reasoning`, `text`, `prompt_cache_key`만 지원합니다. 계정 관리, 권한 및 제한은 [ChatGPT 미리보기 안내](../chatgpt-preview/)를 참조하세요.

## `ocr llm` {#ocr-llm}

LLM 유틸리티 명령입니다. 하위 명령은 세 가지입니다:

```text
ocr llm <sub-command>

Sub-commands:
  test         Send a test conversation to the configured LLM model
  providers    List all built-in LLM providers
  models       List current account-specific ChatGPT models
```

### `ocr llm test` {#ocr-llm-test}

```text
ocr llm test
```

`ocr review`와 똑같은 방식으로 LLM 엔드포인트를 해석한 뒤,
[`internal/config/testconnection/task.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/testconnection/task.json)에
담긴 정해진 채팅 요청을 한 번 보내고 다음을 출력합니다:

```
Source: <which strategy was used>
URL:    <endpoint URL>
Model:  <effective model>
<the model's reply>
✓ Connection test successful
```

0이 아닌 종료 코드는 엔드포인트 설정이 덜 됐거나 요청이 실패했다는(네트워크·인증·모델
오류) 뜻입니다. 둘 중 무엇인지는 오류 메시지가 알려 줍니다.

### `ocr llm providers` {#ocr-llm-providers}

```text
ocr llm providers [--json]
```

내장 LLM 프로바이더를 세 열짜리 표로 나열합니다:

```
Built-in providers:
  NAME        PROTOCOL    BASE URL
  ----        --------    --------
  anthropic   anthropic   https://api.anthropic.com
  …
```

이어서 `ocr config provider`로 대화형 설정을 하거나 `ocr config set provider <name>`으로
대화 없이 설정하라는 안내가 따라붙습니다.

| Flag     | 기본값  | 설명                                                                    |
| -------- | ------- | ----------------------------------------------------------------------- |
| `--json` | `false` | 표 대신 프로바이더 메타데이터와 모델 카탈로그를 JSON 배열로 출력합니다. |

## `ocr viewer` {#ocr-viewer}

```text
ocr viewer [flags]

Flags:
  --addr <address>   listen address (default: localhost:5483)
  --open <mode>      when to open the browser: auto, always, never (default: auto)

Examples:
  ocr viewer                     # start and open the browser
  ocr viewer --addr :3000        # bind to all interfaces on port 3000
  ocr viewer --open=never        # just print the URL
  ocr viewer --open=always       # force it when auto declines (piped output, WSL)
```

`~/.opencodereview/sessions/...`를 읽어 지난 리뷰 세션을 브라우저에서 보기 좋게
렌더링하는 내장 HTTP 서버를 띄웁니다. [세션 뷰어](../viewer/)를 참고하세요.

`--open=auto`는 stdout이 터미널이 아닐 때, `SSH_CONNECTION`이 설정되어 있고
전달된 디스플레이가 없을 때, 또는 Linux에서 `DISPLAY`와 `WAYLAND_DISPLAY`가 모두
없을 때 브라우저 열기를 건너뜁니다. 그 이유는 URL과 함께 출력됩니다. auto가 열지
않지만 실제로는 브라우저에 닿을 수 있다면 `--open=always`를 사용하세요.

## `ocr version` {#ocr-version}

```text
ocr version
ocr --version
ocr -V
```

빌드 시점에 새겨진 버전, 짧은 Git 커밋(있을 때), 플랫폼(`<GOOS>/<GOARCH>`), 빌드
날짜(있을 때), GitHub URL(`https://github.com/alibaba/open-code-review`)을 출력합니다.

## ocr completion {#ocr-completion}

`ocr`의 셸 자동 완성 스크립트를 만들어, 셸에서 명령 이름과 플래그, 인자를 탭으로
완성할 수 있게 합니다.

### Bash {#bash}

현재 세션에만 적용:

```bash
source <(ocr completion bash)
```

계속 적용(Linux):

```bash
ocr completion bash > /etc/bash_completion.d/ocr
```

계속 적용(macOS):

```bash
ocr completion bash > $(brew --prefix)/etc/bash_completion.d/ocr
```

### Zsh {#zsh}

셸 자동 완성이 아직 켜져 있지 않다면 한 번만 켜 둡니다:

```bash
echo "autoload -U compinit; compinit" >> ~/.zshrc
```

그런 다음 자동 완성을 계속 적용되도록 넣습니다:

```bash
ocr completion zsh > "${fpath[1]}/_ocr"
```

새 셸을 열어야 적용됩니다.

### Fish {#fish}

현재 세션에만 적용:

```bash
ocr completion fish | source
```

계속 적용:

```bash
ocr completion fish > ~/.config/fish/completions/ocr.fish
```

### PowerShell {#powershell}

현재 세션에만 적용:

```powershell
ocr completion powershell | Out-String | Invoke-Expression
```

계속 적용 — 스크립트를 한 번 만든 뒤 프로필에서 불러옵니다:

```powershell
ocr completion powershell > ocr.ps1
```

PowerShell 프로필에 `ocr.ps1`을 점으로 불러오는 줄을 추가하세요.

## 팁과 주의점 {#tips-gotchas}

- `--audience agent`는 `--format json`을 **뜻하지 않고**, `--format json`도 조용한
  터미널을 뜻하지 않습니다. 둘은 서로 다른 것을 다룹니다. 하나는 조용한 UI, 다른
  하나는 구조화된 페이로드입니다. `--format json`만 주면 진행 상황은 stderr에 계속
  보입니다. 이를 없애려면 `--audience agent`를 더하세요.
- `--background`는 리뷰 품질에 가장 크게 작용하는 플래그입니다. 다른 Agent에서
  호출할 때는 요구사항이나 PR 설명을 반드시 함께 넘기세요.
- diff만으로 `MAX_TOKENS`(기본값 `200000`)의 80%를 넘는 파일은 LLM을 호출하기 전에
  버립니다. 로그에는 남지만 실행이 실패하지는 않습니다.
- `MAX_TOKENS`는 **프롬프트**만 제한합니다. 모델의 출력은
  `MAX_COMPLETION_TOKENS`(`16384`)가 따로 제한하므로, 컨텍스트가 큰 모델을 쓰려고
  `--max-tokens`를 올려도 출력 비용은 늘지 않습니다.
- 변경된 라인 수가 `PLAN_MODE_LINE_THRESHOLD`(`50`, 그룹에서 가장 큰 파일 하나에
  적용)와 `PLAN_MODE_GROUP_LINE_THRESHOLD`(`100`, 파일이 2개 이상인 그룹의 변경량
  합계에 적용)를 모두 밑돌면 plan 단계를 **자동으로 건너뜁니다**.
- 리뷰 전에 메타데이터만 보는 저렴한 LLM 호출 한 번으로 파일을 의미 단위 그룹으로
  묶으므로, 서로 관련된 변경(핸들러 + 서비스 + 테스트)을 한 대화에서 함께 리뷰합니다.
  묶기에 실패하면 조용히 파일당 그룹 하나로 되돌아갑니다.
- 리뷰가 얕게 느껴질 때 가장 저렴한 품질 조절 수단은 `--effort high`입니다. 빠르게
  훑기만 하면 될 때는 `--effort low`가 기본값 대비 비용을 대략 절반으로 줄여 줍니다.

## 관련 문서 {#see-also}

- [빠른 시작](../quickstart/) — 설치하고 첫 리뷰를 실행합니다.
- [설정](../configuration/) — 플래그 뒤에 있는 환경 변수와 설정 키입니다.
- [리뷰 규칙](../review-rules/) — `--rule` 플래그와 규칙 해석 방식입니다.
- [연동](../integrations/agent-skill/) — Agent와 CI에서 `ocr review`를 호출하는
  방법입니다.
