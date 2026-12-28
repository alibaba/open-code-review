---
title: Agent Skills
---

먼저 에이전트를 선택하고 리뷰할 모델을 정하세요. 두 모드 모두 Git 2.41 이상과 `ocr` CLI가 필요합니다. [코딩 에이전트](../integrations/coding-agents/)

## 설치 {#install}

스킬을 사용할 프로젝트 안에서 실행하세요:

```bash
npx skills add alibaba/open-code-review --skill open-code-review
```

이 명령은
[스킬 레지스트리](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md)에서
스킬 디렉터리를 가져와 프로젝트에 넣습니다. 스킬 규약을 따르는 코딩 Agent라면 다음
호출부터 이를 인식합니다. 같은 명령을 다시 실행하면 스킬이 최신 버전으로 갱신됩니다.

> **사전 요구 사항:** 네이티브 모드에는 로컬에 설정된 OCR 모델 공급자가 필요합니다.
> 자격 증명을 대화에 붙여 넣지 마세요. `ocr`이 없을 때의 문제 해결 절차에는
> `npm install -g @alibaba-group/open-code-review` 설치가 포함됩니다.
> GitHub PR 모드에만 Python 3와 인증된 `gh`도 필요합니다. [설정](../../configuration/)을 참고하세요.

## 리뷰 실행 {#usage}

```text
open-code-review로 로컬 변경 사항을 리뷰해 주세요.
```

에이전트 구독을 쓰려면 `open-code-review-delegate`를 요청하세요. 에이전트의 사용 제한과 요금이 적용됩니다.

```bash
npx skills add alibaba/open-code-review --skill open-code-review-delegate
```

```text
open-code-review-delegate로 로컬 변경 사항을 리뷰해 주세요.
```

[GitHub PR](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md) · [FAQ](../faq/)

<details>
<summary>수동 복사 (시스템 전역)</summary>

프로젝트마다 설치하는 대신 전역에 두고 싶다면 스킬 폴더를 스킬 디렉터리로
복사하세요:

```bash
mkdir -p ~/.claude/skills
cp -R /path/to/open-code-review/skills/open-code-review ~/.claude/skills/
```

이렇게 하면 그 머신의 모든 프로젝트에서 스킬을 쓸 수 있습니다.

</details>

### Google Antigravity

두 스킬 모두 Git 2.41 이상과 `ocr` CLI가 필요합니다.

```bash
agy plugin install https://github.com/alibaba/open-code-review
```

로컬 저장소에서 설치하려면 OCR 저장소 루트에서 `bash .antigravity-plugin/install-local.sh`를 실행하세요(Windows에서는 Git Bash 사용). 스크립트는 `HEAD`에서 플러그인 파일을 추출해 설치합니다.

`agy plugin list --json`으로 두 스킬이 모두 설치되었는지 확인한 뒤, 리뷰할 프로젝트 디렉터리에서 `agy`를 실행하세요. 이미 열려 있는 CLI 세션에 리뷰 명령이 보이지 않으면 `/skills reload`를 실행하세요.

- `/open-code-review`는 OCR에 설정한 모델로 코드를 리뷰합니다.
- `/open-code-review-delegate`는 현재 Antigravity 세션의 모델로 변경 사항을 리뷰하고 결과를 보고합니다. [위임 모드](https://open-codereview.ai/docs/delegate)에서는 로컬 `ocr` CLI가 대상 파일을 선택하고 리뷰 규칙을 제공합니다.

[코딩 에이전트](../integrations/coding-agents/) · [위임 모드](../integrations/delegate/)
