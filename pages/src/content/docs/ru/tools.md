---
title: Встроенные инструменты
---

Агенты Review и Scan вызывают эти инструменты в основном цикле. На этапе Plan вызовы недоступны: в запрос на планирование Review включены только описания инструментов.

## Обзор инструментов {#tool-overview}

| Инструмент | Назначение | Review | Scan |
|---|---|:---:|:---:|
| [`file_read`](#fileread) | Чтение строк файла | ✓ | ✓ |
| [`file_read_diff`](#filereaddiff) | Просмотр изменений | ✓ | — |
| [`file_find`](#filefind) | Поиск файлов по имени | ✓ | ✓ |
| [`code_search`](#codesearch) | Поиск по коду | ✓ | ✓ |
| [`code_comment`](#codecomment) | Отправка замечаний | ✓ | ✓ |
| [`task_done`](#taskdone) | Завершение цикла | ✓ | ✓ |

`--analysis` запускает отдельную задачу. Она читает собранные данные через `context_read` и передаёт отчёт о влиянии через `submit_analysis`.

[Описания инструментов](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json) · [MCP-серверы](../mcp/)

## `file_read`

Читает файл с номерами строк. Каталоги не поддерживаются. `IS_TRUNCATED` указывает на усечение результата. При достижении лимита в 500 строк или 256 КиБ продолжайте со строки, следующей за последней в `LINE_RANGE`. На одну строку отводится до 2 048 байт. Сужение диапазона не вернёт обрезанный конец строки.

| Параметр | Тип | По умолчанию | Описание |
|---|---|---|---|
| `file_path` | string | Обязательный | Путь от корня репозитория. |
| `start_line` | integer | `1` | Начальная строка, счёт с 1. |
| `end_line` | integer | EOF | Конечная строка включительно. |
| `side` | string | `new` | [Только Review](#comparison-sides): `new` или `old`. |

<details>
<summary>Пример вызова: file_read</summary>

```json
{
  "name": "file_read",
  "input": {"file_path": "src/cart.go", "start_line": 10, "end_line": 12}
}
```

```text
File: src/cart.go (Total lines: 24)
IS_TRUNCATED: false
LINE_RANGE: 10-12
10|func first(items []Item) Item {
11|    return items[0]
12|}
```

</details>

## `file_read_diff`

Читает патчи текущего набора изменений. Отсутствующие пути перечислены после найденных diff. В строке остаются префикс diff и до 2 048 байт текста. Изменения могут попасть в обрезанную часть.

| Параметр | Тип | По умолчанию | Описание |
|---|---|---|---|
| `path_array` | string[] | Обязательный | Один или несколько изменённых путей. |

<details>
<summary>Пример вызова: file_read_diff</summary>

```json
{
  "name": "file_read_diff",
  "input": {"path_array": ["src/cart.go", "src/cart_test.go"]}
}
```

</details>

## `file_find`

Возвращает до 100 путей. Если совпадений по имени файла нет, проверяет полные пути от корня репозитория.

| Параметр | Тип | По умолчанию | Описание |
|---|---|---|---|
| `query_name` | string | Обязательный | Подстрока, не glob. |
| `case_sensitive` | boolean | `false` | Учитывать регистр. |
| `side` | string | `new` | [Только Review](#comparison-sides): `new` или `old`. |

<details>
<summary>Пример вызова: file_find</summary>

```json
{
  "name": "file_find",
  "input": {"query_name": "src/cart"}
}
```

</details>

## `code_search`

Ищет по содержимому через `git grep`. Лимит — 100 совпавших строк на все файлы, до 512 байт текста на строку. Сузьте `file_patterns`, чтобы увидеть другие результаты.

| Параметр | Тип | По умолчанию | Описание |
|---|---|---|---|
| `search_text` | string | Обязательный | Не пустая строка. Для обычного текста — одна строка до 256 байт в UTF-8. |
| `file_patterns` | string[] | Все файлы | Git pathspec |
| `case_sensitive` | boolean | `false` | Учитывать регистр. |
| `use_perl_regexp` | boolean | `false` | Включить регулярные выражения PCRE. |
| `side` | string | `new` | [Только Review](#comparison-sides): `new` или `old`. |

<details>
<summary>Пример вызова: code_search · Git pathspec</summary>

```json
{
  "name": "code_search",
  "input": {
    "search_text": "first(",
    "file_patterns": ["*.go", ":(exclude)vendor/"]
  }
}
```

| Цель                       | `file_patterns`                                                    |
| -------------------------- | ------------------------------------------------------------------ |
| Один файл                  | `["src/main.go"]`                                                  |
| Все файлы Go               | `["*.go"]`                                                         |
| Все файлы Go, кроме тестов | `["*.go", ":(exclude)*_test.go"]`                                  |
| Только один каталог        | `["src/api/"]`                                                     |
| Несколько типов без vendor | `["*.go", "*.ts", ":(exclude)vendor/", ":(exclude)node_modules/"]` |

</details>

## `code_comment`

Передаёт одно или несколько замечаний в массиве объектов `comments`. Поля каждого объекта указаны ниже. Чтение файла для контекста не добавляет его в область проверки.

| Параметр | Тип | По умолчанию | Описание |
|---|---|---|---|
| `path` | string | Обязательный | Проверяемый файл группы. |
| `content` | string | Обязательный | Условия и последствия. |
| `existing_code` | string | Обязательный | Скопируйте код для привязки комментария без изменений. В Review берите только подряд идущие добавленные строки из diff, в Scan — строки из сканируемого файла. |
| `category` | string | Обязательный | `bug`, `security`, `performance`, `maintainability`, `test`, `style`, `documentation`, `other` |
| `severity` | string | Обязательный | `critical`, `high`, `medium`, `low` |
| `suggestion_code` | string | — | Необязательная замена, не применяется автоматически. |

<details>
<summary>Пример вызова: code_comment</summary>

```json
{
  "name": "code_comment",
  "input": {
    "comments": [
      {
        "path": "src/cart.go",
        "content": "An empty cart causes an index-out-of-range panic.",
        "existing_code": "return items[0]",
        "category": "bug",
        "severity": "high"
      }
    ]
  }
}
```

</details>

## `task_done`

Завершает текущий цикл инструментов, а не всю проверку.

| Параметр | Тип | По умолчанию | Описание |
|---|---|---|---|
| `state` | string | Обязательный | `DONE` при завершении, `FAILED`, если выполнить задачу нельзя. |

<details>
<summary>Пример вызова: task_done</summary>

```json
{"name": "task_done", "input": {"state": "DONE"}}
```

</details>

## Стороны сравнения {#comparison-sides}

`file_read`, `file_find` и `code_search` используют те же [зафиксированные версии](../architecture/#review-inputs), что и diff. Только Review принимает `side`. Scan отклоняет этот параметр.

| `side` | Версия | Когда использовать |
|---|---|---|
| `new` | После (по умолчанию) | Новые пути и номера строк |
| `old` | До | Удалённые файлы и пути до переименования |

## Выполнение и ошибки {#execution}

Если файла нет, инструмент не переключается на другую сторону. Неверный путь или аргумент возвращает ошибку модели, чтобы она могла исправить запрос. Пустой результат поиска не ошибка. `code_comment` отправляет замечание на [проверку](../architecture/#findings), поэтому успешный вызов не гарантирует включения в отчёт.

## Расширение возможностей OCR {#extending-ocr}

Встроенные инструменты входят в состав OCR. Их нельзя отключить или изменить во время выполнения либо заменить одноимёнными инструментами MCP.

| Задача | Решение |
|---|---|
| Задать правила ревью для проекта | [Правила ревью](../review-rules/) |
| Добавить контекст для одной проверки | `--background` (в `ocr review` также доступен `--background-file`) |
| Подключить базу знаний или внешний сервис | [MCP-серверы](../mcp/) · Только для проверки коммита или диапазона |
| Добавить или изменить встроенный инструмент | [Участие в проекте](../contributing/) · Измените исходный код, пересоберите OCR, запустите тесты и бенчмарки. |
