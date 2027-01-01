---
title: Claude Code
---

Установите команду из комплекта, чтобы OCR выполнял весь процесс внутри
[Claude Code](https://docs.anthropic.com/en/docs/claude-code): проверял diff,
классифицировал замечания и автоматически применял полезные исправления.

## Установка {#install}

Выполните эти две команды **внутри Claude Code**:

```bash
/plugin marketplace add alibaba/open-code-review
/plugin install open-code-review@open-code-review
```

Они регистрируют slash-команду `/open-code-review:review`, которую можно
обновлять через `/plugin`.

## Запуск ревью {#usage}

`/open-code-review:review` → [Настройка модели](../configuration/)

`/open-code-review:delegate-review` → [Режим делегирования](../integrations/delegate/)

```
/open-code-review:review
/open-code-review:review review this PR against main
/open-code-review:review focus on race conditions in commit abc123
```

<details>
<summary>Что делает команда</summary>

Промпт команды короткий и состоит из трёх шагов:

1. **Запуск ревью.** Выполнить `ocr review --audience agent` с флагами,
   определёнными из запроса (и необязательным `--background`, если был описан
   контекст требований). Вывод перехватывается с тайм-аутом 5 минут.
2. **Фильтрация и оценка.** Присвоить каждому комментарию уровень **High** /
   **Medium** / **Low**. Комментарии с низкой уверенностью (вероятные ложные
   срабатывания, придирки, недостаток контекста) незаметно отбрасываются;
   остальные отображаются.
3. **Исправление.** Автоматически применить полезные исправления для пунктов
   High/Medium. В отличие от [навыка агента](../agent-skill/), эта команда
   **по умолчанию исправляет автоматически**: она предназначена для процесса
   «проверь и приведи в порядок», а не «покажи мне diff».

Чтобы команда запрашивала разрешение перед изменением кода или использовала
более строгие правила классификации, отредактируйте локальную копию промпта.
Claude Code перечитывает команды при каждом вызове, поэтому перезапуск не
требуется.

</details>

<details>
<summary>непосредственное копирование файла команды</summary>

Чтобы не использовать маркетплейс плагинов, поместите файл команды прямо в
`.claude/commands/`. Она будет зарегистрирована как `/open-code-review` (без
суффикса `:review`).

**На уровне проекта** (закоммитьте вместе с репозиторием, чтобы команда была
доступна всей команде):

```bash
mkdir -p .claude/commands
curl -o .claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

**На уровне пользователя** (доступна в каждом проекте на компьютере):

```bash
mkdir -p ~/.claude/commands
curl -o ~/.claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

</details>

[FAQ](../faq/)
