---
title: CI/CD
---

풀 리퀘스트(PR)나 병합 요청(MR)의 변경 사항을 OCR로 리뷰하고 해당 줄에 의견을 게시합니다. 사용 중인 플랫폼을 선택하세요.

[GitHub Actions](#github-actions) · [GitLab CI](#gitlab-ci) · [기타 플랫폼](#other-platforms)

## GitHub Actions {#github-actions}

### 워크플로 설치 {#github-setup}

기본 브랜치의 `.github/workflows/ocr-review.yml`에 [ocr-review.yml](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/ocr-review.yml)을 저장하세요. 변경 사항을 읽고 댓글을 게시할 수 있도록 `contents: read`와 `pull-requests: write` 권한을 유지하세요.

`pull_request_target`의 `opened`, `synchronize`, `reopened` 이벤트에서 실행됩니다. 멤버, 소유자, 협업자는 `/open-code-review` 또는 `@open-code-review`로 시작하는 PR 댓글로 다시 실행할 수 있습니다.

> 포크에서 온 PR도 `pull_request_target`으로 저장소 보안 비밀에 접근할 수 있습니다. 신뢰할 수 있는 기준 브랜치 체크아웃과 댓글 작성자 확인을 유지하세요. 이 작업에서 신뢰할 수 없는 PR 코드를 실행하지 마세요.

### 모델 설정 {#required-secrets}

**Settings → Secrets and variables → Actions**

| 위치 | 이름 | 값 |
|---|---|---|
| Secrets | `OCR_LLM_URL` | 모델 API 엔드포인트 |
| Secrets | `OCR_LLM_AUTH_TOKEN` | API 토큰 |
| Variables | `OCR_LLM_MODEL` | 모델 ID |
| Variables | `OCR_LLM_USE_ANTHROPIC` | `true`: Anthropic Messages · `false`: OpenAI Chat Completions |

작은 코드 변경이 포함된 PR을 열고 Actions에서 **OpenCodeReview PR Review** 결과를 확인하세요. PR에서 요약과 인라인 댓글을 볼 수 있습니다.

### 액션 입력값 {#action-inputs}

`alibaba/open-code-review@main`의 기존 `with:`에 필요한 입력값을 추가하세요. 댓글로 재실행할 때 올바른 커밋을 사용하도록 모델 설정, `base_ref`, `head_sha`를 유지하세요.

```yaml
language: English
effort: medium
review_concurrency: '4'
stream_progress: 'true'
```

| 입력값 | 용도 |
|---|---|
| `ocr_version` | Action 참조와 별개인 CLI 버전. 기본값은 `latest`이며 1.9.6 이상 안정 버전이 필요합니다. |
| `effort` | 리뷰 라운드 설정: `low` / `medium` / `high` · CLI ≥ 1.10.0 |
| `max_tokens_budget` | 입출력 토큰 합계의 소프트 한도. `0`은 무제한입니다. 소진 시 리뷰 범위를 확인하세요. |
| `stream_progress` | 작업 로그에 진행 상황 표시. `true` → CLI ≥ 1.9.8 |
| `background` | [이번 리뷰의 배경 정보](../../reviewing-requirements/) |
| `rule` | [규칙 파일 경로](../../review-rules/) |
| `llm_protocol` | `anthropic` / `openai` / `openai-responses` (`llm_use_anthropic`보다 우선) |
| `llm_reasoning_effort` | `minimal` / `low` / `medium` / `high` / `max` · OpenAI 호환 프로토콜 전용. `llm_extra_body`의 `reasoning_effort`가 우선합니다. |
| `github_token` | 기본 댓글 게시 토큰은 `GITHUB_TOKEN`입니다. [GitHub App 예시](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/README.md#customize-the-review-comment-author-with-github-app)를 참고하세요. |

[action.yml](https://github.com/alibaba/open-code-review/blob/main/action.yml) · [JSON / SARIF](../../cli-reference/#output) · [추가 예시](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/README.md)

### 문제 해결 {#github-troubleshooting}

- **실행되지 않는 경우** **Settings → Actions → Policies**의 [워크플로 정책](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution#creating-a-workflow-execution-policy)을 확인하세요. 공개 저장소에서는 이 워크플로에 `pull_request_target`을 명시적으로 허용하고 댓글로 재실행하려면 `issue_comment`도 허용하세요.
- **리뷰가 불완전한 경우** 실행 아티팩트에서 `ocr-stderr.log`와 `ocr-result.json`의 `manifest.coverage`를 확인하세요. 예산이 소진되어 일부만 검토해도 성공으로 종료될 수 있습니다.

## GitLab CI {#gitlab-ci}

### 두 파일 설치 {#gitlab-setup}

두 파일을 저장소 루트에 복사하세요. [`.gitlab-ci.yml`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/.gitlab-ci.yml)은 병합 요청에서 OCR을 실행하고 [`post_review.py`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/post_review.py)는 요약과 인라인 토론을 게시합니다.

기존 파이프라인이 있다면 템플릿을 `ci/ocr-review.yml`로 저장해 기존 설정에 포함하고 `stages`에 `review`를 추가하세요. 스크립트는 루트에 두거나 작업의 호출 경로를 변경하세요.

```yaml
include:
  - local: 'ci/ocr-review.yml'
```

### CI/CD 변수 {#gitlab-variables}

**Settings → CI/CD → Variables**

`OCR_LLM_URL`, `OCR_LLM_AUTH_TOKEN`, `OCR_LLM_MODEL`을 설정하고 토큰은 마스킹하세요. 템플릿은 OpenAI Chat Completions를 사용하고 `llm.extra_body`로 사고 모드를 끕니다. 실행 전에 제공자에 맞게 `llm.use_anthropic`과 `llm.extra_body`를 확인하세요.

게시에는 `api` 범위의 `GITLAB_API_TOKEN`을 권장합니다. 없으면 `CI_JOB_TOKEN`을 사용하지만 댓글 권한이 없을 수 있습니다. 신뢰할 수 있는 작업에만 자격 증명을 제공하세요.

| 선택 변수 | 용도 |
|---|---|
| `OCR_VERSION` | CLI 버전 고정 · 기본값: `latest` |
| `OCR_LANGUAGE` | 리뷰 언어 |
| `OCR_BACKGROUND` | `--background` |
| `OCR_RULE` | `--rule` |
| `OCR_REVIEW_CONCURRENCY` | `--concurrency` |

### 결과 확인 {#gitlab-results}

병합 요청을 열고 `code-review` 작업을 확인하세요. 리뷰가 실패해도 작업은 확보한 결과를 게시하려고 시도합니다. 아티팩트를 다운로드해 `.ocr/ocr-result.json`과 `.ocr/ocr-stderr.log`를 확인하세요.

- `Cannot find merge-base` → 공통 조상을 찾을 수 있도록 `GIT_DEPTH: 0`을 유지하세요.
- `403` → 게시 계정의 프로젝트 권한, 토큰 범위, GitLab 인스턴스를 확인하세요.

[GitLab 예시 및 고급 설정](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/README.md)

## 기타 플랫폼 {#other-platforms}

[Bitbucket Pipelines](https://github.com/alibaba/open-code-review/blob/main/examples/bitbucket_pipelines/README.md) · [CodeUp](https://github.com/alibaba/open-code-review/blob/main/examples/codeup_ci/README.md) · [GitFlic](https://github.com/alibaba/open-code-review/blob/main/examples/gitflic_ci/README.md) · [Gerrit](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/README.md) · [Azure Pipelines](https://github.com/alibaba/open-code-review/blob/main/examples/azure_pipelines/README.md)

[CLI 레퍼런스](../../cli-reference/) · [모델 설정](../../configuration/) · [고급 설정](../../advanced-configuration/)
