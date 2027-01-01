---
title: CI/CD
---

OCR проверяет изменения в pull request (PR) или merge request (MR) и публикует замечания у соответствующих строк кода. Выберите платформу:

[GitHub Actions](#github-actions) · [GitLab CI](#gitlab-ci) · [Другие платформы](#other-platforms)

## GitHub Actions {#github-actions}

### Установка процесса {#github-setup}

Сохраните [ocr-review.yml](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/ocr-review.yml) в ветке по умолчанию как `.github/workflows/ocr-review.yml`. Оставьте `contents: read` для чтения изменений и `pull-requests: write` для публикации комментариев.

Запуск происходит по событиям `pull_request_target` (`opened`, `synchronize`, `reopened`). Участник, владелец или соавтор репозитория может повторить проверку, начав комментарий в PR с `/open-code-review` или `@open-code-review`.

> Даже для PR из форков `pull_request_target` имеет доступ к секретам. Сохраните получение кода из доверенной базовой ветки и проверку автора комментария. Не запускайте в этом задании недоверенный код из PR.

### Настройка модели {#required-secrets}

**Settings → Secrets and variables → Actions**

| Раздел | Имя | Значение |
|---|---|---|
| Secrets | `OCR_LLM_URL` | Адрес API модели |
| Secrets | `OCR_LLM_AUTH_TOKEN` | Токен API |
| Variables | `OCR_LLM_MODEL` | Идентификатор модели |
| Variables | `OCR_LLM_USE_ANTHROPIC` | `true`: Anthropic Messages · `false`: OpenAI Chat Completions |

Откройте PR с небольшим изменением кода. Проверьте запуск **OpenCodeReview PR Review** в Actions, затем посмотрите сводку и комментарии к строкам в PR.

### Параметры действия {#action-inputs}

Добавьте нужные параметры в существующий блок `with:` шага `alibaba/open-code-review@main`. Сохраните настройки модели, `base_ref` и `head_sha`, чтобы при повторной проверке по комментарию использовались нужные коммиты.

```yaml
language: English
effort: medium
review_concurrency: '4'
stream_progress: 'true'
```

| Параметр | Назначение |
|---|---|
| `ocr_version` | Версия CLI, не ссылка на действие. По умолчанию `latest`. Нужен стабильный выпуск от 1.9.6. |
| `effort` | Число раундов проверки: `low` / `medium` / `high` · CLI ≥ 1.10.0 |
| `max_tokens_budget` | Мягкий лимит токенов ввода и вывода. `0` снимает ограничение. При исчерпании проверьте охват. |
| `stream_progress` | Показывать ход проверки в журнале. `true` → CLI ≥ 1.9.8 |
| `background` | [Контекст этой проверки](../../reviewing-requirements/) |
| `rule` | [Путь к файлу правил](../../review-rules/) |
| `llm_protocol` | `anthropic` / `openai` / `openai-responses` (приоритетнее `llm_use_anthropic`) |
| `llm_reasoning_effort` | `minimal` / `low` / `medium` / `high` / `max` · Только для протоколов, совместимых с OpenAI. Приоритет у `reasoning_effort` в `llm_extra_body`. |
| `github_token` | Для публикации по умолчанию используется `GITHUB_TOKEN`. См. [пример GitHub App](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/README.md#customize-the-review-comment-author-with-github-app). |

[action.yml](https://github.com/alibaba/open-code-review/blob/main/action.yml) · [JSON / SARIF](../../cli-reference/#output) · [Другие примеры](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/README.md)

### Устранение неполадок {#github-troubleshooting}

- **Нет запуска?** Проверьте [политику запуска](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution#creating-a-workflow-execution-policy) в **Settings → Actions → Policies**. Для публичных репозиториев явно разрешите `pull_request_target` в этом процессе. Для повторного запуска по комментарию нужен `issue_comment`.
- **Проверка неполная?** Скачайте артефакты и проверьте `ocr-stderr.log` и `manifest.coverage` в `ocr-result.json`. При исчерпании бюджета частичная проверка может завершиться успешно.

## GitLab CI {#gitlab-ci}

### Установка двух файлов {#gitlab-setup}

Скопируйте оба файла в корень репозитория. [`.gitlab-ci.yml`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/.gitlab-ci.yml) запускает OCR для MR, а [`post_review.py`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/post_review.py) публикует сводку и обсуждения строк кода.

Если конвейер уже есть, сохраните шаблон как `ci/ocr-review.yml`, подключите его к текущей конфигурации и добавьте `review` в `stages`. Оставьте скрипт в корне или измените путь к нему в задании.

```yaml
include:
  - local: 'ci/ocr-review.yml'
```

### Переменные CI/CD {#gitlab-variables}

**Settings → CI/CD → Variables**

Задайте `OCR_LLM_URL`, `OCR_LLM_AUTH_TOKEN` и `OCR_LLM_MODEL`. Маскируйте токены. Шаблон использует OpenAI Chat Completions и отключает режим рассуждений через `llm.extra_body`. Сверьте `llm.use_anthropic` и `llm.extra_body` с требованиями провайдера.

Для публикации используйте `GITLAB_API_TOKEN` с областью `api`. Если он не задан, скрипт пробует `CI_JOB_TOKEN`, у которого может не быть права комментировать. Передавайте учётные данные только доверенным заданиям.

| Необязательная переменная | Назначение |
|---|---|
| `OCR_VERSION` | Закрепить версию CLI · По умолчанию: `latest` |
| `OCR_LANGUAGE` | Язык проверки |
| `OCR_BACKGROUND` | `--background` |
| `OCR_RULE` | `--rule` |
| `OCR_REVIEW_CONCURRENCY` | `--concurrency` |

### Проверка результата {#gitlab-results}

Создайте MR и проверьте задание `code-review`. Даже если проверка завершилась ошибкой, задание попытается опубликовать полученные результаты. Скачайте артефакты `.ocr/ocr-result.json` и `.ocr/ocr-stderr.log`.

- `Cannot find merge-base` → Оставьте `GIT_DEPTH: 0`, чтобы Git нашёл общего предка.
- `403` → Проверьте членство в проекте, область действия токена и экземпляр GitLab.

[Примеры и настройки GitLab](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/README.md)

## Другие платформы {#other-platforms}

[Bitbucket Pipelines](https://github.com/alibaba/open-code-review/blob/main/examples/bitbucket_pipelines/README.md) · [CodeUp](https://github.com/alibaba/open-code-review/blob/main/examples/codeup_ci/README.md) · [GitFlic](https://github.com/alibaba/open-code-review/blob/main/examples/gitflic_ci/README.md) · [Gerrit](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/README.md) · [Azure Pipelines](https://github.com/alibaba/open-code-review/blob/main/examples/azure_pipelines/README.md)

[Справочник CLI](../../cli-reference/) · [Настройка модели](../../configuration/) · [Расширенные настройки](../../advanced-configuration/)
