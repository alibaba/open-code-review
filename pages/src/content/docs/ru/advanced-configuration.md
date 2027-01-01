---
title: Расширенные настройки
---

Интерактивная настройка: [Настройка модели](../configuration/) · [Общие параметры](../cli-reference/#shared-options)

## Файл конфигурации и приоритеты {#configuration-file}

`ocr config set` сохраняет значения в `~/.opencodereview/config.json` по умолчанию. `--provider` и `--model` действуют только на текущий запуск.

В первую очередь учитывается `--provider`. Иначе OCR проверяет сохранённые настройки, `OCR_LLM_*`, переменные Claude Code и настройки оболочки. Источник показывает `ocr llm test`.

Сохраните настройку через `ocr config set effort low`, сбросьте её через `ocr config unset effort`.

## Неинтерактивная настройка (CI / среды без TUI) {#non-interactive-setup-ci-no-tui-environments}

В чистом окружении CI задайте адрес, токен и модель вместе. Передавайте токен как секрет CI. Выберите протокол своего API.

```bash
export OCR_LLM_URL="https://api.openai.com/v1/chat/completions"
export OCR_LLM_TOKEN="$OPENAI_API_KEY"
export OCR_LLM_MODEL="gpt-4.1"
export OCR_LLM_PROTOCOL=openai
ocr llm test
```

### Использование существующих переменных окружения {#reuse-existing-environment-variables}

| Поле | Примечания |
| --- | --- |
| `OCR_LLM_URL` | Адрес API |
| `OCR_LLM_TOKEN` | API key |
| `OCR_LLM_MODEL` | ID модели |
| `OCR_LLM_PROTOCOL` | `anthropic` / `openai` / `openai-responses` · Важнее `OCR_USE_ANTHROPIC`. |
| `OCR_LLM_AUTH_HEADER` | Anthropic: `x-api-key` / `Authorization` |
| `OCR_LLM_EXTRA_HEADERS` | `key=value,key2=value2` |
| `OCR_LLM_TIMEOUT` | Тайм-аут запроса в секундах, приоритетнее `timeout_sec`. |
| `OCR_LANGUAGE` | Язык при пустом `language`. |
| `OCR_HOME` | `~/.opencodereview` · Где OCR хранит состояние |

Claude Code: `ANTHROPIC_BASE_URL` + `ANTHROPIC_AUTH_TOKEN` + `ANTHROPIC_MODEL`.

## Параметры провайдеров {#provider-options}

Для встроенных провайдеров используйте `providers.<name>`, для своих шлюзов — `custom_providers.<name>`. Если имя содержит точки, сначала выберите провайдера.

### Сопоставление имён провайдеров {#provider-name-matching}

Команда `ocr config`, интерактивные меню и параметр `--provider` команд `review` и `scan` используют одни и те же правила поиска сохранённого провайдера.

- Точное совпадение ключа с учётом регистра имеет приоритет. Иначе единственное совпадение без учёта регистра использует сохранённый ключ, сохраняя его написание.
- Если сохранённых совпадений нет, действуют прежние правила создания или отсутствия записи. Первые настройки встроенного провайдера сохраняются под именем из реестра (`openai`); новый пользовательский провайдер сохраняет введённое написание (`My-Gateway`).
- При нескольких совпадениях укажите точное сохранённое написание. Например, если есть старые записи `OpenAI` и `openai`, ввод `OPENAI` сообщает о неоднозначности с отсортированными именами до любой записи или запроса к модели. Для пользовательских провайдеров действует то же правило.

Чтение, выбор и редактирование записи не являются переименованием: OCR никогда не переносит и не объединяет ключи молча, а ID моделей остаются неизменными. Явное создание или переименование пользовательского провайдера отклоняет совпадение с другим провайдером без учёта регистра; встроенные имена зарезервированы для обеих операций.

На вкладке Official в TUI есть одна строка на предустановку, а не на каждый старый сохранённый ключ. Для переключения между старыми встроенными записями, различающимися только регистром, используйте `ocr config set provider <name>` с точным сохранённым написанием.

### Переопределение Base URL встроенного провайдера {#overriding-a-built-in-provider-s-base-url}

Шлюз получает код и данные авторизации. Используйте только доверенный шлюз. Адрес ChatGPT изменить нельзя. [Предварительная версия входа через ChatGPT](../chatgpt-preview/)

```bash
ocr config set providers.openai.url https://gateway.example.com/v1
```

### Пользовательские провайдеры {#custom-providers}

| `protocol` | API | `url` |
| --- | --- | --- |
| `openai` | Chat Completions | `https://api.openai.com/v1` |
| `openai-responses` | Responses | `https://api.openai.com/v1` |
| `anthropic` | Messages | `https://api.anthropic.com` |
| `anthropic-bedrock` | Amazon Bedrock | `aws_region` |

Укажите базовый URL API без пути запроса. Пример для Ollama с поддержкой вызова инструментов:

```bash
ocr config set provider ollama
ocr config set custom_providers.ollama.protocol openai
ocr config set custom_providers.ollama.url http://127.0.0.1:11434/v1
ocr config set custom_providers.ollama.model qwen3:32b
ocr config set custom_providers.ollama.api_key ollama
ocr llm test
```

### AWS Bedrock {#aws-bedrock}

Для `anthropic-bedrock` по умолчанию используются учётные данные AWS, а не ключ API. Выберите модель или профиль вывода своего региона.

| Поле | Значение |
| --- | --- |
| `providers.bedrock.aws_region` | Регион, чей хост `bedrock-runtime` обслуживает запрос. По умолчанию — `AWS_REGION` или активный профиль. |
| `providers.bedrock.aws_profile` | Именованный профиль для получения учётных данных. По умолчанию — `AWS_PROFILE` или окружающая цепочка. |

<details>
<summary>AWS CLI · Bedrock</summary>

```bash
aws bedrock list-inference-profiles --region us-west-2
```

Укажите ID профиля в `BEDROCK_MODEL_ID`.

```bash
ocr config set provider bedrock
ocr config set providers.bedrock.aws_region us-west-2
ocr config set model "$BEDROCK_MODEL_ID"
```

</details>

### Использование CC-Switch {#using-cc-switch}

- Anthropic: `ocr config set providers.anthropic.url http://127.0.0.1:15721`
- OpenAI: `ocr config set providers.openai.url http://127.0.0.1:15721/v1`

## Получение API-ключа из команды {#api-key-from-a-command}

Приоритет ключа: `api_key` → `api_key_cmd` → переменная встроенного провайдера. Для своего провайдера нет автоматического поиска переменной.

Команда выполняется в оболочке. Доверяйте только проверенным настройкам. Требуется успешный выход за 60 секунд и одна непустая строка до 64 КиБ. При ошибке другой ключ не подставляется.

```bash
ocr config set providers.anthropic.api_key_cmd "op read op://dev/anthropic/api-key"
```

<details>
<summary>macOS · Linux</summary>

macOS

```bash
ocr config set providers.anthropic.api_key_cmd "security find-generic-password -s ocr-anthropic -w"
```

Linux

```bash
ocr config set providers.anthropic.api_key_cmd "secret-tool lookup service ocr-anthropic"
```

</details>

## Тайм-ауты {#timeouts}

Действует более короткий срок. При `LLM request timeout` одного увеличения `--timeout` недостаточно.

| Флаг | По умолчанию | Описание |
| --- | --- | --- |
| `--timeout` | 15 мин | На задачу с повторами. Для ревью 15/30/45 мин по уровню. `0` отключает срок. |
| `timeout_sec` | 300 с | Один запрос модели. `0` по умолчанию. |
| `OCR_LLM_TIMEOUT` | — | Заменяет тайм-аут провайдера в секундах. |

```bash
ocr config set providers.openai.timeout_sec 600
```

### Количество повторных попыток {#retry-attempts}

`max_retries` задаёт число повторов на запрос (0–10, по умолчанию 5). `0` отключает повторы. Запросы по подписке ChatGPT и запросы с тайм-аутом не повторяются. Для медленных моделей увеличьте `timeout_sec`.

```bash
ocr config set providers.openai.max_retries 1
```

### Дополнительные HTTP-коды для повторных попыток {#additional-retry-status-codes}

408, 409, 429 и 5xx уже обрабатываются. Добавляйте другие 4xx только для временных ошибок провайдера.

`ocr config set custom_providers.gateway.retry_codes 400,403`

## Лимит запроса {#prompt-limit}

`max_tokens` ограничивает ввод подзадачи, не вывод и не общую стоимость. Флаг CLI заменяет настройку на один запуск.

По умолчанию `review` — 200 000 токенов, `scan` — 58 888.

У ревью и анализа отдельные мягкие лимиты. `0` без ограничений. Проверьте полноту результатов.

```bash
ocr review --analysis --max-tokens-budget 100000 --analysis-max-tokens-budget 30000
```

### Предустановка усилий ревью (effort) {#review-effort}

`low` / `medium` / `high` · [Ревью изменений](../review/#effort)

```bash
ocr review --effort high
```

## Отправка полей, специфичных для поставщика {#send-vendor-specific-fields}

`extra_body` принимает объект JSON, `extra_headers` — пары `ключ=значение` через запятую. Указывайте только поддерживаемые поля.

### Аффинити сессии для кеширования промптов {#session-affinity-for-prompt-caching}

В обоих полях `{ocr_session_key}` подставляет постоянный ключ диалога.

```bash
ocr config set providers.openai.extra_body '{"prompt_cache_key":"{ocr_session_key}"}'
```

```bash
ocr config set custom_providers.gateway.extra_headers "x-session-affinity={ocr_session_key}"
```

## `ocr config unset` {#reset-settings}

Для одного поля используйте `providers.<name>.<field>` и для своих провайдеров. `unset custom_providers.<name>` удаляет запись целиком. `unset provider` сбрасывает выбор провайдера и модели.

В `ocr config unset custom_providers.<name>` точное совпадение полного сохранённого имени имеет приоритет, в том числе для имён с точками. Если совпадение полного имени без учёта регистра конкурирует с допустимым путём вспомогательного поля уже сохранённого провайдера, операция отклоняется как неоднозначная; одна лишь предустановка без сохранённых настроек не является конкурирующим путём поля.

`timeout_sec` · `max_retries` · `retry_codes` · `extra_body` · `extra_headers`

```bash
ocr config unset providers.openai.timeout_sec
```

## Где OCR хранит состояние {#where-ocr-stores-state}

Задайте абсолютный путь `OCR_HOME` для настройки, ревью и просмотра. Перенесите старые данные вручную. Для помощника GitHub PR оставьте `OCR_HOME` пустым или не задавайте.

| Поле | Примечания |
| --- | --- |
| `config.json` | [Настройка модели](../configuration/) |
| `rule.json` | [Правила ревью](../review-rules/) |
| `sessions/` | [Просмотр сессий](../viewer/) |
| `raw/` | [`OCR_RAW_LOGGING`](../telemetry/#content-logging) |

`OCR_HOME` не меняет расположение правил проекта и файлов обновления npm. [Установка](../installation/)
