---
title: Интеграции с агентами для разработки
sidebar:
  order: 0
---

Open Code Review (OCR) поддерживает интеграции с агентами для разработки через плагины для отдельных платформ и переносимые навыки Agent Skills.

## Выберите агента {#choose-your-agent}

| Агент | Интеграция | Настройка |
| --- | --- | --- |
| Claude Code | Слэш-команды | [Руководство по Claude Code](../claude-code/) |
| GitHub Copilot CLI | Навыки | [Руководство по Copilot CLI](../copilot-cli/) |
| Codex | Навыки | [Настройка Codex](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#codex) |
| Cursor | Навыки | [Настройка Cursor](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#cursor) |
| Google Antigravity | Навыки | [Настройка Antigravity](../agent-skill/#google-antigravity) |
| Kimi Code | Слэш-команды и навыки | [Настройка Kimi Code](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#kimi-code) |
| OpenCode | Нативные инструменты | [Руководство по OpenCode](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/opencode/README.md) |
| QCA Forward | Навык и шаблон | [Руководство по QCA Forward](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/qca/README.md) |

## Выберите режим ревью {#choose-a-review-mode}

- **Ревью средствами OCR.** OCR проверяет код с помощью [настроенной в нём модели](../../configuration/).
- **Делегированное ревью.** Код проверяет модель агента. OCR выбирает файлы и предоставляет правила ревью. См. [руководство по режиму делегирования](../delegate/).

QCA Forward использует делегированное ревью. Остальные интеграции в таблице поддерживают оба режима.

## Другие агенты {#other-coding-agents}

Если ваш агент поддерживает Agent Skills и может выполнять локальные команды, воспользуйтесь [руководством по навыкам агента](../agent-skill/).
