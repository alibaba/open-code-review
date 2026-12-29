---
title: 전체 파일 스캔
---

변경 사항은 `ocr review`로, 변경 여부와 관계없이 전체 파일은 `ocr scan`으로 검사하세요. [코드 리뷰](../review/)

## 디렉터리 하나로 시작 {#directory}

`src`를 저장소 루트 기준 상대 경로로 바꾸세요. 전체 파일 내용을 모델에 보내기 전에 파일과 줄 수를 확인하세요.

```bash
ocr scan --path src --preview
```

범위를 확인한 뒤 모델을 설정하고 `--preview`를 빼고 실행하세요. [모델 설정](../configuration/)

```bash
ocr scan --path src
```

## 파일 또는 디렉터리 선택 {#paths}

```bash
ocr scan --path src/api,src/checkout.ts
```

## 생성된 파일 제외 {#exclude}

```bash
ocr scan --path src --exclude '**/generated/**,*.pb.go'
```

[리뷰 규칙](../review-rules/)

## 전체 저장소 스캔 {#repository}

`--path`를 생략하면 모든 대상 파일을 검사합니다. 큰 프로젝트는 미리 보고 디렉터리별로 나눠 토큰 사용량을 조절하세요.

`--max-tokens-budget`으로 총 토큰 사용량을 제한하세요. 결과가 불완전할 수 있으니 범위와 경고를 확인하세요. [CLI 레퍼런스](../cli-reference/)

```bash
ocr scan --preview
```

```bash
ocr scan
```

## 중단된 작업 재개 {#resume}

세션 ID를 찾아 원래 범위를 지정하세요. 입력이 바뀌었다면 새로 시작하세요.

```bash
ocr session list
ocr scan --path src --resume <session-id>
```

[세션 뷰어](../viewer/) · [CLI 레퍼런스](../cli-reference/)
