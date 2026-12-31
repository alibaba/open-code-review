---
title: 코딩 에이전트
---

Open Code Review(OCR)는 플랫폼별 플러그인과 공용 Agent Skills를 통해 코딩 에이전트 연동을 지원합니다.

먼저 에이전트를 선택하고 리뷰할 모델을 정하세요. 두 모드 모두 Git 2.41 이상과 `ocr` CLI가 필요합니다.

## 에이전트 선택 {#choose-your-agent}

| 코딩 에이전트 | 연동 방식 | 설치 안내 |
| --- | --- | --- |
| Claude Code | 슬래시 명령 | [Claude Code 가이드](../claude-code/) |
| GitHub Copilot CLI | Agent Skills | [GitHub Copilot CLI 가이드](../copilot-cli/) |
| Codex | Agent Skills | [Codex 플러그인 안내](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#codex) |
| Cursor | Agent Skills | [Cursor 플러그인 안내](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#cursor) |
| Google Antigravity | Agent Skills | [Google Antigravity 설치 안내](../agent-skill/#google-antigravity) |
| Kimi Code | 슬래시 명령과 Agent Skills | [Kimi Code 플러그인 안내](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#kimi-code) |
| MiniMax Code | Agent Skills | [MiniMax Code 설치 안내](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#minimax-code) |
| OpenCode | 네이티브 도구 | [OpenCode 연동 가이드](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/opencode/README.md) |
| QCA Forward | Agent Skill과 Forward 템플릿 | [QCA Forward 연동 가이드](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/qca/README.md) |

## 리뷰 모드 선택 {#choose-a-review-mode}

- **OCR 리뷰.** OCR이 [자체 설정에 지정된 LLM](../../configuration/)으로 리뷰합니다.
- **위임 리뷰.** 호스트 에이전트가 자체 모델로 리뷰합니다. OCR은 리뷰 대상 파일을 선택하고 리뷰 규칙을 제공합니다. [위임 모드](../delegate/)를 참고하세요.

QCA Forward는 위임 모드를 사용합니다. 표의 나머지 연동 방식은 두 모드를 모두 지원합니다.

## 기타 코딩 에이전트 {#other-coding-agents}

Agent Skills를 지원하고 로컬 명령을 실행할 수 있는 에이전트라면 [Agent Skill 가이드](../agent-skill/)에 따라 리뷰 스킬을 설치할 수 있습니다.
