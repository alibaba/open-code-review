---
title: 코드 리뷰
---

변경 사항은 `ocr review`로, 변경 여부와 관계없이 전체 파일은 `ocr scan`으로 검사하세요. [전체 파일 스캔](../scan/)

## 로컬 변경 사항 리뷰 {#workspace}

모델을 호출하지 않고 대상 파일과 제외 사유를 확인하세요.

```bash
ocr review --preview
```

스테이징한 변경과 하지 않은 변경, Git이 무시하지 않는 추적되지 않은 파일이 대상입니다. 빠진 파일은 규칙을 바꾸기 전에 제외 사유를 확인하세요.

기본 리뷰 전에 모델을 설정하세요. 선택한 변경 사항과 관련 코드가 해당 공급자에게 전송됩니다. [모델 설정](../configuration/)

```bash
ocr review
```

## 브랜치 리뷰 {#branch}

```bash
ocr review --from main --to HEAD
```

`main`에서 분기한 후 커밋한 변경만 리뷰합니다. 커밋하지 않은 수정은 제외됩니다. `main`은 기준 브랜치로 바꾸세요.

## 커밋 하나만 리뷰 {#commit}

```bash
ocr review --commit HEAD
```

이전 변경은 `HEAD` 대신 커밋 해시를 지정하세요.

## 변경 영향 분석 {#analysis}

일반 리뷰는 결함을 찾습니다. `--analysis`를 추가하면 리뷰와 동시에 **동작이 어떻게 바뀌는지, 누가 영향을 받는지, 병합 전에 무엇을 확인해야 하는지** 분석합니다.

예를 들어 빈 장바구니로 결제를 시도할 때 응답 코드를 `200`에서 `400`으로 바꾸는 PR을 생각해 보세요. 의도한 변경이라도 이전 버전의 클라이언트가 오류를 올바르게 처리하는지 확인해야 합니다.

PR 브랜치에서 다음 명령을 실행해 대상 브랜치인 `main`과 비교하세요.

```bash
ocr review --from main --analysis
```

로컬 변경 사항(`ocr review --analysis`)이나 커밋 하나(`ocr review --commit HEAD --analysis`)도 분석할 수 있습니다.

`ocr viewer`에서 세션을 여세요. **Review**에는 발견한 문제, **Analysis**에는 영향 분석 보고서가 표시됩니다. 인용 번호를 클릭하면 근거를 볼 수 있습니다.

> 분석에는 토큰이 추가로 사용되며 `--preview`, `--resume`, `--format sarif`와 함께 사용할 수 없습니다. 리뷰에 성공해도 분석이 완료되지 않을 수 있으므로 **Analysis** 상태를 따로 확인하세요.

## 배경 정보 제공 {#context}

이번 변경의 예상 동작을 짧은 설명이나 요구 사항 파일로 전달하세요. 항상 적용할 규약은 프로젝트 규칙에 넣으세요.

```bash
ocr review --background "Reject orders with an empty cart."
```

```bash
ocr review --background-file requirements.md
```

[요구사항에 따른 리뷰](../reviewing-requirements/) · [리뷰 규칙](../review-rules/)

## 속도와 깊이 조절 {#effort}

빠른 확인에는 `low`를 사용하세요. 기본값은 `medium`입니다. 중요한 변경에 `high`를 쓰면 더 많은 라운드를 허용해 시간과 토큰이 더 들 수 있습니다.

```bash
ocr review --effort low
```

## 결과 읽기 {#results}

먼저 파일 수와 경고를 확인하세요. 댓글이 없어도 모든 파일을 검토했다는 뜻은 아닙니다. 건너뛴 경우 범위를 미리 보고 일부만 완료됐다면 누락된 파일을 확인하세요.

경로와 줄 번호로 코드를 확인하세요. 세션에서 결과를 비교하고 수정한 항목을 표시할 수 있습니다. [세션 뷰어](../viewer/)

## 중단된 작업 재개 {#resume}

세션 ID를 찾아 원래 범위를 지정하세요. 입력이 바뀌었다면 새로 시작하세요.

```bash
ocr session list
ocr review --resume <session-id>
```

[CLI 레퍼런스](../cli-reference/) · [FAQ](../faq/)
