---
title: Справочник CLI
---

## Краткий обзор команд {#command-summary}

[Общие параметры](#shared-options) · [JSON](#json) · [Коды завершения](#exit-codes)

| Команда | Назначение |
| --- | --- |
| [`ocr review`](#ocr-review) | Проверка изменений Git |
| [`ocr scan`](#ocr-scan) | Проверка файлов целиком |
| [`ocr session`](#ocr-session) | Просмотр, сравнение, экспорт и удаление сессий |
| [`ocr viewer`](#ocr-viewer) | Просмотр сессий |
| [`ocr rules`](#ocr-rules) | Правила ревью |
| [`ocr config`](#ocr-config) | Настройка модели |
| [`ocr auth`](#ocr-auth) | Предварительная версия входа через ChatGPT |
| [`ocr llm`](#ocr-llm) | Список провайдеров и проверка связи |
| [`ocr delegate`](#ocr-delegate) | Режим делегирования |
| [`ocr completion`](#ocr-completion) | Bash, Zsh, Fish, PowerShell |
| [`ocr version`](#ocr-version) | Выводит версию, коммит, платформу, дату сборки и URL GitHub. |

## Глобальные флаги {#global-flags}

`ocr <команда> --help` показывает доступные параметры. `--color`: `auto` (по умолчанию), `always` или `never`. В режиме `auto` цвет отключён при перенаправлении.

## `ocr review`

`ocr review [flags]` · `ocr r` · [Ревью изменений](../review/) · [Общие параметры](#shared-options)

Без ревизии проверяется снимок изменений в индексе и вне него, включая неигнорируемые новые файлы. Более поздние правки не входят. Укажите либо коммит, либо диапазон.

| Флаг | По умолчанию | Описание |
| --- | --- | --- |
| `--commit <sha>` `-c` | — | Один коммит для ревью (сравнивается с родительским). |
| `--from <ref>` | — | Базовая ветка или ревизия. |
| `--to <ref>` | `HEAD` | Требует `--from`. Только коммиты после точки ветвления. |
| `--background-file <path>` `-B` | — | От корня репозитория. Заменяет `--background`. |
| `--effort <level>` | значение конфигурации или `medium` | `low`, `medium`, `high`: до 1, 2, 3 раундов. |
| `--plan` | `false` | Разрешить планирование в этом запуске только для тех групп, которым оно необходимо. |
| `--no-filter` | `false` | Не фильтровать замечания подзадач. |
| `--analysis` | выключен | [Отчёт об изменениях поведения](../review/#analysis) (`text`, `json`) |
| `--analysis-max-tokens-budget <n>` | `0` (без ограничения) | Отдельный мягкий лимит токенов анализа. |

**Несовместимы:** `--analysis` + (`--preview`, `--resume`, `--format sarif`)

<details>
<summary>Режим рабочей области (по умолчанию) · .gitignore · MCP</summary>

В рабочей копии MCP не запускается. Для новых файлов более 8 МиБ проверьте `snapshot_size_limit` в предпросмотре. Устраните конфликты перед повтором. Для коммитов и диапазонов `.gitignore` целевой ревизии фильтрует список изменений. Чтобы запретить чтение пути при анализе, укажите `--exclude`.

</details>

## `ocr scan`

`ocr scan [flags]` · `ocr s` · [Сканирование файлов](../scan/) · [Общие параметры](#shared-options)

| Флаг | По умолчанию | Описание |
| --- | --- | --- |
| `--path <list>` | весь репозиторий | Пути от корня через запятую. Несуществующий путь вызывает ошибку. |
| `--batch <strategy>` | `by-language` | `none`, `by-language`, `by-directory` |
| `--no-plan` | `false` | Без плана по файлам. |
| `--no-dedup` | `false` | Оставить повторы в пакете. |
| `--no-summary` | `false` | Без сводки проекта. |

```bash
ocr scan --path src,lib --preview
```

## Общие параметры (`review`, `scan`) {#shared-options}

### Область и правила {#modes}

| Флаг | По умолчанию | Описание |
| --- | --- | --- |
| `--repo <path>` | текущий каталог | Корень Git-репозитория. |
| `--rule <path>` | — | Путь к пользовательскому JSON-файлу правил ревью. Переопределяет проектный и глобальный `rule.json`. |
| `--exclude <patterns>` | — | Шаблоны через запятую в дополнение к исключениям `rule.json`. |
| `--background <text>` `-b` | — | Контекст запуска. |
| `--preview` `-p` | `false` | Файлы и причины исключения без вызова модели. Без SARIF. |
| `--resume <session-id>` | — | Продолжить совместимую сессию. Не с `--preview`. |

### Модель и ограничения {#per-run-llm-selection}

| Флаг | По умолчанию | Описание |
| --- | --- | --- |
| `--provider <name>` | — | Выбирает настроенного провайдера для этого запуска. Поддерживаются имена из `providers` и `custom_providers`. |
| `--model <name>` | — | Модель для этого запуска. |
| `--concurrency <n>` | `8` | Максимальное число подзадач, проверяемых параллельно. |
| `--max-git-procs <n>` | `16` | Лимит процессов Git для ревью и анализа вместе. |
| `--timeout <minutes>` | `15` | Минут на подзадачу. Для ревью умножается на число раундов. `0` без ограничения. |
| `--max-tools <n>` | `review` 100 / `scan` 60 | Раунды инструментов на подзадачу. `0` по умолчанию, `1`–`49` повышаются до `50`. |
| `--max-tokens <n>` | `review` 200000 / `scan` 58888 | Токены ввода на подзадачу. `0` берёт настройку или стандарт. |
| `--max-tokens-budget <n>` | `0` (без ограничения) | Мягкий лимит ввода и вывода. Возможен частичный результат. |

[Расширенные настройки](../advanced-configuration/)

### Возобновление прерванных ревью {#resuming-interrupted-reviews}

Повторите исходные параметры и область проверки (включая `--path` для сканирования). Если изменения отличаются, начните заново. При смене провайдера или модели явно укажите `--provider` или `--model`.

```bash
ocr session list
ocr review --from main --resume <session-id>
```

## Вывод {#output}

| Флаг | По умолчанию | Описание |
| --- | --- | --- |
| `--format <fmt>` `-f` | `text` | `text`, `json`, `sarif` (SARIF 2.1.0) |
| `--audience <who>` | `human` | `human` показывает прогресс (stderr для JSON/SARIF), `agent` скрывает его без смены формата. |
| `--output <path>` `-o` | stdout | Файл UTF-8 без цвета. `-` означает stdout. |

### JSON {#json}

```bash
ocr review --format json --audience agent -o review.json
```

Отчёт — один объект JSON. Пустой массив `comments` не гарантирует полноту проверки. Смотрите `status` и `summary.files_reviewed`. Поля `summary` и `manifest` могут отсутствовать, например при пропуске. У предпросмотра другой формат.

| Поле | Примечания |
| --- | --- |
| `status` | `complete`, `partial`, `failed`, `skipped`. Без `manifest` также `success`, `completed_with_warnings`, `completed_with_errors`. |
| `comments[]` | `path`, `start_line`, `end_line`, `content` · необязательно: `severity`, `category`, `existing_code`, `suggestion_code` |
| `summary` | `files_reviewed`, `comments`, `input_tokens`, `output_tokens`, `total_tokens`, `cache_read_tokens`, `cache_write_tokens`, `elapsed`, `budget_exceeded` |
| `manifest.coverage` | `selected`, `completed`, `reused`, `failed`, `excluded`, `waived` |
| `tool_calls` | `total`, `by_tool`, `failure`, `failure_by_tool`, `failure_details` |
| `session_id`, `resume` | `--resume <session-id>` · `resumed_from`, `reused_files`, `rerun_files`, `previous_model`, `current_model` |
| `llm`, `trace_id` | `llm.model`, `llm.provider` · OpenTelemetry |
| `groups`, `project_summary` | Группы ревью и необязательная сводка сканирования. |
| `message`, `warnings`, `retry_report` | Сводка, пропуски и повторы. |
| `analysis`, `analysis_meta` | `--analysis` → `schema_version`, `review_status`, `analysis` (Markdown), `analysis_raw`, `analysis_meta.execution_status`, `analysis_meta.usage`, `analysis_meta.elapsed` |

### Коды завершения (`ocr review`) {#exit-codes}

| Код | Значение |
| --- | --- |
| `0` | Завершено (в том числе с замечаниями), пропущено или выполнено частично только из-за бюджета. |
| `1` | Сбой либо неполная проверка из-за тайм-аута, провайдера или настроек. Частичные результаты возможны. |

Для строгого CI требуйте `status: complete` и нулевое или отсутствующее `tool_calls.failure_by_tool.code_comment`. Проверяйте серьёзность отдельно. Сбой анализа не меняет код выхода ревью.

## `ocr session`

| Команда | Псевдоним | Назначение |
| --- | --- | --- |
| [`ocr session list`](#ocr-session-list) | `ocr sessions list`, `ocr session ls` | Выводит список сохранённых сессий ревью. |
| [`ocr session show <id>`](#ocr-session-show) | `ocr sessions show <id>` | Показывает одну сессию и контрольные точки по каждому файлу. |
| [`ocr session comments <id>`](#ocr-session-comments) | `ocr sessions comments <id>` | Выводит комментарии ревью, записанные в одной сессии. |
| [`ocr session compare <before> <after>`](#ocr-session-compare) | `ocr session diff <before> <after>` | Сравнивает находки двух сессий: новые, сохранившиеся, устранённые, не проверенные. |
| [`ocr session export [id]`](#ocr-session-export) | — | Экспортирует одну сессию в автономный HTML-файл. |
| [`ocr session rm <id>`](#ocr-session-rm) | `ocr session delete <id>`, `ocr session remove <id>` | Удаляет одну сохранённую сессию ревью. |

### `ocr session list`

```bash
ocr session list --branch main --limit 5
```

| Флаг | По умолчанию | Описание |
| --- | --- | --- |
| `--repo <path>` | текущий каталог | Репозиторий, сессии которого нужно вывести. |
| `--json` | `false` | Вывести сводки сессий в формате JSON. |
| `--limit <n>` | `20` | Ограничить число выведенных сессий. Используйте `0`, чтобы снять ограничение. |
| `--branch <name>` | — | Точное имя с учётом регистра, до `--limit`. |

### `ocr session show`

```bash
ocr session show <id> --json
```

| Флаг | По умолчанию | Описание |
| --- | --- | --- |
| `--repo <path>` | все репозитории | Ограничить поиск сессии указанным существующим каталогом репозитория. |
| `--json` | `false` | Вывести метаданные сессии и элементы по файлам в формате JSON. |

### `ocr session comments`

```bash
ocr session comments <id> --severity critical,high
```

| Флаг | По умолчанию | Описание |
| --- | --- | --- |
| `--repo <path>` | текущий каталог | Репозиторий, сессию которого нужно проверить. |
| `--json` | `false` | Вывести комментарии как массив JSON. |
| `--severity <list>` | все | Включить перечисленные через запятую уровни серьёзности (`critical`, `high`, `medium`, `low`). |
| `--category <list>` | все | Включить перечисленные через запятую категории (например, `bug`, `security`). |

### `ocr session compare`

```bash
ocr session compare <before> <after> --json
```

Сравнивайте сессии одного репозитория. Если файл не проверяли повторно, старое замечание получит `not_reviewed`, а не `resolved`.

| Флаг | По умолчанию | Описание |
| --- | --- | --- |
| `--repo <path>` | текущий каталог | Репозиторий, сессии которого сравниваются. |
| `--json` | `false` | Выводит результат сравнения в JSON (`new`, `persisting`, `resolved`, `not_reviewed`). |

### `ocr session export`

```bash
ocr session export -o review.html
```

Без ID экспортируется последняя сессия. Перед публикацией проверьте HTML: он может содержать исходный код.

| Флаг | По умолчанию | Описание |
| --- | --- | --- |
| `--repo <path>` | текущий каталог | Репозиторий, сессия которого экспортируется. |
| `--output <path>`, `-o` | stdout | Записать HTML в файл вместо stdout. |

### `ocr session rm`

Удаляет сессию и данные анализа. Для повторяющегося ID укажите `--repo`. При неинтерактивном stdin удаление отменяется без `--yes` (`-y`).

| Флаг | По умолчанию | Описание |
| --- | --- | --- |
| `--repo <path>` | все репозитории | Искать сессию только в этом репозитории. |
| `--yes`, `-y` | `false` | Пропустить запрос подтверждения. |

`ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --yes`

## `ocr rules`

Показывает, какое правило применяется к указанному пути файла и откуда оно получено. [Правила ревью](../review-rules/)

```text
ocr rules check [--repo <path>] [--rule <path>] <file>
```

## `ocr config`

[Настройка модели](../configuration/) · [Расширенные настройки](../advanced-configuration/) · [Сопоставление имён провайдеров](../advanced-configuration/#provider-name-matching)

| Команда | Назначение |
| --- | --- |
| `ocr config set <key> <value>` | Сохраняет значение конфигурации в `~/.opencodereview/config.json`. |
| [`ocr config unset <key>`](../advanced-configuration/#reset-settings) | Сбрасывает сохранённую настройку или удаляет пользовательского провайдера либо MCP-сервер. |
| `ocr config provider` | Интерактивный TUI для настройки провайдера. |
| `ocr config model` | Интерактивный TUI для выбора модели. |

## `ocr auth`

[Предварительная версия входа через ChatGPT](../chatgpt-preview/)

```text
ocr auth login [--no-browser] [--new-account | --enable-plan] [--account <id>]
ocr auth status [--account <id>]
ocr auth select <saved-client-id>
ocr auth logout [--account <id>]
```

По умолчанию `--provider chatgpt`. `--no-browser` выводит локальный URL, `--enable-plan` запрашивает согласие сохранённой учётной записи. Коды устройств не поддерживаются.

## `ocr llm`

| Команда | Назначение |
| --- | --- |
| `ocr llm test` | Отправляет небольшой запрос в чат для проверки настроенного эндпоинта. |
| `ocr llm providers [--json]` | Выводит список всех встроенных LLM-провайдеров. |
| `ocr llm models` | Модели активной учётной записи ChatGPT. |

## `ocr delegate` {#ocr-delegate}

[Режим делегирования](../integrations/delegate/) · `ocr d` · `--format text` / `--format json`

```bash
ocr delegate preview --from main
ocr delegate rule --from main src/app.ts
```

## `ocr viewer`

[Просмотр сессий](../viewer/)

`ocr v` · `--addr localhost:5483` · `--open auto`

```text
ocr viewer [--addr <host:port>] [--open auto|always|never]
```

## `ocr version`

`ocr version` · `ocr --version` · `ocr -V`

## `ocr completion` {#ocr-completion}

Включите дополнение команд в текущей оболочке:

**Bash**

```bash
source <(ocr completion bash)
```

**Zsh**

```zsh
autoload -Uz compinit && compinit
source <(ocr completion zsh)
```

**Fish**

```fish
ocr completion fish | source
```

**PowerShell**

```powershell
ocr completion powershell | Out-String | Invoke-Expression
```

## Советы и подводные камни {#tips-gotchas}

Для кратких требований используйте `--background`, для длинных — `--background-file`. В CI читайте JSON из stdout, оставив stderr для диагностики.

[Ревью с учётом требований](../reviewing-requirements/) · [CI/CD](../integrations/ci/) · [Часто задаваемые вопросы](../faq/)
