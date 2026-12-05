---
title: Command (Claude Code 플러그인)
sidebar:
  order: 2
---

함께 제공되는 명령을 설치하면
[Claude Code](https://docs.anthropic.com/en/docs/claude-code)에서 OCR로 변경 사항을
리뷰할 수 있습니다. 명령은 OCR의 지적을 검증하고, 안전하고 적절한 수정은
기본적으로 적용합니다.

## 저장소에 포함된 것 {#what-ships-in-the-repo}

저장소에는 Claude Code 플러그인이
[`plugins/open-code-review/claude-code/`](https://github.com/alibaba/open-code-review/tree/main/plugins/open-code-review/claude-code)
아래에 들어 있습니다. 명령 프롬프트 자체는
[`plugins/open-code-review/claude-code/commands/review.md`](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/claude-code/commands/review.md)에
있으며, 아래에서 설명하는 워크플로의 기준이 되는 파일입니다.

## 설치 {#install}

### 방법 1: 플러그인 마켓플레이스 (권장) {#option-1-plugin-marketplace-recommended}

**Claude Code 안에서** 다음 두 명령을 실행하세요:

```bash
/plugin marketplace add alibaba/open-code-review
/plugin install open-code-review@open-code-review
```

`/open-code-review:review` 슬래시 명령이 등록되며, 이후 `/plugin`으로 계속 업데이트할
수 있습니다.

### 방법 2: 명령 파일 직접 복사 {#option-2-copy-the-command-file-directly}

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

### 명령을 지원하는 다른 Agent {#other-agents-with-command-support}

명령 파일은 frontmatter 필드가 하나뿐인 평범한 마크다운이며, Claude Code에만 해당하는
내용은 없습니다. 사용하는 Agent가 비슷한 **명령** 규약(디렉터리에서 마크다운 프롬프트를
읽어 호출 가능한 명령으로 등록하는 방식)을 지원한다면, 위의 파일 복사 방법을 그대로
쓰면 됩니다. `open-code-review.md`를 그 Agent가 명령을 읽는 디렉터리에 넣고, 평소
명령을 부르던 방식으로 호출하세요. 프롬프트 본문은 특정 Agent에 매이지 않습니다.
어떤 `ocr` 플래그를 고르고 결과를 어떻게 분류할지만 모델에 알려 줍니다.

> **팁:** LLM을 직접 설정하고 싶지 않다면 [위임 모드](../delegate/)를 써 보세요.
> 호스트 Agent(Claude Code)가 모델을 제공하므로 별도의 LLM 설정이 필요 없습니다.

## 사용 {#use}

Claude Code에서 명령을 이름으로 호출합니다. 플러그인 마켓플레이스로 설치했다면
`/open-code-review:review`를, 파일을 직접 복사했다면 `/open-code-review`를 쓰세요:

```
/open-code-review:review
/open-code-review:review review this PR against main
/open-code-review:review focus on race conditions in commit abc123
```

프롬프트가 요청을 해석해 알맞은 `ocr review` 플래그를 고릅니다. 인자가 없으면
워크스페이스 모드(스테이징된 변경 + 스테이징되지 않은 변경 + 추적되지 않은 파일),
커밋을 언급하면 `--commit`, 브랜치 범위를 언급하면 `--from` / `--to`를 씁니다. OCR
플래그를 직접 넘겨도 됩니다(예: `/open-code-review:review --commit abc123`,
`--from main --to feature`).

## 명령이 하는 일 {#what-the-command-does}

1. **리뷰 실행.** 요청에 맞는 플래그와 함께 `ocr review --audience agent --format json`을
   실행합니다. 요구사항의 맥락은 `--background`로 전달할 수 있습니다. `--format`을
   명시하면 지정한 출력 형식을 사용합니다. 대기 시간은 OCR의 타임아웃 설정, 리뷰
   강도, 배치 수를 고려해 정합니다.
2. **지적 검증 및 보고.** 리뷰 대상 코드를 바탕으로 OCR의 지적을 하나씩 검증하고 원래
   심각도(`critical`, `high`, `medium`, `low`)를 유지합니다. 지적을
   **Reproduced(재현됨)**와 **Uncertain(미확정)**으로 나누고, 판단이 어려운 이유를
   설명합니다. 근거로 반박된 지적만 제외합니다. 지적이 없어도 리뷰 범위와 검토하지 못한
   부분을 보고합니다.
   커밋 또는 범위 리뷰에서 `--analysis`를 요청하면 분석 Markdown을 별도로 표시하고,
   분석의 실행 상태와 모델이 보고한 완료 상태를 구분합니다.
3. **수정.** 검증 결과 조치가 필요한 지적은 안전하고 수정 방법이 명확할 때 기본적으로
   수정합니다. 현재 작업 트리의 해당 코드가 리뷰 당시와 일치하고 기존 변경 사항을
   보존할 수 있어야 합니다. “리뷰만 해 줘” 또는 “파일을 수정하지 마”라고 요청하면 파일을
   편집하지 않습니다.

명령의 기본 동작을 바꾸려면 로컬 프롬프트를 편집하세요. Claude Code는 호출할 때마다
파일을 다시 읽습니다.

## 관련 문서 {#see-also}

- 수정 전에 허락을 구하는 워크플로는 [Agent Skill](../agent-skill/)을 참고하세요.
