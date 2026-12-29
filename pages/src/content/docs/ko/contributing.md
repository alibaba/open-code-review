---
title: 기여하기
---

작은 변경부터 시작하세요. 로컬에서 확인한 후 `main` 브랜치로 PR을 보내세요. 전체 규칙은 [CONTRIBUTING.md](https://github.com/alibaba/open-code-review/blob/main/docs/i18n/CONTRIBUTING.ko-KR.md)를 참고하세요.

## 기여 방법 {#ways-to-contribute}

| 목표 | 시작점 |
|---|---|
| 재현 단계와 함께 버그 신고 | [Issues](https://github.com/alibaba/open-code-review/issues/new/choose) |
| 구현 전 기능 제안 | [Discussions](https://github.com/alibaba/open-code-review/discussions/categories/ideas) |
| 첫 작업 찾기 | [good first issue](https://github.com/alibaba/open-code-review/labels/good%20first%20issue) |
| 리뷰 흐름 파악 | [아키텍처](../architecture/) · [내장 도구](../tools/) |
| 내장 규칙 패턴 추가 | [system_rules.json](https://github.com/alibaba/open-code-review/blob/main/internal/config/rules/system_rules.json) · [rule_docs](https://github.com/alibaba/open-code-review/tree/main/internal/config/rules/rule_docs) |
| 내장 도구 구현 | [tools.json](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json) · [Go](https://github.com/alibaba/open-code-review/tree/main/internal/tool) · [작업 템플릿](https://github.com/alibaba/open-code-review/tree/main/internal/config/template) |

## 로컬 개발 {#local-development}

[Go 1.26.10 이상](https://go.dev/dl/), Git, Make를 설치하고 [저장소를 포크](https://github.com/alibaba/open-code-review/fork)하세요. `YOUR_USERNAME`은 GitHub 사용자 이름으로 바꾸세요.

```bash
git clone https://github.com/YOUR_USERNAME/open-code-review.git
cd open-code-review
git remote add upstream https://github.com/alibaba/open-code-review.git
git switch -c docs/clarify-setup
make build
./dist/opencodereview review --commit HEAD --preview
```

미리보기는 모델을 호출하지 않고 최근 커밋에서 리뷰할 파일을 보여 줍니다. Windows에서는 `dist\opencodereview.exe`를 사용하세요.

| 명령 | 용도 |
|---|---|
| `make build` | `dist/`에 CLI 빌드 |
| `make check` | 포맷 및 정적 검사 |
| `make test` | 데이터 경쟁 감지와 함께 Go 테스트 실행 |
| `make coverage` | 커버리지 90% 이상 확인 |

웹사이트는 `pages/`에서 `npm install`, `npm run dev` 순으로 실행하세요. VS Code와 IntelliJ IDEA 플러그인은 `extensions/`에 있습니다.

## 문서 작성 {#writing-guides}

- 독자의 목표와 실행 가능한 예제, 예상 결과를 먼저 제시하세요.
- 현재 OCR의 사용법을 설명하세요. 호환성이 깨지는 변경 사항과 마이그레이션 절차는 릴리스 노트에 기록하고, 현재 사용 방식이나 데이터 안전에 영향을 줄 때만 본문에 안내하세요.
- `pages/src/content/docs/` 아래의 모든 번역과 해당 문서를 가리키는 링크를 업데이트하고 `pages/`에서 `npm test`로 링크를 확인하세요.

## AI를 활용한 개발 {#ai-assisted-development}

- **최초 이슈나 PR에 AI 사용 여부와 도구 및 모델을 명시하세요.** 커밋에 AI를 기여자로 표시하지 마세요.
- 모든 코드를 한 줄씩 이해하고 리뷰 요청 전 생성된 코드와 글을 직접 검토하세요. AI에 수정을 반복해서 맡기지 마세요.
- 관리자의 질문에는 직접 이해한 내용을 답하세요. 답변에는 번역이나 문장 다듬기에만 AI를 사용할 수 있습니다.

이 요구 사항을 지킬 수 없다면 이슈나 PR을 닫아 주세요.

## PR 제출 {#pull-request}

1. 큰 변경은 이슈에서 먼저 논의하세요. PR마다 한 가지에 집중하고 동작 변경 시 테스트와 문서도 업데이트하세요.
2. LF 줄바꿈을 사용하세요. 새 소스에는 `make license-add`로 SPDX 헤더를 추가한 뒤 `make check`, `make test`, `make build`를 실행하세요.
3. 커밋 메시지와 PR 제목은 `docs(cli): clarify setup`처럼 Conventional Commits 형식으로 짧게 작성하세요. CI 생략 지시문은 금지됩니다.
4. 포크에 푸시하고 PR 템플릿을 작성한 후 CI를 확인하세요. 첫 PR에서는 봇이 안내하는 링크에서 Alibaba Open Source CLA에 서명하세요.
