<div align="center">
  <a href="https://open-codereview.ai">
    <img src="../../imgs/logo-core.svg" alt="OpenCodeReview logo" width="180" />
  </a>
  <h1>OpenCodeReview</h1>
</div>

<p align="center">
  <a href="https://trendshift.io/repositories/41087?utm_source=repository-badge&amp;utm_medium=badge&amp;utm_campaign=badge-repository-41087" target="_blank" rel="noopener noreferrer">
    <img src="https://trendshift.io/api/badge/repositories/41087" alt="alibaba%2Fopen-code-review | Trendshift" style="width: 280px; height: 60px;" width="280" height="60" />
  </a>
</p>
<p align="center">
  <a href="https://trendshift.io/repositories/41087" target="_blank">
    <img src="https://trendshift.io/api/badge/trendshift/repositories/41087/weekly" alt="alibaba%2Fopen-code-review | Trendshift" style="width: 280px; height: 60px;" width="280" height="60" />
  </a>
  <a href="https://trendshift.io/repositories/41087" target="_blank">
    <img src="https://trendshift.io/api/badge/trendshift/repositories/41087/monthly?language=Go" alt="alibaba%2Fopen-code-review | Trendshift" style="width: 280px; height: 60px;" width="280" height="60" />
  </a>
</p>
<p align="center">
  <a href="https://www.npmjs.com/package/@alibaba-group/open-code-review"><img alt="npm" src="https://img.shields.io/npm/v/@alibaba-group/open-code-review?style=flat-square" /></a>
  <a href="https://github.com/alibaba/open-code-review/actions/workflows/release.yml"><img alt="Build status" src="https://img.shields.io/github/actions/workflow/status/alibaba/open-code-review/release.yml?style=flat-square" /></a>
  <a href="https://app.codecov.io/gh/alibaba/open-code-review"><img alt="Go test coverage" src="https://img.shields.io/codecov/c/github/alibaba/open-code-review/main?style=flat-square" /></a>
  <a href="https://github.com/alibaba/open-code-review/blob/main/LICENSE"><img alt="License" src="https://img.shields.io/github/license/alibaba/open-code-review?style=flat-square" /></a>
  <a href="https://deepwiki.com/alibaba/open-code-review"><img alt="Ask DeepWiki" src="https://img.shields.io/badge/Ask-DeepWiki-blue?style=flat-square" /></a>
  <a href="https://www.bestpractices.dev/projects/13328"><img alt="OpenSSF Best Practices" src="https://img.shields.io/badge/OpenSSF-Gold-D4AF37?style=flat-square" /></a>
</p>
<p align="center">
  <a href="#supported-platforms"><img alt="Windows" src="https://img.shields.io/badge/Windows-supported-blue.svg" /></a>
  <a href="#supported-platforms"><img alt="macOS" src="https://img.shields.io/badge/macOS-supported-blue.svg" /></a>
  <a href="#supported-platforms"><img alt="Linux" src="https://img.shields.io/badge/Linux-supported-blue.svg" /></a>
  <a href="#supported-agents"><img alt="Claude Code" src="https://img.shields.io/badge/Claude_Code-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Codex" src="https://img.shields.io/badge/Codex-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Copilot CLI" src="https://img.shields.io/badge/Copilot_CLI-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Cursor" src="https://img.shields.io/badge/Cursor-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Kimi Code" src="https://img.shields.io/badge/Kimi_Code-supported-blueviolet.svg" /></a>
</p>
<p align="center">
  <a href="../../README.md">English</a> | <a href="README.zh-CN.md">简体中文</a> | <a href="README.ja-JP.md">日本語</a> | <a href="README.ko-KR.md">한국어</a> | Русский | <a href="README.tr-TR.md">Türkçe</a> | <a href="README.fr-FR.md">Français</a> | <a href="README.vi-VN.md">Tiếng Việt</a> | <a href="README.id-ID.md">Bahasa Indonesia</a> | <a href="README.pt-BR.md">Português (Brasil)</a>
</p>

---

## Что такое Open Code Review?

Open Code Review — это CLI-инструмент для код-ревью на основе ИИ. Он появился как внутренний официальный ИИ-ассистент код-ревью Alibaba Group: за последние два года им воспользовались десятки тысяч разработчиков, и он выявил миллионы дефектов в коде. После тщательной проверки в огромных масштабах мы превратили его в open-source-проект для сообщества. Чтобы начать работу, достаточно настроить эндпоинт модели.

Инструмент читает git-диффы, отправляет изменённые файлы настраиваемой LLM через агента с поддержкой вызова инструментов (tool use) и генерирует структурированные ревью-комментарии с точностью до строки. Агент может читать полное содержимое файлов, искать по кодовой базе, заглядывать в другие изменённые файлы за контекстом и выполнять глубокое ревью — а не только давать поверхностные замечания по диффу. Помимо ревью диффов, `ocr scan` позволяет проверять файлы целиком — удобно для аудита незнакомой кодовой базы или каталогов без значимого диффа.

Подробнее на [официальном сайте](https://open-codereview.ai).

![Highlights](../../imgs/highlights-ru.png)

## Бенчмарк

> Мы постоянно совершенствуем Open Code Review, опираясь на результаты инструмента на тестовой выборке и реальные задачи по ревью кода, с которыми работают десятки тысяч разработчиков Alibaba. Мы стремимся сбалансировать качество ревью, расход токенов и время проверки, чтобы инструментом было удобно пользоваться каждый день в больших масштабах.

Для оценки качества ревью кода мы используем [AACR-Bench](https://open-codereview.ai/benchmark). В набор данных входят реальные пул-реквесты из проектов с открытым исходным кодом на разных языках программирования. Он объединяет комментарии к коду, написанные разработчиками и сгенерированные разными моделями ИИ. Комментарии из обоих источников проходят очистку, а разметку дефектов перекрёстно проверяют опытные инженеры.

В AACR-Bench v2.1 мы используем **Claude Sonnet 5.5** в качестве модели-судьи с промптом и параметрами, заданными в AACR-Bench по умолчанию. Подробности оценки для каждой версии см. в [таблице результатов](https://open-codereview.ai/benchmark).

<a href="https://huggingface.co/datasets/Alibaba-Aone/aacr-bench"><img src="https://huggingface.co/favicon.ico" alt="Hugging Face" width="20" height="20" /> Открыть датасет AACR-Bench на Hugging Face</a>.

| Метрика       | Что измеряет                                           | Почему важна                            |
| ------------- | ------------------------------------------------------ | --------------------------------------- |
| **F1**        | Гармоническое среднее precision и recall               | Лучший единый показатель качества ревью |
| **Precision** | Доля найденных проблем, являющихся реальными дефектами | Выше = меньше ложных срабатываний       |
| **Recall**    | Доля реальных дефектов, которые были найдены           | Выше = меньше пропущенных проблем       |
| **Avg Time**  | Время выполнения одного ревью                          | Влияет на задержки в CI-пайплайне       |
| **Avg Token** | Суммарное потребление токенов за ревью                 | Прямо влияет на стоимость API           |

![Benchmark](../../imgs/benchmark-ru.png)

## Почему Open Code Review?

### Проблема агентов общего назначения

Если вы использовали для код-ревью агентов общего назначения, например Claude Code со Skills, вы наверняка сталкивались с такими проблемами:

- **Неполное покрытие** — на крупных ченджсетах агенты склонны «срезать углы»: выборочно проверяют часть файлов и пропускают остальные.
- **Дрейф позиций** — найденные проблемы часто не совпадают с реальным местом в коде: номера строк и ссылки на файлы «уезжают» от цели.
- **Нестабильное качество** — Skills, управляемые естественным языком, трудно отлаживать, и качество ревью заметно колеблется при небольших изменениях промпта.

Первопричина: чисто языковая архитектура не накладывает жёстких ограничений на процесс ревью.

### Ключевая идея: детерминированная инженерия × агент

Ключевая философия Open Code Review — сочетать детерминированную инженерию и агента так, чтобы каждый занимался тем, что у него получается лучше всего.

**Детерминированная инженерия — жёсткие гарантии**

Для тех шагов ревью, где _нельзя ошибаться_, корректность гарантирует инженерная логика, а не языковая модель:

- **Точный отбор файлов** — точно определяет, какие файлы нуждаются в ревью, а какие следует отфильтровать, гарантируя, что ни одно важное изменение не будет упущено.
- **Группировка связанных файлов** — объединяет связанные файлы в одну единицу ревью (например, `message_en.properties` и `message_zh.properties`). Каждая группа обрабатывается отдельным субагентом в изолированном контексте. Подход «разделяй и властвуй» сохраняет стабильность при очень больших изменениях и позволяет выполнять ревью параллельно.
- **Точное сопоставление правил** — подбирает правила ревью с учётом особенностей каждого файла, удерживая внимание модели на задаче и устраняя лишний информационный шум. Сопоставление по шаблонам работает стабильнее и предсказуемее, чем управление правилами только на естественном языке.
- **Внешние модули позиционирования и рефлексии** — независимые модули позиционирования комментариев и рефлексии над комментариями системно повышают точность как расположения, так и содержания замечаний ИИ.

**Агент — динамические решения**

Сильные стороны агента сосредоточены там, где они важнее всего, — в динамических решениях и динамическом доборе контекста:

- **Промпты, заточенные под сценарий** — шаблоны промптов, глубоко оптимизированные под код-ревью: выше качество при меньшем расходе токенов.
- **Специализированный набор инструментов** — создан на основе анализа вызовов инструментов в реальных проектах: частоты вызовов, доли повторных обращений к каждому инструменту и влияния новых инструментов на всю цепочку. Такой набор работает при код-ревью стабильнее и предсказуемее, чем универсальные инструменты агента.

## Как использовать

<a id="supported-platforms"></a>

### Предварительные требования

- **Операционная система:** Windows, macOS или Linux.
- **Git >= 2.41** — Open Code Review использует Git для генерации diff, поиска по коду и операций с репозиторием.

<a id="supported-agents"></a>

### Agent Skills

Навыки работают в Claude Code, Codex, Copilot CLI, Cursor, Google Antigravity, Kimi Code и других агентах с поддержкой Agent Skills и выполнением локальных команд. Для обоих режимов нужны **Git >= 2.41** и **CLI `ocr`**; провайдер модели в OCR требуется только для нативного режима.

#### 1. Установите навыки

Выполните команду в проверяемом проекте и выберите нужные навыки и своего агента в установщике:

```bash
npx skills add alibaba/open-code-review
```

Если `ocr` отсутствует, навыки подскажут агенту установить его с учётом разрешений среды. Можно установить заранее: `npm install -g @alibaba-group/open-code-review`. Для плагинов и ручной установки см. [инструкции по агентам](../../plugins/open-code-review/README.md) или скопируйте нужные папки из [`skills/`](../../skills/) в каталог навыков своего агента.

#### 2. Выберите режим ревью

|                         | Нативный режим                                               | Режим делегирования                                                                        |
| ----------------------- | ------------------------------------------------------------ | ------------------------------------------------------------------------------------------ |
| Навык                   | [`open-code-review`](../../skills/open-code-review/SKILL.md) | [`open-code-review-delegate`](../../skills/open-code-review-delegate/SKILL.md)             |
| Кто проверяет?          | Специализированный агент и конвейер OCR                      | Текущий агент, следующий конвейеру ревью и защитным ограничениям OCR                       |
| Модель и аутентификация | Собственные настройки провайдера OCR                         | Уже настроенные модель и аутентификация хост-агента                                        |
| Когда выбрать           | Есть эндпоинт модели для OCR и нужен полный конвейер ревью   | Нет отдельного API-ключа или хочется использовать существующую подписку и настройки агента |

**Нет отдельного ключа? Начните с делегирования.** Оно не требует настройки провайдера OCR, но аутентификация, лимиты и стоимость хост-агента сохраняются. Подписка на агента не становится автоматически API-учётными данными для нативного режима. При делегировании CLI и навык OCR вместе предоставляют конвейер ревью и защитные ограничения: отбор файлов, разрешение правил, требования к охвату и структурированному отчёту. Хост-агент выполняет анализ, привязку к строкам и отчёт в рамках этого процесса; полный нативный конвейер OCR при этом не запускается.

Для нативного режима один раз выполните `ocr config provider` и `ocr config model`. Требования к аутентификации зависят от провайдера; см. [настройку](https://open-codereview.ai/docs/configuration).

### CLI

#### Установка

```bash
npm install -g @alibaba-group/open-code-review
```

После установки команда `ocr` доступна глобально.

Другие способы установки (скрипт установки, бинарный файл из GitHub Release, сборка из исходников) описаны в [руководстве по установке](https://open-codereview.ai/docs/installation).

#### Быстрый старт

**1. Настройте LLM**

Перед запуском ревью необходимо настроить LLM, если только вы не используете [режим делегирования](https://open-codereview.ai/docs/delegate).

- **Модель вызывает OCR:** `ocr review`, команда `/open-code-review:review` и навык `open-code-review` используют настройки провайдера в OCR, а не авторизацию по подписке Claude Code Team/Pro. Требования к аутентификации зависят от провайдера; см. [руководство по настройке](https://open-codereview.ai/docs/configuration).
- **Модель вызывает хост-агент:** команда `/open-code-review:delegate-review` и навык `open-code-review-delegate` используют модель и способ аутентификации, настроенные в хост-агенте. Отдельная настройка LLM или учётных данных в OCR не требуется. См. [инструкции по установке для Claude Code](../../plugins/open-code-review/README.md#claude-code).

```bash
ocr config provider          # Выбрать встроенного провайдера или добавить пользовательский
ocr config model             # Выбрать модель для активного провайдера
```

![Model providers](../../imgs/providers-ru.jpg)

Интерактивный UI проведёт вас через выбор провайдера, ввод API-ключа и настройку модели, после чего автоматически проверит подключение.

Настройка через CLI, переменные окружения, пользовательские провайдеры и другие расширенные параметры описаны в [руководстве по конфигурации](https://open-codereview.ai/docs/configuration).

**2. Запустите ревью**

```bash
cd your-project

# Режим рабочей копии — ревью всех staged, unstaged и untracked изменений
ocr review

# Текущая ветка — ревью изменений с момента её отделения от main (--to по умолчанию HEAD)
ocr review --from main

# Диапазон веток — просматривает изменения feature-branch с момента её отделения от main (режим merge-base)
ocr review --from main --to feature-branch

# Один коммит
ocr review --commit abc123

# Возобновить прерванное ревью диапазона или одного коммита
ocr session list
ocr review --from main --to feature-branch --resume <session-id>

# Полнофайловое сканирование — ревью целых файлов вместо диффа (история git не нужна)
ocr scan                          # сканировать весь репозиторий
ocr scan --path internal/agent    # сканировать каталог или конкретные файлы
ocr scan --resume <session-id>   # возобновить прерванное полнофайловое сканирование

# Сохранить результаты в файл (рекомендуется для хост-агентов ИИ)
ocr review --format json --output result.json

# Режим делегирования — ИИ-агент сам выполняет ревью
# OCR отвечает за выбор файлов и разрешение правил; настройка LLM не требуется
ocr delegate preview
ocr delegate rule src/main.go src/handler.go
```

`ocr session list` кеширует завершённые сеансы. Не все изменения приводят к сбросу кеша. Если изменить только середину большого файла журнала, сохранив идентификатор файла, его размер, временные метки и содержимое проверяемых участков в начале и конце, в списке может остаться устаревшая сводка. Удалите `.ocr-list-v1.cache` из каталога сеансов репозитория, чтобы при следующем выводе списка кеш был создан заново.

## Документация

Полная документация доступна на **[open-codereview.ai/docs](https://open-codereview.ai/docs)**:

- [Быстрый старт](https://open-codereview.ai/docs/quickstart) — установка и запуск первого ревью
- [Установка](https://open-codereview.ai/docs/installation) — все платформы и менеджеры пакетов
- [Справочник CLI](https://open-codereview.ai/docs/cli-reference) — все команды и флаги
- [Правила ревью](https://open-codereview.ai/docs/review-rules) — кастомизация правил ревью, фильтрация и таргетинг по путям
- [Конфигурация](https://open-codereview.ai/docs/configuration) — ключи конфигурации и переменные окружения
- [MCP-сервер](https://open-codereview.ai/docs/mcp) — расширение агента ревью внешними инструментами
- Интеграции с кодинг-агентами — выберите используемую платформу
  - [Claude Code](../../plugins/open-code-review/README.md#claude-code) — установка плагина со slash-командами для ревью
  - [Codex](../../plugins/open-code-review/README.md#codex) — установка плагина с вызываемыми навыками ревью
  - [Copilot CLI](../../plugins/open-code-review/README.md#copilot-cli) — установка плагина с навыками ревью для нативного режима и режима делегирования
  - [Cursor](../../plugins/open-code-review/README.md#cursor) — установка плагина с переносимыми навыками ревью
  - [Google Antigravity](../../pages/src/content/docs/ru/integrations/agent-skill.md#google-antigravity) — установка плагина для ревью в нативном режиме и режиме делегирования
  - [Kimi Code](../../plugins/open-code-review/README.md#kimi-code) — установка плагина со slash-командами и навыками ревью
  - [MiniMax Code](../../plugins/open-code-review/README.md#minimax-code) — установка навыков ревью в MiniMax Code
  - [OpenCode](../../plugins/open-code-review/opencode/README.md) — установка нативных инструментов ревью и slash-команд
  - [QCA Forward](../../plugins/open-code-review/qca/README.md) — запуск режима делегирования с хост-моделью QCA и готовым к публикации шаблоном
  - [Агенты с поддержкой Skill](https://open-codereview.ai/docs/agent-skill) — установка переносимого навыка агента
- Режимы выполнения ревью — после интеграции выберите, какая LLM выполняет ревью
  - [По умолчанию (под управлением OCR)](https://open-codereview.ai/docs/configuration) — OCR выполняет ревью с помощью настроенной LLM
  - [Режим делегирования](https://open-codereview.ai/docs/delegate) — кодинг-агент выполняет ревью с помощью собственной LLM; API-ключ для OCR не требуется
- [Интеграция с CI/CD](https://open-codereview.ai/docs/cicd) — GitHub Actions, GitLab CI, GitFlic CI, Gerrit и Azure Pipelines
- [Просмотр сессий](https://open-codereview.ai/docs/viewer) — просмотр и воспроизведение сессий ревью в браузере, отметка комментариев как исправленных/игнорируемых и их скрытие
- [Телеметрия](https://open-codereview.ai/docs/telemetry) — интеграция с OpenTelemetry для наблюдаемости
- [FAQ](https://open-codereview.ai/docs/faq) — частые вопросы и устранение неполадок

## Участие в разработке

Этот проект существует благодаря всем, кто вносит свой вклад. В [CONTRIBUTING.ru-RU.md](CONTRIBUTING.ru-RU.md) описаны настройка окружения разработки, рекомендации по коду и порядок отправки пул-реквестов.

<a href="https://github.com/alibaba/open-code-review/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=alibaba/open-code-review" />
</a>

## Лицензия

[Apache-2.0](../../LICENSE) — Copyright 2026 Alibaba
