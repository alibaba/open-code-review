---
title: CI/CD
sidebar:
  order: 4
---

Запускайте OCR для каждого Pull Request или Merge Request. В основном
репозитории есть два готовых конвейера, которые достаточно скопировать и
настроить: один для GitHub Actions, другой для GitLab CI. Оба являются тонкими
обёртками над основной командой, описанной в
[справочнике CLI](/docs/cli-reference#json).

## Как работает интеграция с CI/CD {#how-ci-cd-integration-works}

Все рецепты на этой странице следуют одной схеме; разделы GitHub Actions и
GitLab CI ниже представляют её конкретные реализации:

1. **Запуск по событию PR / MR.** Новый pull request, обновлённый merge request
   или ручной комментарий `/open-code-review` запускает задачу.
2. **Установка `ocr`** на runner, обычно командой
   `npm install -g @alibaba-group/open-code-review`. Runner временный, поэтому
   это выполняется при каждом запуске.
3. **Настройка LLM** из секретов CI с помощью `ocr config set` (эндпоинт,
   токен, модель). Сохранённого `~/.opencodereview`, который можно было бы
   использовать как резервный источник, нет.
4. **Запуск ревью в режиме диапазона** с машиночитаемым выводом, чтобы stdout
   содержал чистый объект JSON:

   ```bash
   ocr review \
     --from "origin/<base-branch>" \
     --to "origin/<head-branch>" \
     --format json \
     --audience agent
   ```

   `--format json` предоставляет данные для разбора, а `--audience agent`
   подавляет строки хода выполнения. Формат объекта, используемого всеми
   рецептами, описан в разделе [Вывод JSON](/docs/cli-reference#json).
5. **Разбор JSON** и обход `comments[]`.
6. **Публикация комментариев** обратно в PR / MR через API ревью провайдера.
   Записи без допустимых сведений о строках (замечания на уровне файла)
   включаются в итоговую заметку вместо встроенных комментариев. Если API
   пакетной публикации отклоняет запрос, этап публикации также возвращается к
   обычному итоговому комментарию.

Всегда используются два вида учётных данных: **учётные данные LLM**, с помощью
которых OCR создаёт замечания, и **токен записи PR/MR**, с помощью которого
этап публикации отправляет комментарии. В рецепте GitHub второй токен бесплатно
предоставляется как `GITHUB_TOKEN`. Для GitLab рекомендуется явно заданный
`GITLAB_API_TOKEN`, но для MR из форков в качестве резервного варианта
используется встроенный `CI_JOB_TOKEN` (он может публиковать обсуждения через
`/discussions`). Для надёжности рекомендуется отдельный токен.

## GitHub Actions {#github-actions}

Исходный workflow находится в
[`examples/github_actions/ocr-review.yml`](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/ocr-review.yml).

### Что он делает {#github-actions-what-it-does}

- Запускается по `pull_request_target` (`opened`, `synchronize`, `reopened`) **и** по событиям
  `issue_comment`, тело которых начинается с `/open-code-review` или
  `@open-code-review`. Второй вариант позволяет ревьюерам повторно запускать
  OCR по запросу, оставив комментарий в PR. ([`pull_request_target`](https://docs.github.com/en/actions/reference/security/securely-using-pull_request_target) используется
  вместо `pull_request`, чтобы секреты были доступны даже для PR из форков;
  OCR только читает diff и не выполняет код из PR.)
- Устанавливает OCR командой
  `npm install -g @alibaba-group/open-code-review`, записывает конфигурацию с
  помощью `ocr config set`, затем запускает основную команду в режиме диапазона
  веток.
- Разбирает объект JSON и публикует каждое замечание как встроенный комментарий
  ревью через GitHub Pull Request Review API. Комментарии без сведений о
  строках включаются в итоговый текст. При сбое пакетной публикации workflow
  публикует комментарии по одному и выводит статистику в итоговом комментарии.

### Установка {#github-actions-install}

Поместите workflow в свой репозиторий:

```bash
mkdir -p .github/workflows
curl -o .github/workflows/ocr-review.yml \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/examples/github_actions/ocr-review.yml
```

С [2 декабря 2026 года](https://github.blog/changelog/2026-11-02-pull_request_target-blocked-by-default-december-2/) событие `pull_request_target` будет по умолчанию блокироваться в публичных репозиториях на GitHub, если применимая политика событий Actions явно его не разрешает. Если вам нужно, чтобы OCR по-прежнему запускался автоматически при создании, обновлении или повторном открытии PR, откройте в репозитории **Settings → Actions → Policies** и [создайте или обновите политику для рабочего процесса](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution#creating-a-workflow-execution-policy).

- При создании политики нажмите **Add target** в разделе **Target workflows** и укажите `.github/workflows/ocr-review.yml`.
- В разделе **Restrict events** разрешите `pull_request_target` для автоматического ревью и `issue_comment` для повторного ревью по комментарию.
- Выберите **Active** в поле **Enforcement status** и сохраните политику.
- Примечание: перед обновлением существующей политики убедитесь, что она применяется только к `.github/workflows/ocr-review.yml`.

### Необходимые секреты {#required-secrets}

Задайте их в разделе **Settings → Secrets and variables → Actions**:

| Секрет | Обязательно | Описание |
|---|---|---|
| `OCR_LLM_URL` | Да | Эндпоинт LLM API (например, `https://api.openai.com/v1/chat/completions`). |
| `OCR_LLM_AUTH_TOKEN` | Да | Токен аутентификации LLM API. Этот секрет CI передаётся в `ocr config set llm.auth_token`. (Прямая переменная окружения OCR называется `OCR_LLM_TOKEN`, а не `OCR_LLM_AUTH_TOKEN`.) |
| `OCR_LLM_MODEL` | Нет | Имя модели. Значения по умолчанию нет, его нужно задать явно. |
| `OCR_LLM_USE_ANTHROPIC` | Нет | Установите `true` для моделей Anthropic Claude. |

`GITHUB_TOKEN` предоставляется автоматически; workflow объявляет разрешение
`pull-requests: write`, чтобы публиковать комментарии ревью.

> При запуске workflow также выполняет
> `ocr config set llm.extra_body '{"thinking": {"type": "disabled"}}'`,
> отключая запросы режима мышления для совместимости с провайдерами LLM,
> которые не поддерживают это поле. Удалите строку, если вашему провайдеру
> требуется включённый режим мышления.

### Параметры action {#action-inputs}

Исходный workflow делегирует ревью переиспользуемому составному action
([`action.yml`](https://github.com/alibaba/open-code-review/blob/main/action.yml))
через `uses: alibaba/open-code-review@main`. Помимо учётных данных выше,
эти входные параметры настраивают само ревью — передавайте их в `with:` шага
action:

| Параметр | По умолчанию | Описание |
|---|---|---|
| `effort` | `''` | Пресет интенсивности ревью, передаваемый в `ocr review --effort`: `low`, `medium` или `high` (без учёта регистра). Пустое значение сохраняет значение CLI по умолчанию (настроенное значение или medium). Требуется OCR v1.10.0 или новее — на более старых версиях action завершается раньше с понятной ошибкой. |
| `max_tokens_budget` | `''` | Общий лимит токенов (ввод + вывод), передаваемый в `ocr review --max-tokens-budget`. Пустое значение или `'0'` означает «без ограничений». Проверяется перед каждым раундом LLM: подзадача, уже превысившая лимит, получает один финальный раунд, чтобы отправить найденное, новые подзадачи не запускаются, файлы сверх бюджета и пропущенные файлы отмечаются как `failed(budget)`. Если часть элементов проверена и единственная причина остановки — лимит токенов, код выхода равен 0. При ошибке выполнения (например, тайм-ауте или ошибке провайдера) код выхода ненулевой. То же относится к сбою всех выбранных элементов, даже если причина только в лимите. CLI выводит полученные результаты. Даже при ненулевом коде Action пытается опубликовать отчёт текущего запуска, а затем возвращает исходный код выхода. |
| `llm_reasoning_effort` | `''` | Глубина рассуждений для моделей с управляемым полем запроса `reasoning_effort` (например, GLM-5.x, reasoning-модели OpenAI): `minimal`, `low`, `medium`, `high`, `max` (без учёта регистра). Значение вливается в тело запроса через `llm_extra_body`, поэтому работает со всеми опубликованными версиями CLI; явный ключ `reasoning_effort` в `llm_extra_body` имеет приоритет над этим параметром. Пустое значение (по умолчанию) ничего не отправляет. Только для OpenAI-совместимых протоколов — Anthropic API отклоняет неизвестные поля тела, поэтому на протоколе Anthropic action завершается сразу; управляйте режимом мышления Anthropic через явный ключ в `llm_extra_body`. |
| `stream_progress` | `'false'` | Значение `'true'` транслирует живые строки прогресса `[ocr]` в лог workflow (human audience в stderr) вместо молчания до конца запуска. Влияет только на отображение: stderr по-прежнему записывается в файл для артефактов и публикации комментариев. |

```yaml
- uses: alibaba/open-code-review@main
  with:
    llm_url: ${{ secrets.OCR_LLM_URL }}
    llm_auth_token: ${{ secrets.OCR_LLM_AUTH_TOKEN }}
    llm_model: ${{ vars.OCR_LLM_MODEL }}
    llm_use_anthropic: ${{ vars.OCR_LLM_USE_ANTHROPIC }}
    effort: high
    max_tokens_budget: '10000000'
    llm_reasoning_effort: low
    stream_progress: 'true'
```

Полный список параметров см. в
[`action.yml`](https://github.com/alibaba/open-code-review/blob/main/action.yml) —
включая режимы публикации (`sticky_summary`, `incremental`), маршрутизацию по
важности/категориям и чекпоинты между пушами.

### Настройка {#github-actions-customization}

Все следующие изменения вносятся в только что скопированный файл workflow
(`.github/workflows/ocr-review.yml`).

#### Фоновый контекст {#github-actions-background-context}

`--background` — единственный флаг с наибольшим влиянием на результат; см.
[советы, применимые ко всем шаблонам](/docs/cli-reference#tips-gotchas).
Передайте заголовок PR (особенно эффективно, если заголовки следуют
семантическому соглашению вроде `feat(auth): add OAuth2 support`):

```yaml
- name: Run OCR review
  env:
    PR_TITLE: ${{ github.event.pull_request.title }}
    BASE_REF: ${{ github.base_ref }}
    HEAD_REF: ${{ github.head_ref }}
  run: |
    ocr review \
      --background "$PR_TITLE" \
      --from "origin/$BASE_REF" \
      --to "origin/$HEAD_REF" \
      --format json --audience agent
```

Передавайте управляемые из PR значения через `env:`, а не подставляйте
`${{ }}` непосредственно в `run:`. GitHub текстово заменяет `${{ }}` *до*
разбора строки оболочкой, поэтому заголовок PR или имя ветки с метасимволами
оболочки может привести к выполнению команд на runner.

#### Пользовательские правила {#custom-rules}

Передайте файл правил проекта с помощью `--rule`:

```yaml
- name: Run OCR review
  env:
    BASE_REF: ${{ github.base_ref }}
    HEAD_REF: ${{ github.head_ref }}
  run: |
    ocr review --rule ./my-rules.json \
      --from "origin/$BASE_REF" \
      --to "origin/$HEAD_REF"
```

Схема описана в разделе [Правила ревью](../../review-rules/).

#### Параллелизм {#concurrency}

По умолчанию параллельно работают 8 субагентов — по одному на подзадачу.
Для крупных PR уменьшите это число, чтобы не превысить ограничения частоты
запросов провайдера LLM:

```yaml
- name: Run OCR review
  env:
    BASE_REF: ${{ github.base_ref }}
    HEAD_REF: ${{ github.head_ref }}
  run: |
    ocr review --concurrency 5 \
      --from "origin/$BASE_REF" \
      --to "origin/$HEAD_REF"
```

#### Шаблон запуска {#trigger-pattern}

Стандартный workflow запускается при **открытии** PR и по комментариям в PR,
начинающимся с `/open-code-review` или `@open-code-review`. Два распространённых
варианта изменения:

Запускать на большем числе событий жизненного цикла PR (например, повторять
ревью после отправки новых коммитов):

```yaml
on:
  pull_request:
    types: [opened, synchronize, reopened, ready_for_review]
```

Использовать другое ключевое слово в комментарии:

```yaml
if: |
  github.event_name == 'pull_request' ||
  (github.event_name == 'issue_comment'
    && github.event.issue.pull_request
    && startsWith(github.event.comment.body, '/review'))
```

Проверка `github.event.issue.pull_request` гарантирует, что комментарий
оставлен в PR, а не в обычной задаче.

#### Закрепление версии OCR {#github-actions-pin-the-ocr-version}

Стандартный workflow устанавливает последнюю опубликованную версию. Чтобы
закрепить конкретную:

```yaml
- name: Install OpenCodeReview
  run: npm install -g @alibaba-group/open-code-review@1.0.0
```

#### Публикация от имени GitHub App {#post-under-a-github-app-identity}

По умолчанию комментарии ревью отправляет `github-actions[bot]`. Чтобы
публиковать их от имени брендированного бота вроде `OpenCodeReview Bot`,
замените `GITHUB_TOKEN` токеном установки GitHub App.

1. **Создайте приложение** в разделе *Settings → Developer settings → GitHub
   Apps → New GitHub App*. Отключите webhook: для этого сценария он не нужен.
   В разделе *Repository permissions* предоставьте:
   - **Pull requests**: Read and write;
   - **Contents**: Read-only (для получения diff);
   - **Metadata**: Read-only (обязательно).

2. **Создайте закрытый ключ** на странице настроек приложения и скачайте файл
   `.pem`. Запишите **App ID** с той же страницы.

3. **Установите приложение** в репозитории, которые OCR должен проверять.
   Installation ID указан в URL после установки, например
   `https://github.com/settings/installations/12345` → ID равен `12345`.

4. **Добавьте три секрета** в разделе *Settings → Secrets and variables →
   Actions*:

   | Секрет | Значение |
   |---|---|
   | `GITHUB_APP_ID` | App ID. |
   | `GITHUB_APP_PRIVATE_KEY` | Полное содержимое файла `.pem`, включая строки `-----BEGIN RSA PRIVATE KEY-----` и `-----END RSA PRIVATE KEY-----`. |
   | `GITHUB_APP_INSTALLATION_ID` | Installation ID. |

5. **Создайте токен и используйте его** на этапе публикации комментариев:

   ```yaml
   - name: Get GitHub App Token
     id: app-token
     uses: actions/create-github-app-token@v1
     with:
       app-id: ${{ secrets.GITHUB_APP_ID }}
       private-key: ${{ secrets.GITHUB_APP_PRIVATE_KEY }}

   - name: Post review comments to PR
     uses: actions/github-script@v7
     with:
       github-token: ${{ steps.app-token.outputs.token }}
       script: |
         # ...existing post script...
   ```

Теперь ревью будут публиковаться от имени приложения вместо
`github-actions[bot]`.

#### Загрузка находок в GitHub Code Scanning (SARIF) {#upload-findings-to-github-code-scanning-sarif}

`--format sarif` записывает отчёт
[SARIF 2.1.0](https://docs.oasis-open.org/sarif/sarif/v2.1.0/sarif-v2.1.0.html)
в stdout. Перенаправьте его в файл и загрузите с помощью action
`upload-sarif` из CodeQL, чтобы находки появились в разделе
**Security → Code scanning**:

```yaml
- name: Run OCR review
  env:
    BASE_REF: ${{ github.base_ref }}
    HEAD_REF: ${{ github.head_ref }}
  run: |
    ocr review \
      --from "origin/$BASE_REF" \
      --to "origin/$HEAD_REF" \
      --format sarif --audience agent > results.sarif

- uses: github/codeql-action/upload-sarif@v3
  with:
    sarif_file: results.sarif
```

SARIF — машиночитаемый формат, поэтому OCR подавляет строки прогресса в
stdout, и в `results.sarif` попадает только отчёт. `--preview` не
поддерживает `--format sarif` — для получения отчёта запустите полное
review (или `ocr scan`).

### Устранение неполадок {#github-actions-troubleshooting}

| Симптом | Причина / исправление |
|---|---|
| `Cannot find merge-base` | На этапе checkout использовалось неглубокое клонирование, но для ревью диапазона нужна полная история. Исходный workflow задаёт `fetch-depth: 0` для `actions/checkout`; сохраните эту настройку при редактировании файла. |
| `Failed to parse OCR output` | `OCR_LLM_URL` или `OCR_LLM_AUTH_TOKEN` отсутствует либо задан неверно. Повторно проверьте значения в *Settings → Secrets and variables → Actions*. |
| Комментарии ревью попадают не на те строки | Обычно это означает, что diff изменился между началом ревью и публикацией комментариев. В этом случае скрипт публикации возвращается к обычному комментарию задачи, дополнительных действий не требуется. |

> **Примечание.** Переменная окружения `OCR_DEBUG` **пока не реализована** в
> OCR, поэтому `OCR_DEBUG: "1"` ни на что не влияет. Она описана здесь на
> случай будущей реализации. Чтобы увидеть исходный отчёт и stderr, скачайте артефакт запуска или выполните `ocr review` локально.

## GitLab CI {#gitlab-ci}

Исходный конвейер находится в
[`examples/gitlab_ci/.gitlab-ci.yml`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/.gitlab-ci.yml).

### Что он делает {#gitlab-ci-what-it-does}

- Запускается по событиям `merge_requests` (все события MR: создание,
  обновление, повторное открытие).
- Работает в образе `node:24.22.1-trixie`, устанавливает OCR, настраивает его с помощью
  `ocr config set`, затем запускает основную команду в режиме diff MR.
- Разбирает объект JSON встроенным скриптом Python и публикует каждое замечание
  как GitLab Discussion (встроенное в diff), используя эндпоинт `versions` MR
  для вычисления правильных `base_sha` / `start_sha` / `head_sha` и точного
  позиционирования. Для комментариев, которые невозможно опубликовать внутри
  diff, возвращается к обычным заметкам MR, а в конце публикует итоговую заметку.

### Установка {#gitlab-ci-install}

Поместите конвейер в корень репозитория:

```bash
curl -o .gitlab-ci.yml \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/examples/gitlab_ci/.gitlab-ci.yml
```

Если у вас уже есть `.gitlab-ci.yml` и вы хотите его сохранить, добавьте рецепт
по другому пути и подключите его через `include:`:

```yaml
include:
  - local: 'ci/ocr-review.gitlab-ci.yml'
```

### Необходимые переменные CI/CD {#required-ci-cd-variables}

Задайте их в разделе **Settings → CI/CD → Variables**:

| Переменная | Обязательно | Маскирование | Описание |
|---|---|---|---|
| `OCR_LLM_URL` | Да | Нет | URL эндпоинта LLM API. |
| `OCR_LLM_AUTH_TOKEN` | Да | Да | Токен аутентификации API. Эта переменная CI передаётся в `ocr config set llm.auth_token`. (Прямая переменная окружения OCR называется `OCR_LLM_TOKEN`, а не `OCR_LLM_AUTH_TOKEN`.) |
| `OCR_LLM_MODEL` | Нет | Нет | Имя модели. Значения по умолчанию нет, его нужно задать явно. |
| `GITLAB_API_TOKEN` | Нет | Да | Токен доступа проекта / пользователя / группы с областью `api`. Необязателен: если он отсутствует, в качестве резервного варианта используется встроенный `CI_JOB_TOKEN` (например, для MR из форков). Для надёжности рекомендуется отдельный `GITLAB_API_TOKEN`. |

> GitLab отклоняет переменные короче 8 символов, поэтому в конвейере
> `llm.use_anthropic` жёстко задан как `false`. Для моделей Anthropic Claude
> измените скрипт напрямую.

> При запуске конвейер также выполняет
> `ocr config set llm.extra_body '{"thinking": {"type": "disabled"}}'`,
> отключая запросы режима мышления для совместимости с провайдерами LLM,
> которые не поддерживают это поле. Удалите строку, если вашему провайдеру
> требуется включённый режим мышления.

> **Быстрый совет по имени бота.** Для Project Access Token и Group Access
> Token рядом с обсуждениями MR отображается **имя** токена. Назовите токен
> `OpenCodeReview Bot`, чтобы быстро оформить ревьюера под брендом без
> дополнительной настройки. Это удобно, если вам не нужна более долговечная
> конфигурация сервисной учётной записи, описанная в разделе
> [Публикация от имени сервисной учётной записи](#post-under-a-service-account-identity).

### Настройка {#gitlab-ci-customization}

Все следующие изменения вносятся в только что скопированный `.gitlab-ci.yml`.

#### Фоновый контекст {#gitlab-ci-background-context}

Передайте заголовок MR в `--background`. Это особенно полезно, если заголовки
следуют семантическому соглашению вроде `feat(auth): add OAuth2 support`:

```yaml
script:
  - |
    ocr review \
      --background "$CI_MERGE_REQUEST_TITLE" \
      --from "origin/$CI_MERGE_REQUEST_TARGET_BRANCH_NAME" \
      --to "${CI_COMMIT_SHA}" \
      --format json --audience agent
```

#### Пользовательские правила и параллелизм {#custom-rules-and-concurrency}

Используйте те же флаги, что и в рецепте GitHub Actions: `--rule` для файла
правил проекта и `--concurrency` для ограничения числа параллельных субагентов
(по умолчанию 8, по одному на подзадачу):

```yaml
script:
  - |
    ocr review --rule ./my-rules.json --concurrency 5 \
      --from "origin/$CI_MERGE_REQUEST_TARGET_BRANCH_NAME" \
      --to "${CI_COMMIT_SHA}"
```

Схема правил описана в разделе [Правила ревью](../../review-rules/).

#### Закрепление версии OCR {#gitlab-ci-pin-the-ocr-version}

```yaml
script:
  - npm install -g @alibaba-group/open-code-review@1.0.0
```

#### Как избежать повторного ревью при каждой отправке {#avoid-re-reviewing-on-every-push}

`only: [merge_requests]` запускается при **каждом** обновлении MR, что может
потратить много токенов LLM на долгоживущие MR. В GitLab нет встроенного
события «только при создании», поэтому рекомендуется обнаруживать существующие
заметки OCR перед запуском ревью и завершаться, если они найдены. Замените
вызов `ocr review` обёрткой Python:

```python
import json, os, sys, urllib.request

GITLAB_URL = os.environ.get("CI_SERVER_URL", "https://gitlab.com")
PROJECT_ID = os.environ["CI_PROJECT_ID"]
MR_IID     = os.environ["CI_MERGE_REQUEST_IID"]
API_TOKEN  = os.environ["GITLAB_API_TOKEN"]

url = (
    f"{GITLAB_URL}/api/v4/projects/{PROJECT_ID}"
    f"/merge_requests/{MR_IID}/notes?per_page=100"
)
req = urllib.request.Request(url, headers={"PRIVATE-TOKEN": API_TOKEN})
with urllib.request.urlopen(req) as resp:
    notes = json.loads(resp.read().decode())

if any("OpenCodeReview" in n.get("body", "") for n in notes):
    print("OCR already reviewed this MR. Skipping to save tokens.")
    sys.exit(0)

# ...otherwise call `ocr review ...` as usual, write the JSON, then run post_review.py.
# Exit with the review's non-zero status, or the poster's status when it passed.
```

Запускайте `post_review.py` из обёртки, после ревью, и удалите из шаблона
отдельный этап публикации. Пропущенный запуск не записывает результат, а
`post_review.py` завершается с ненулевым кодом, если результата нет, поэтому
отдельный этап публикации будет приводить к сбою задачи при каждой отправке в
MR, который уже прошёл ревью.
Обёртка должна возвращать ненулевой код ревью, а при успешном ревью — код публикации, чтобы успешная отправка частичного результата не скрывала сбой OCR.
При пропуске ревью dotenv-отчёт не создаётся; последующие задачи не должны предполагать, что переменные `OCR_COMMENTS_*` или `OCR_SUMMARY_URL` установлены.

Чтобы принудительно выполнить повторное ревью, удалите предыдущие заметки OCR
из MR. При следующем запуске конвейер не найдёт заметок OCR и продолжит работу.

#### Локальный GitLab {#self-hosted-gitlab}

Изменения кода не требуются. Скрипт публикации читает `CI_SERVER_URL` (GitLab
автоматически задаёт его на каждом runner), поэтому без дополнительной
настройки обращается к вашему экземпляру. Убедитесь, что `GITLAB_API_TOKEN`
выпущен вашим локальным экземпляром, а не `gitlab.com`.

#### Публикация от имени сервисной учётной записи {#post-under-a-service-account-identity}

По умолчанию обсуждения ревью публикуются от имени пользователя, которому
принадлежит `GITLAB_API_TOKEN`. Замените его сервисной учётной записью проекта,
чтобы использовать брендированное имя бота вроде `OpenCodeReview Bot`.

1. **Создайте сервисную учётную запись** в разделе
   *Project → Settings → Service Accounts → New service account*. Выбранное имя
   (например, `OpenCodeReview Bot`) будет отображаться рядом с обсуждениями MR.

2. **Пригласите её в проект** в разделе *Settings → Members → Invite member*.
   Найдите имя сервисной учётной записи и назначьте роль `Developer` или
   `Maintainer`: обе имеют права, необходимые для публикации обсуждений.

3. **Выпустите токен доступа** в разделе
   *Settings → Service Accounts → (нужная учётная запись) → Add new token*. Требуемая
   область: `api`. Немедленно скопируйте токен: GitLab показывает его только
   один раз.

4. **Замените значение токена** в разделе *Settings → CI/CD → Variables*:
   замените текущее значение `GITLAB_API_TOKEN` токеном сервисной учётной записи
   (имя переменной оставьте прежним).

Теперь обсуждения будут публиковаться от имени сервисной учётной записи, а не
пользователя, который изначально создал токен.

### Устранение неполадок {#gitlab-ci-troubleshooting}

| Симптом | Причина / исправление |
|---|---|
| `Cannot find merge-base` | Runner использовал неглубокое клонирование. Исходный конвейер задаёт `GIT_DEPTH: 0`, чтобы принудительно получить полную копию; сохраните эту настройку при редактировании файла. |
| `API error 403` при публикации | У `GITLAB_API_TOKEN` нет области `api`, токен не принадлежит участнику проекта или, для локального GitLab, выпущен другим экземпляром. Перевыпустите токен с областью `api` и снова добавьте его в *Settings → CI/CD → Variables*. |
| `Failed to parse OCR output` | Неверно задан `OCR_LLM_URL` или `OCR_LLM_AUTH_TOKEN`. Повторно проверьте значения в *Settings → CI/CD → Variables*. |
| Встроенные комментарии попадают не на те строки | GitLab требует точного совпадения SHA для встроенных обсуждений; скрипт публикации получает метаданные `versions`, чтобы использовать правильные `base_sha` / `start_sha` / `head_sha`. Если замечание всё равно не удаётся привязать, оно публикуется как обычная заметка MR. |

Конвейер записывает исходный JSON ревью в `/tmp/ocr-result.json`, а stderr — в
`/tmp/ocr-stderr.log`. Выведите их на отладочном этапе, чтобы проверить ответ
OCR:

```yaml
script:
  - cat /tmp/ocr-result.json
  - cat /tmp/ocr-stderr.log
```

## См. также {#see-also}

- [Справочник CLI](/docs/cli-reference#json) — формат вывода JSON, используемый обоими конвейерами; полезен при написании собственного скрипта CI с нуля.
- [Конфигурация](../../configuration/) — все переменные окружения и ключи конфигурации, поддерживаемые OCR.
