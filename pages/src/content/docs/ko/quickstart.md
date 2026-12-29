---
title: 빠른 시작
---

Git 저장소에서 첫 코드 리뷰를 실행하세요. 두 방식 모두 Git 2.41 이상과 `ocr` CLI가 필요합니다.

<!-- agent -->

## 1. 스킬 설치 {#install-skills}

프로젝트에서 다음 명령을 실행하고 에이전트(Claude Code, Codex, Cursor 등)와 아래 스킬을 선택하세요.

```bash
npx skills add alibaba/open-code-review
```

`ocr`가 없으면 권한이 있는 에이전트가 설치할 수 있습니다. 직접 설치: [설치](../installation/).

## 2. 리뷰 주체 선택 {#choose-mode}

- **네이티브 모드(권장)** `open-code-review` — OCR 전용 리뷰 에이전트가 문제 위치 파악과 재검토를 포함한 전체 리뷰 과정을 수행합니다. 처음 사용하기 전에 터미널에서 `ocr config provider`로 모델을 설정하세요.
- **위임 모드** `open-code-review-delegate` — 에이전트의 모델과 할당량을 사용합니다. OCR 인증은 따로 필요 없습니다.

## 3. 에이전트에 리뷰 요청 {#ask-agent}

에이전트 채팅에 다음 요청 중 하나를 입력하세요. 위임 모드에서는 `open-code-review`를 `open-code-review-delegate`로 바꾸세요.

**로컬 변경 사항 리뷰**

```text
open-code-review로 로컬 변경 사항을 리뷰해 주세요.
```

**GitHub PR 리뷰**

예시 URL을 대상 PR의 전체 URL로 바꾸세요. PR 리뷰에는 로그인된 GitHub CLI(`gh`)가 필요하며, 네이티브 모드에서는 Python 3도 필요합니다.

```text
open-code-review로 이 PR을 리뷰해 주세요: https://github.com/alibaba/open-code-review/pull/2471
```

에이전트 보고서에서 검토한 파일, 발견 사항, 확인하지 못한 항목을 확인하세요.

[코딩 에이전트](../integrations/coding-agents/) · [위임 모드](../integrations/delegate/) · [FAQ](../faq/)

<!-- cli -->

## 1. CLI 설치 {#step-1-install-the-cli}

```bash
npm install -g @alibaba-group/open-code-review
```

이 명령에는 Node.js가 필요합니다. 다른 방법: [설치](../installation/).

## 2. 모델 설정 {#step-2-configure-an-llm}

```bash
ocr config provider
```

공급자를 선택하고 인증한 뒤 모델을 선택하세요. OCR이 연결을 자동으로 테스트합니다.

## 3. 리뷰 실행 {#step-4-run-your-first-review}

리뷰할 범위에 맞는 명령 하나를 선택하세요. 변경 사항과 관련 코드를 모델 공급자에게 보냅니다.

```bash
ocr review  # 커밋하지 않은 변경 사항 리뷰
```

```bash
ocr review --commit HEAD  # 최근 커밋 리뷰
```

```bash
ocr review --from main  # main에서 분기한 뒤 현재 브랜치에 커밋한 변경 사항 리뷰
```

선택한 명령에 `--preview`를 붙이면 모델 호출 없이 범위를 확인할 수 있습니다. 예: `ocr review --preview`.

파일과 줄 번호, 마지막 요약을 확인하세요. 예시:

```text
─── src/checkout.ts:24 ───
An empty cart passes this check.
[ocr] Summary: 1 file(s) reviewed, 1 comment(s), ...
```

[코드 리뷰](../review/) · [전체 파일 스캔](../scan/) · [세션 뷰어](../viewer/) · [FAQ](../faq/)
