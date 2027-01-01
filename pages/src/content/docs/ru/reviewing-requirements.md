---
title: Ревью с учётом требований
---

Опишите ожидаемое поведение для этой проверки в строке или в файле требований. Для постоянных соглашений используйте правила проекта.

```bash
ocr review --background "Reject orders with an empty cart."
```

## Файл требований для изменения {#requirements-file-for-a-change}

Для отдельного изменения подготовьте краткий локальный Markdown,
например `docs/requirements/checkout.md`:

```markdown
# Checkout requirements

Scope: src/checkout/**
Review changes against these criteria and cite the requirement ID in findings.

- PAY-1: Reject checkout when the cart is empty.
- PAY-2: Calculate the total on the server; never trust a client-supplied total.
- PAY-3: A repeated idempotency key must not create a second charge.

Out of scope: refunds and subscription billing.
```

Настройте OCR, убедитесь, что `main` доступна локально, и выполните из корня
репозитория:

```bash
ocr review --from main --to HEAD --background-file docs/requirements/checkout.md
```

`--background-file` задаёт контекст для всего ревью. Относительные пути
отсчитываются от **корня репозитория**, даже при запуске OCR из подкаталога;
абсолютные пути тоже поддерживаются. Если указан и `--background`, файл имеет
приоритет, а текст из флага игнорируется. Сокращайте контекст: после очистки
содержимого OCR предупреждает при превышении 2 000 символов и отклоняет более
8 000. Размер входного файла не должен превышать 1 MiB, а после очистки он не
должен быть пустым.

## Требования из внутренней базы знаний {#requirements-from-an-internal-knowledge-base}

Для внутренней базы знаний экспортируйте нужные требования, ограничения и
критерии приёмки в краткий локальный Markdown и передайте его через
`--background-file`. Само по себе упоминание имени файла или удалённой ссылки
в тексте background не загружает документ и не открывает ссылки из него
автоматически. Включите сами критерии и сверяйте замечания со спецификацией
и тестами.

## Ограничения {#limitations}

Файл требований действует только для этого запуска и не добавляется автоматически при следующих изменениях в том же каталоге.

## Смотрите также {#see-also}

- [Справочник CLI](../cli-reference/) — `ocr review --background-file` и остальные флаги ревью.
- [Правила ревью](../review-rules/) — уровни правил, правила по путям и разрешение правил.
