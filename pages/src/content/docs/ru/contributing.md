---
title: Участие в проекте
---

Начните с небольшой правки, проверьте её локально и откройте PR в `main`. Полные правила проекта приведены в [CONTRIBUTING.md](https://github.com/alibaba/open-code-review/blob/main/docs/i18n/CONTRIBUTING.ru-RU.md).

## Как помочь {#ways-to-contribute}

| Задача | С чего начать |
|---|---|
| Сообщить об ошибке и описать шаги воспроизведения | [Issues](https://github.com/alibaba/open-code-review/issues/new/choose) |
| Обсудить идею до начала разработки | [Discussions](https://github.com/alibaba/open-code-review/discussions/categories/ideas) |
| Найти первую задачу | [good first issue](https://github.com/alibaba/open-code-review/labels/good%20first%20issue) |
| Изучить ход проверки | [Архитектура](../architecture/) · [Встроенные инструменты](../tools/) |
| Добавить шаблон встроенного правила | [system_rules.json](https://github.com/alibaba/open-code-review/blob/main/internal/config/rules/system_rules.json) · [rule_docs](https://github.com/alibaba/open-code-review/tree/main/internal/config/rules/rule_docs) |
| Реализовать встроенный инструмент | [tools.json](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json) · [Go](https://github.com/alibaba/open-code-review/tree/main/internal/tool) · [Шаблоны задач](https://github.com/alibaba/open-code-review/tree/main/internal/config/template) |

## Локальная разработка {#local-development}

Установите [Go 1.26.10 или новее](https://go.dev/dl/), Git и Make. [Создайте форк](https://github.com/alibaba/open-code-review/fork) и замените `YOUR_USERNAME` своим именем на GitHub.

```bash
git clone https://github.com/YOUR_USERNAME/open-code-review.git
cd open-code-review
git remote add upstream https://github.com/alibaba/open-code-review.git
git switch -c docs/clarify-setup
make build
./dist/opencodereview review --commit HEAD --preview
```

Предпросмотр покажет, какие файлы последнего коммита попадут в проверку, без вызова модели. В Windows используйте `dist\opencodereview.exe`.

| Команда | Назначение |
|---|---|
| `make build` | Собрать CLI в `dist/` |
| `make check` | Форматирование и статические проверки |
| `make test` | Запустить тесты Go с детектором гонок |
| `make coverage` | Проверить порог покрытия 90% |

Для работы с сайтом выполните `npm install` и `npm run dev` в `pages/`. Плагины VS Code и IntelliJ IDEA находятся в `extensions/`.

## Работа с документацией {#writing-guides}

- Начните с задачи читателя, рабочего примера и ожидаемого результата.
- Описывайте текущее поведение OCR. Несовместимые изменения и инструкции по переходу оставляйте в примечаниях к выпуску. Упоминайте их в руководстве, только если они влияют на текущую работу или сохранность данных.
- Обновите все переводы в `pages/src/content/docs/` и ссылки на изменённые страницы. Проверьте ссылки командой `npm test` в `pages/`.

## Разработка с помощью ИИ {#ai-assisted-development}

- **В исходном описании задачи или PR укажите использование ИИ**, перечислив инструменты и модели. Не указывайте ИИ в числе авторов коммита.
- Разберитесь в каждой строке. До запроса ревью сами проверьте весь код и текст. Не поручайте ИИ повторные циклы исправлений.
- Отвечайте на вопросы сопровождающих самостоятельно. ИИ разрешено использовать только для перевода или правки формулировок.

Если вы не можете выполнить эти требования, закройте задачу или PR.

## Отправка PR {#pull-request}

1. Крупные изменения сначала обсудите в задаче. Один PR — одна цель. При изменении поведения обновите тесты и документацию.
2. Используйте LF. Добавьте заголовки SPDX в новые файлы командой `make license-add`, затем выполните `make check`, `make test` и `make build`.
3. Используйте краткий формат Conventional Commits для коммитов и заголовка PR, например `docs(cli): clarify setup`. Не добавляйте указания пропустить CI.
4. Отправьте ветку в свой форк, заполните шаблон PR и проверьте CI. В первом PR перейдите по ссылке от бота и подпишите Alibaba Open Source CLA.
