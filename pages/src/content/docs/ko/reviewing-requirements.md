---
title: 요구사항에 따른 리뷰
---

이번 변경의 예상 동작을 짧은 설명이나 요구 사항 파일로 전달하세요. 항상 적용할 규약은 프로젝트 규칙에 넣으세요.

```bash
ocr review --background "Reject orders with an empty cart."
```

## 변경별 요구사항 파일 {#requirements-file-for-a-change}

특정 변경을 리뷰하려면 `docs/requirements/checkout.md`처럼 간결한 로컬 Markdown
파일을 작성하세요.

```markdown
# Checkout requirements

Scope: src/checkout/**
Review changes against these criteria and cite the requirement ID in findings.

- PAY-1: Reject checkout when the cart is empty.
- PAY-2: Calculate the total on the server; never trust a client-supplied total.
- PAY-3: A repeated idempotency key must not create a second charge.

Out of scope: refunds and subscription billing.
```

OCR 설정을 마치고 로컬에 `main`이 있는 상태에서 저장소 루트에서 실행합니다.

```bash
ocr review --from main --to HEAD --background-file docs/requirements/checkout.md
```

`--background-file`은 리뷰 전체에 맥락을 제공합니다. 상대 경로는 **저장소 루트**를
기준으로 해석하며, 하위 디렉터리에서 OCR을 실행해도 같습니다. 절대 경로도 사용할 수
있습니다. `--background`도 지정하면 파일 내용이 우선하고 인라인 텍스트는 무시됩니다.
내용은 간결하게 유지하세요. 정리한 뒤의 내용이 2,000자를 넘으면 경고하고, 8,000자를
넘으면 거부합니다. 입력 파일은 1 MiB 이하여야 하며 정리 후에도 비어 있으면 안 됩니다.

## 내부 지식 베이스의 요구사항 {#requirements-from-an-internal-knowledge-base}

내부 지식 베이스를 활용하려면 관련 요구사항, 제약, 인수 기준을 간결한 로컬 Markdown
파일로 내보내고 `--background-file`로 전달하세요. background 본문에 파일 이름이나
원격 링크만 적는다고 문서나 그 안의 링크를 자동으로 불러오지는 않습니다. 실제 기준을
포함하고, 리뷰에서 발견한 문제를 명세와 테스트에 대조해 확인하세요.

## 현재 제한 {#limitations}

요구 사항 파일은 이번 실행에만 적용되며 같은 디렉터리의 다음 변경에 자동으로 첨부되지 않습니다.

## 관련 문서 {#see-also}

- [CLI 레퍼런스](../cli-reference/) — `ocr review --background-file`과 나머지 리뷰 플래그입니다.
- [리뷰 규칙](../review-rules/) — 규칙 계층, 경로별 규칙, 규칙 해석입니다.
