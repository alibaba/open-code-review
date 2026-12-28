---
title: Claude Code
---

함께 제공되는 명령을 설치하면
[Claude Code](https://docs.anthropic.com/en/docs/claude-code) 안에서 OCR이 처음부터
끝까지 실행됩니다. diff를 리뷰하고, 발견한 문제를 분류하고, 반영할 만한 항목은
자동으로 수정까지 합니다.

## 설치 {#install}

**Claude Code 안에서** 다음 두 명령을 실행하세요:

```bash
/plugin marketplace add alibaba/open-code-review
/plugin install open-code-review@open-code-review
```

`/open-code-review:review` 슬래시 명령이 등록되며, 이후 `/plugin`으로 계속 업데이트할
수 있습니다.

## 리뷰 실행 {#usage}

`/open-code-review:review` → [모델 설정](../configuration/)

`/open-code-review:delegate-review` → [위임 모드](../integrations/delegate/)

```
/open-code-review:review
/open-code-review:review review this PR against main
/open-code-review:review focus on race conditions in commit abc123
```

<details>
<summary>명령이 하는 일</summary>

명령 프롬프트는 짧습니다. 세 단계로 끝납니다.

1. **리뷰 실행.** 요청에서 유추한 플래그로 `ocr review --audience agent`를
   호출합니다(요구사항 맥락을 설명했다면 `--background`도 함께 붙습니다). 출력은
   5분 타임아웃으로 수집합니다.
2. **필터링과 평가.** 각 코멘트를 **High** / **Medium** / **Low**로 분류합니다.
   확신이 낮은 코멘트(오탐으로 보이거나, 사소한 지적이거나, 맥락이 부족한 항목)는
   조용히 버리고 나머지만 보여 줍니다.
3. **수정.** 반영할 만한 High/Medium 항목을 자동으로 고칩니다.
   [Agent Skill](../agent-skill/)과 달리 이 명령은 **기본적으로 자동 수정**합니다.
   "diff만 보여 줘"가 아니라 "리뷰하고 정리까지 해 줘" 흐름에 맞춘 선택입니다.

코드를 건드리기 전에 묻게 하거나 분류 기준을 더 엄격하게 바꾸고 싶다면 프롬프트의
로컬 사본을 편집하세요. Claude Code는 호출할 때마다 명령을 다시 읽으므로 재시작할
필요가 없습니다.

</details>

<details>
<summary>명령 파일 직접 복사</summary>

플러그인 마켓플레이스를 거치지 않으려면 명령 파일을 `.claude/commands/`에 바로
넣으면 됩니다. 이때는 `:review` 접미사 없이 `/open-code-review`로 등록됩니다.

**프로젝트 수준**(저장소에 함께 커밋해 팀이 공유):

```bash
mkdir -p .claude/commands
curl -o .claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

**사용자 수준**(머신의 모든 프로젝트에서 사용):

```bash
mkdir -p ~/.claude/commands
curl -o ~/.claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

</details>

[FAQ](../faq/)
