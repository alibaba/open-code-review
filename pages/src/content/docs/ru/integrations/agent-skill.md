---
title: Agent Skills
---

Выберите платформу и модель для ревью. В обоих режимах нужны Git 2.41+ и CLI `ocr`. [Агенты для кода](../integrations/coding-agents/)

## Установка

Выполните команду внутри проекта, в котором должен быть доступен навык:

```bash
npx skills add alibaba/open-code-review --skill open-code-review
```

Команда устанавливает каталог навыка из
[реестра навыков](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md)
и помещает его в проект, чтобы любой агент программирования, поддерживающий
соглашение о навыках, обнаружил его при следующем запуске. Чтобы обновить
навык до последней версии, выполните команду повторно.

> **Требования:** нативному режиму нужен локально настроенный провайдер модели
> OCR. Не вставляйте учётные данные в разговор. Если `ocr` отсутствует, инструкции
> по устранению ошибок описывают установку через
> `npm install -g @alibaba-group/open-code-review`. Только режим GitHub PR также
> требует Python 3 и авторизованный `gh`. См. [Конфигурацию](../../configuration/).

## Запуск ревью {#usage}

```text
Проверь мои локальные изменения с помощью open-code-review.
```

Для подписки агента выберите `open-code-review-delegate`. Лимиты и тарифы агента сохраняются.

```bash
npx skills add alibaba/open-code-review --skill open-code-review-delegate
```

```text
Проверь мои локальные изменения с помощью open-code-review-delegate.
```

[GitHub PR](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md) · [FAQ](../faq/)

<details>
<summary>копирование вручную (для всей системы)</summary>

Если вы предпочитаете установить навык глобально, а не отдельно для каждого
проекта, скопируйте каталог в директорию навыков:

```bash
mkdir -p ~/.claude/skills
cp -R /path/to/open-code-review/skills/open-code-review ~/.claude/skills/
```

После этого навык будет доступен каждому проекту на компьютере.

</details>

### Google Antigravity

Для обоих навыков нужны Git 2.41 или новее и утилита `ocr`.

```bash
agy plugin install https://github.com/alibaba/open-code-review
```

Чтобы установить плагин из локальной копии репозитория OCR, выполните в его корне `bash .antigravity-plugin/install-local.sh` (в Windows используйте Git Bash). Скрипт извлекает файлы плагина из `HEAD` и устанавливает их.

Проверьте с помощью `agy plugin list --json`, что оба навыка установлены. Запустите `agy` в каталоге проекта, который хотите проверить. Если в уже открытом сеансе CLI команды ревью не появились, выполните `/skills reload`.

- `/open-code-review` проверяет изменения с помощью модели, настроенной в OCR.
- `/open-code-review-delegate` использует модель текущего сеанса Antigravity для проверки изменений и подготовки отчёта. В [режиме делегирования](https://open-codereview.ai/docs/delegate) локальная утилита `ocr` выбирает файлы и предоставляет правила ревью.

[Агенты для кода](../integrations/coding-agents/) · [Режим делегирования](../integrations/delegate/)
