---
title: Настройка модели
---

Для CLI и нативного навыка настройте модель один раз. При делегировании агенту настройка не нужна. [Режим делегирования](../integrations/delegate/)

## Настройка модели {#configuring-a-model}

```bash
ocr config provider
```

Выберите провайдера, пройдите авторизацию и выберите модель. OCR проверит соединение. Чтобы сменить модель:

```bash
ocr config model
```

## Проверка подключения {#verify-connectivity}

```bash
ocr llm test
```

[FAQ](../faq/) · [Расширенные настройки](../advanced-configuration/)

## Предварительная версия входа через ChatGPT

В предварительной версии добавлен встроенный провайдер `chatgpt` для публичного API Responses. Переменной окружения API-ключа нет. Условия входа, согласия и использования описаны в [руководстве по предварительной версии ChatGPT](../chatgpt-preview/).

## Настройка языка ревью {#configuring-the-review-language}

Чтобы получить комментарии на японском только для одного ревью, не меняя файл конфигурации, оставьте параметр `language` в файле незаданным или пустым:

```bash
OCR_LANGUAGE=Japanese ocr review
```

Если для последующих ревью нужен русский язык, сохраните его в файле конфигурации:

```bash
ocr config set language Russian
```

Непустое значение `language` в файле имеет приоритет над `OCR_LANGUAGE`. Если язык не указан ни там, ни там, комментарии будут на английском.

- GitHub Actions: задайте входной параметр `language: Japanese`.
- GitLab CI, Bitbucket Pipelines, CodeUp CI и GitFlic CI: задайте переменную CI `OCR_LANGUAGE=Japanese`.
- Gerrit: в [примере для Jenkins](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/Jenkinsfile) перед проверкой выполните `ocr config set language Japanese`.

## Встроенные провайдеры {#built-in-providers}

Команда `ocr llm providers` показывает провайдеров, протоколы и базовые URL установленной версии CLI. В таблице также указаны переменные окружения для ключей API.

Если `providers.<name>.api_key` не задан, OCR проверяет соответствующую переменную окружения. Для `chatgpt` используйте `ocr auth login`.

<details>
<summary>Настройки провайдеров и переменные окружения для ключей API</summary>

| Имя                   | Протокол          | Базовый URL                                                          | Переменная окружения для API-ключа    |
| --------------------- | ----------------- | -------------------------------------------------------------------- | ------------------------------------- |
<!-- docs:provider-rows -->

</details>

## Частные шлюзы {#private-gateway}

Укажите корневой адрес API и ID модели своего шлюза. Пример для OpenAI Chat Completions с вызовами инструментов. Замените адрес и модель перед проверкой.

```bash
ocr config set provider gateway
ocr config set custom_providers.gateway.url https://gateway.example.com/v1
ocr config set custom_providers.gateway.protocol openai
ocr config set custom_providers.gateway.model my-model
ocr config set custom_providers.gateway.api_key "$GATEWAY_API_KEY"
ocr llm test
```

[Расширенные настройки](../advanced-configuration/) · [Справочник CLI](../cli-reference/)
