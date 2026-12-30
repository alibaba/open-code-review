---
title: Телеметрия
---

Телеметрия **по умолчанию отключена**. Включите OpenTelemetry для учёта времени, токенов и ошибок нескольких запусков. Для одного запуска достаточно **Token Usage** в `ocr viewer`.

## Включение и отключение {#enabling-telemetry}

Для одного запуска по умолчанию используется stdout. Если задан адрес коллектора, данные отправятся туда.

```bash
OCR_ENABLE_TELEMETRY=1 ocr review --commit HEAD
```

Для постоянного включения используйте `ocr config set telemetry.enabled true`. При отключении также уберите переменную окружения:

```bash
unset OCR_ENABLE_TELEMETRY
ocr config set telemetry.enabled false
```

## Подключение коллектора OTLP {#endpoint-format}

Задайте адрес и включите телеметрию. Для HTTP укажите базовый URL: OCR добавит `/v1/traces` и `/v1/metrics`. Для gRPC не указывайте путь. `https://` и `host:port` используют TLS, `http://` — нет.

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_SERVICE_NAME=open-code-review
export OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
ocr review --commit HEAD
```

<details>
<summary>OTLP/gRPC</summary>

```bash
export OCR_ENABLE_TELEMETRY=1
export OTEL_SERVICE_NAME=open-code-review
export OTEL_EXPORTER_OTLP_PROTOCOL=grpc
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4317
ocr review --commit HEAD
```

</details>

| Поле | По умолчанию | Примечания |
| --- | --- | --- |
| `telemetry.enabled` | `false` | `OCR_ENABLE_TELEMETRY=1` |
| `telemetry.exporter` | `console` | `console` / `otlp` |
| `telemetry.otlp_endpoint` | — | `OTEL_EXPORTER_OTLP_ENDPOINT` → `otlp` |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `grpc` | `grpc` (4317) · `http/protobuf`, `http/json` (4318) |
| `OTEL_SERVICE_NAME` | `open-code-review` | `service.name` |
| `OTEL_METRICS_EXPORTER` | — | `none`: только трассировки |

## Что экспортируется {#what-gets-exported}

`ocr.llm.tokens_used` показывает расход по модели, `ocr.review.duration_seconds` — время, `ocr.llm.requests_total` — запросы по статусу.

### Метрики {#metrics}

<details>
<summary>Metric · Метки</summary>

| Метрика | Тип | Единица | Метки |
| --- | --- | --- | --- |
| `ocr.review.duration_seconds` | гистограмма | `s` | — |
| `ocr.files_reviewed_total` | счётчик | — | — |
| `ocr.comments_generated_total` | счётчик | — | — |
| `ocr.llm.requests_total` | счётчик | — | `model`, `status` (`ok` / `error`) |
| `ocr.llm.request_duration_seconds` | гистограмма | `s` | `model` |
| `ocr.llm.tokens_used` | счётчик | — | `model`, `type` (сейчас всегда `total`) |
| `ocr.tool.calls_total` | счётчик | — | `tool.name`, `status` (`ok` / `error`), `task.type` (`review` / `scan` / `analysis`) |
| `ocr.tool.execution_duration_seconds` | гистограмма | `s` | `tool.name`, `task.type` (`review` / `scan` / `analysis`) |

</details>

### Спаны {#spans}

<details>
<summary>Span · Основные атрибуты</summary>

| Спан | Основные атрибуты |
| --- | --- |
| `review.run` | `error` (устанавливается при сбое запуска) |
| `diff.parse` | `files.changed`, `lines.inserted`, `lines.deleted` |
| `subtask.execute.group.<group-key>` | `group.label`, `group.file_count`, `lines.changed`, `lines.changed.max_file` |
| `main.loop` | `group.label`, `round` |
| `llm.request` | `llm.model`, `llm.duration_ms`, `llm.total_tokens`, `llm.status` |
| `tool.execute.<tool-name>` | `tool.name`, `tool.duration_ms`, `tool.status` |
| `event.review.started` | `file.count`, `review.count`, `repo.dir` |
| `event.review.skipped` | `reason` (`invalid_utf8` / `too_large` / `snapshot_size_limit` / `unchanged` / `deleted` / `no_supported_files`), `file.count`, `invalid_utf8.count`, `too_large.count` (лимит токенов), `not_captured.count` (лимит размера файла при создании снимка рабочей области), `unchanged.count` |
| `event.grouping.skipped` | `strategy`, `file.count`, `lines.changed`, `threshold.files`, `threshold.lines` |
| `event.plan.skipped` | `group.label`, `group.file_count`, `lines.changed`, `lines.changed.max_file`, `threshold`, `threshold.group` |
| `event.plan.failed` | `group.label`, `message` |
| `event.token.threshold.exceeded` | `group.label`, `tokens`, `max_tokens`, `round` |
| `event.subtask.error` | `group.label`, `error` |

</details>

### События {#events}

<details>
<summary>event.*</summary>

| Событие | Значение |
| --- | --- |
| `review.started` | Различия загружены; известно количество файлов для ревью. |
| `no.files.changed` | После разрешения diff не осталось файлов. |
| `review.skipped` | После отбора не осталось файлов для ревью. Если одни файлы пропущены из-за лимита токенов, а другие — из-за ограничения размера при создании снимка, в `reason` приоритет получает `too_large`. Счётчики ведутся отдельно. |
| `grouping.skipped` | OCR определил группы локально. `strategy` принимает значение `bundle_all`, `per_file` или `local` для смешанных групп. Для одного файла всегда используется `per_file` без сообщения в терминале. |
| `plan.skipped` | Планирование включено флагом `--plan`, но для этой группы пропущено. |
| `plan.failed` | Этап планирования завершился с ошибкой; основной цикл запущен без плана. |
| `token.threshold.exceeded` | Число токенов промпта превысило 80 % от `MAX_TOKENS` (предел ввода); группа пропущена. |
| `subtask.error` | Подзадача отдельной группы завершилась с ошибкой; создаётся со статусом спана `Error`. |

</details>

## Журналирование содержимого {#content-logging}

Телеметрия содержит имена моделей, пути к репозиториям и ошибки, но не тексты запросов и ответов. Локальные файлы сеансов могут содержать исходный код. [Просмотр сессий](../viewer/)

> Отдельная запись HTTP по умолчанию отключена. `OCR_RAW_LOGGING=1` маскирует заголовки, но сохраняет тела запросов и ответов без изменений, включая повторы. Ограничьте доступ и удалите переменную после отладки.

`~/.opencodereview/raw/<encoded-repo>/<session-id>.jsonl` · `OCR_HOME`

## Устранение неполадок {#troubleshooting}

Нет трассировок? Проверьте включение, протокол, порт и TLS. Найдите `service.name=open-code-review` в коллекторе. Нет метрик? Проверьте их обработку и `OTEL_METRICS_EXPORTER`.

[Расширенные настройки](../advanced-configuration/) · [OpenTelemetry](https://opentelemetry.io/docs/collector/)
