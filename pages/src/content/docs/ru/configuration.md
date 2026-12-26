---
title: Конфигурация
sidebar:
  order: 5
---

По умолчанию файл конфигурации находится в `~/.opencodereview/config.json`. При использовании постоянного тома задайте в `OCR_HOME` абсолютный путь точки монтирования, например `/data/ocr`. Используйте один каталог для `ocr config`, `ocr review` и `ocr viewer`, чтобы просмотрщик мог читать сохранённые сессии. Пользовательский каталог поддерживается в CLI.

Команды CLI, такие как `ocr review`, `ocr scan` и `ocr viewer`, поддерживают `OCR_HOME` для подключённых томов. Помощник для GitHub PR требует, чтобы переменная `OCR_HOME` была не задана или пуста. С другим каталогом `ocr review` проверяет локальные изменения или явно указанные ревизии и не принимает номер PR.

Файл конфигурации можно изменить тремя способами:

- **Интерактивный TUI** — `ocr config provider` / `ocr config model` с пошаговыми меню.
- **Командная строка** — `ocr config set <key> <value>` и `ocr config unset <key>`, удобно для скриптов и CI.
- **Редактирование вручную (не рекомендуется)** — напрямую изменить JSON-файл (при следующей записи через `ocr config set` его форматирование изменится).

## Настройка модели

### Рекомендуемый способ: интерактивная настройка

```bash
ocr config provider
```

Команда позволяет выбрать встроенного или пользовательского провайдера,
ввести API-ключ и выбрать модель, сохраняет всё в файл конфигурации, а затем
один раз запускает `ocr llm test` для проверки эндпоинта. Чтобы позже сменить
модель:

```bash
ocr config model
```

### Неинтерактивная настройка (CI / среды без TUI)

Запишите параметры в тот же файл конфигурации с помощью `ocr config set`:

```bash
ocr config set provider                    anthropic
ocr config set model                       claude-opus-5-5
ocr config set providers.anthropic.api_key sk-ant-xxxxxxxxxx
```

### Встроенные провайдеры

Перечисленные ниже провайдеры поставляются вместе с OCR; для них заранее
заданы базовый URL и протокол. Большинству нужен API-ключ. Если
`providers.<name>.api_key` не задан, OCR использует соответствующую переменную
окружения. Провайдер `chatgpt` вместо этого использует учётные данные ChatGPT,
созданные командой `ocr auth login`.

| Имя                   | Протокол          | Базовый URL                                                          | Переменная окружения для API-ключа    |
| --------------------- | ----------------- | -------------------------------------------------------------------- | ------------------------------------- |
| `anthropic`           | anthropic         | `https://api.anthropic.com`                                          | `ANTHROPIC_API_KEY`                   |
| `bedrock`             | anthropic-bedrock | определяется `aws_region`                                            | — (цепочка учётных данных AWS)        |
| `chatgpt`             | openai-responses  | `https://api.openai.com/v1`                                          | не применяется (Sign in with ChatGPT) |
| `openai`              | openai            | `https://api.openai.com/v1`                                          | `OPENAI_API_KEY`                      |
| `openai-responses`    | openai-responses  | `https://api.openai.com/v1`                                          | `OPENAI_RESPONSES_API_KEY`            |
| `openrouter`          | openai            | `https://openrouter.ai/api/v1`                                       | `OPENROUTER_API_KEY`                  |
| `gemini`              | openai            | `https://generativelanguage.googleapis.com/v1beta/openai`            | `GEMINI_API_KEY`                      |
| `dashscope`           | openai            | `https://dashscope.aliyuncs.com/compatible-mode/v1`                  | `DASHSCOPE_API_KEY`                   |
| `dashscope-tokenplan` | openai            | `https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1` | `DASHSCOPE_TOKENPLAN_KEY`             |
| `qwen-cloud`          | openai            | `https://token-plan.maas.qwencloudapi.com/compatible-mode/v1`        | `QWEN_CLOUD_API_KEY`                  |
| `volcengine`          | openai            | `https://ark.cn-beijing.volces.com/api/v3`                           | `ARK_API_KEY`                         |
| `deepseek`            | openai            | `https://api.deepseek.com`                                           | `DEEPSEEK_API_KEY`                    |
| `tencent-tokenhub`    | openai            | `https://tokenhub.tencentmaas.com/v1`                                | `TENCENT_TOKENHUB_API_KEY`            |
| `hy-tokenplan`        | openai            | `https://tokenhub.tencentmaas.com/plan/v3`                           | `TENCENT_HUNYUAN_TOKENPLAN_KEY`       |
| `iflytek`             | openai            | `https://spark-api-open.xf-yun.com/v1`                               | `SPARK_API_KEY`                       |
| `kimi`                | openai            | `https://api.moonshot.cn/v1`                                         | `MOONSHOT_API_KEY`                    |
| `kimi-global`         | openai            | `https://api.moonshot.ai/v1`                                         | `MOONSHOT_GLOBAL_API_KEY`             |
| `z-ai`                | openai            | `https://open.bigmodel.cn/api/paas/v4`                               | `Z_AI_API_KEY`                        |
| `mimo`                | openai            | `https://api.xiaomimimo.com/v1`                                      | `MIMO_API_KEY`                        |
| `minimax`             | openai            | `https://api.minimax.io/v1`                                          | `MINIMAX_GLOBAL_API_KEY`              |
| `minimax-cn`          | openai            | `https://api.minimaxi.com/v1`                                        | `MINIMAX_API_KEY`                     |
| `baidu-qianfan`       | openai            | `https://qianfan.baidubce.com/v2`                                    | `QIANFAN_API_KEY`                     |
| `siliconflow`         | openai            | `https://api.siliconflow.com/v1`                                     | `SILICONFLOW_GLOBAL_API_KEY`          |
| `siliconflow-cn`      | openai            | `https://api.siliconflow.cn/v1`                                      | `SILICONFLOW_API_KEY`                 |
| `novita`              | openai            | `https://api.novita.ai/openai`                                       | `NOVITA_API_KEY`                      |
| `xai`                 | openai            | `https://api.x.ai/v1`                                                | `XAI_API_KEY`                         |

Для подписки Token Plan в Alibaba Cloud Model Studio (Пекин) выберите `dashscope-tokenplan`,
а для подписки Token Plan в QwenCloud (Сингапур) — `qwen-cloud`.
В обоих списках рекомендаций первым идёт `qwen4-max`. С помощью `--model` по-прежнему можно
выбрать `qwen3.6-flash` в обоих планах, а в `qwen-cloud` — также `qwen3.7-max`.

Для каждого встроенного провайдера в списке выбора есть несколько актуальных
моделей. Для ревью с GPT-6 и вызовом инструментов используйте `openai-responses`.
[Руководство по развёртыванию OpenAI API](https://developers.openai.com/api/docs/guides/deployment-checklist)

Списки моделей встроенных провайдеров служат подсказкой для `ocr config model` и
не ограничивают `--model`. Если модель отсутствует и во встроенном списке, и в
`providers.<name>.models`, OCR выводит предупреждение в stderr; провайдер
проверит модель при отправке запроса. Для пользовательских провайдеров действуют
прежние правила проверки `--model`.

При выборе новой модели для `minimax` и `minimax-cn` первой предлагается
`MiniMax-M4`, затем `MiniMax-M3` и `MiniMax-M3.1-Flash`. OCR по-прежнему принимает сохранённые модели
и явно заданные устаревшие или пользовательские идентификаторы. У шлюзов свои
идентификаторы: наличие модели в прямом API MiniMax не означает её доступность через шлюз.

По умолчанию запрос не содержит `thinking` и `reasoning_effort`, поэтому применяются
[значения по умолчанию API MiniMax](https://platform.minimax.io/docs/api-reference/text-openai-api).
M4 и Flash требуют адаптивного рассуждения; значение effort по умолчанию — `max`.
В `extra_body` можно явно задать `thinking: {"type":"adaptive"}` и `reasoning_effort`
со значением `low`, `medium`, `high`, `xhigh` или `max`. M3 также поддерживает
`thinking: {"type":"disabled"}`. Сохранённый `extra_body` не меняется автоматически:
перед переходом на M4 или Flash удалите настройку, отключающую рассуждение.

## Предварительная версия входа через ChatGPT

В предварительной версии добавлен встроенный провайдер `chatgpt` для публичного API Responses. Переменной окружения API-ключа нет. Условия входа, согласия и использования описаны в [руководстве по предварительной версии ChatGPT](../chatgpt-preview/).

Настройте провайдер и необязательные поля запроса с помощью `ocr config set`. Выберите модель через `ocr llm models` или задайте ее идентификатор явно:

```bash
ocr auth login --provider chatgpt
ocr config set provider chatgpt
ocr config set providers.chatgpt.model <model-slug>
ocr config set providers.chatgpt.extra_body '{"reasoning":{"effort":"low"}}'
ocr llm test
```

Явно заданная модель отправляется, даже если ее нет в списке аккаунта. `extra_body` принимает только `reasoning`, `text` и `prompt_cache_key`; переопределение URL, протокола и учетных данных отклоняется.

### Переопределение Base URL встроенного провайдера

У каждого встроенного провайдера есть предустановленный Base URL
(см. таблицу выше). Чтобы направить встроенный провайдер на другую конечную
точку — например, на собственный шлюз LiteLLM, который редко находится по
предустановленному адресу `http://localhost:4000/v1` — задайте
`providers.<name>.url`:

Предварительная версия `chatgpt` является исключением: публичный адрес фиксирован, переопределение URL отклоняется.

```bash
ocr config set provider                   litellm
ocr config set model                      openai/gpt-5.5
ocr config set providers.litellm.api_key  "$LITELLM_API_KEY"
ocr config set providers.litellm.url      https://gateway.internal:8000/v1
```

Заданный `url` имеет приоритет над предустановленным Base URL. Если
`providers.<name>.url` не задан (или очищен), OCR возвращается к
предустановленному значению по умолчанию — поэтому его нужно задавать только
когда ваша конечная точка отличается.

### AWS Bedrock

По умолчанию `bedrock` использует протокол `anthropic-bedrock` и тот же Messages API, что и `anthropic`, но запросы
подписываются по SigV4 из стандартной цепочки учётных данных AWS вместо
передачи API-ключа, а хост определяется регионом. Задавать `api_key` не нужно,
и он не принимается как замена подписи:

```bash
ocr config set provider                      bedrock
ocr config set model                         us.anthropic.claude-sonnet-5-5
ocr config set providers.bedrock.aws_region  us-west-2
ocr config set providers.bedrock.aws_profile example-profile
```

Если для подключения к OpenAI-совместимому шлюзу вы задаете `providers.bedrock.protocol` значение `openai`, укажите адрес шлюза в `providers.bedrock.url`, а его API-ключ — через `providers.bedrock.api_key` или `providers.bedrock.api_key_cmd`. При выборе другой модели в `ocr config provider` сохраненный API-ключ остается на месте.

| Поле                            | Значение                                                                                                 |
| ------------------------------- | -------------------------------------------------------------------------------------------------------- |
| `providers.bedrock.aws_region`  | Регион, чей хост `bedrock-runtime` обслуживает запрос. По умолчанию — `AWS_REGION` или активный профиль. |
| `providers.bedrock.aws_profile` | Именованный профиль для получения учётных данных. По умолчанию — `AWS_PROFILE` или окружающая цепочка.   |

Оба поля необязательны: если они не заданы, выбор делает стандартная цепочка,
как и для любого другого инструмента AWS. Явная фиксация делает запуск
воспроизводимым без предварительного экспорта `AWS_PROFILE` — это особенно
важно на CI-раннерах с другим значением по умолчанию.

Идентификаторы моделей привязаны к аккаунту **и** к региону, поэтому список,
который поставляется с OCR, — отправная точка, а не закрытый набор: подходящий
для вашего аккаунта ID inference-профиля или ARN прикладного inference-профиля
принимается, даже если его нет в списке. Выполните
`aws bedrock list-inference-profiles --region <region>`, чтобы увидеть, что
доступно в аккаунте; суффикс версии вроде `-v1:0` недопустим для новых семейств.

При использовании протокола по умолчанию `anthropic-bedrock` команда `ocr llm test`
показывает регион и профиль вместо URL. Хост определяется регионом:

```
Source: provider:bedrock
Region: us-east-1
Profile: example-profile
Model:  us.anthropic.claude-sonnet-5-5
✓ Connection test successful
```

Через `llm.protocol` и `OCR_LLM_PROTOCOL` bedrock **недоступен**. Этот блок
описывает один URL и один токен, в нём негде указать регион или профиль, а сами
эти значения bedrock не использует, поэтому такая комбинация отклоняется, а не
принимается и молча игнорируется.

### Сопоставление имён провайдеров {#provider-name-matching}

При чтении, выборе и редактировании полей определяется сохранённый ключ в соответствующем разделе провайдеров:

- Точное совпадение ключа с учётом регистра имеет приоритет. Иначе единственное совпадение без учёта регистра использует сохранённый ключ, сохраняя его написание.
- Если сохранённых совпадений нет, действуют прежние правила создания или отсутствия записи. Первые настройки встроенного провайдера сохраняются под именем из реестра (`openai`); новый пользовательский провайдер сохраняет введённое написание (`My-Gateway`).
- При нескольких совпадениях укажите точное сохранённое написание. Например, если есть старые записи `OpenAI` и `openai`, ввод `OPENAI` сообщает о неоднозначности с отсортированными именами до любой записи или запроса к модели. Для пользовательских провайдеров действует то же правило.

Чтение, выбор и редактирование записи не являются переименованием: OCR никогда не переносит и не объединяет ключи молча, а ID моделей остаются неизменными. Явное создание или переименование пользовательского провайдера отклоняет совпадение с другим провайдером без учёта регистра; встроенные имена зарезервированы для обеих операций.

На вкладке Official в TUI есть одна строка на предустановку, а не на каждый старый сохранённый ключ. Для переключения между старыми встроенными записями, различающимися только регистром, используйте `ocr config set provider <name>` с точным сохранённым написанием.

### Пользовательские провайдеры

Поддерживаются имена вида `mimo-v2.6-flash` и `foo.api_key`. Прежде чем
задавать поля нового имени с точками, создайте и выберите его командой
`ocr config set provider <name>`; она меняет активного провайдера.
Существующие записи можно редактировать без выбора через
`providers.<name>.<field>` или `custom_providers.<name>.<field>`.
В `ocr config set` новое имя не должно начинаться или заканчиваться точкой,
содержать несколько точек подряд, пустые части или пробелы по краям любой части.
Если в старом ключе есть такие пробелы, введите ключ точно в сохранённом виде, включая пробелы.
Имена без точек по-прежнему создаются неявно при настройке полей.

В `ocr config unset custom_providers.<name>` точное совпадение полного сохранённого имени имеет приоритет, в том числе для имён с точками. Если совпадение полного имени без учёта регистра конкурирует с допустимым путём вспомогательного поля уже сохранённого провайдера, операция отклоняется как неоднозначная; одна лишь предустановка без сохранённых настроек не является конкурирующим путём поля. `providers.<name>.<field>` всегда удаляет только поле.

Любое имя провайдера, которого нет в таблице выше, считается
пользовательским. Для него необходимо задать как минимум `url` и `protocol`
(`protocol` может принимать значения `anthropic`, `openai`,
`openai-responses` или `anthropic-bedrock`):

Удалённый OpenAI-совместимый провайдер с поддержкой Chat Completions использует
`protocol openai`. В `url` укажите корневой адрес API из документации сервиса,
обычно с суффиксом `/v1`; при отправке запроса OCR добавляет `/chat/completions`.
В этом примере пользовательское имя указывает на публичную конечную точку Chat
Completions OpenAI:

```bash
ocr config set provider                                      openai-chat-gateway
ocr config set custom_providers.openai-chat-gateway.url      https://api.openai.com/v1
ocr config set custom_providers.openai-chat-gateway.protocol openai
ocr config set custom_providers.openai-chat-gateway.model    gpt-4.1
ocr config set custom_providers.openai-chat-gateway.api_key  "$OPENAI_API_KEY"
```

Для любого другого удалённого OpenAI-совместимого сервиса используйте те же поля:
замените `url` на корневой адрес API из его документации, а `model` — на точный
идентификатор из каталога моделей сервиса. Выбранные модель и конечная точка должны
поддерживать встроенные вызовы инструментов, поскольку OCR передаёт инструменты через
Chat Completions. Пользовательские провайдеры не получают API-ключ из переменной
окружения автоматически, поэтому явно задайте `api_key` (или настройте `api_key_cmd`).
Выбор провайдера командой `ocr config set provider <name>` меняет активного провайдера и
конфигурацию провайдера, которую использует OCR.

Используйте `openai-responses`, если провайдеру или модели требуется OpenAI
Responses API (`/v1/responses`):

```bash
ocr config set provider                                               openai-responses-gateway
ocr config set custom_providers.openai-responses-gateway.url          https://api.openai.com/v1
ocr config set custom_providers.openai-responses-gateway.protocol     openai-responses
ocr config set custom_providers.openai-responses-gateway.model        gpt-6.2-sol
ocr config set custom_providers.openai-responses-gateway.api_key      "$OPENAI_API_KEY"
```

Пользовательскому провайдеру на протоколе `anthropic-bedrock` не нужен `url` —
хост определяется регионом, — и он принимает те же поля AWS, что и встроенный.
Так второй регион или профиль получает собственную запись:

```bash
ocr config set provider                                bedrock-eu
ocr config set custom_providers.bedrock-eu.protocol    anthropic-bedrock
ocr config set custom_providers.bedrock-eu.aws_region  eu-west-1
ocr config set custom_providers.bedrock-eu.aws_profile eu-profile
ocr config set custom_providers.bedrock-eu.model       eu.anthropic.claude-sonnet-5-5
```

В качестве `url` можно указать как базовый URL API, так и полный эндпоинт
`/responses` — OCR нормализует оба варианта.

Локальная модель, запущенная через Ollama, — это обычный пользовательский
провайдер, указывающий на локальный OpenAI-совместимый эндпоинт:

```bash
ocr config set provider                          ollama
ocr config set custom_providers.ollama.url       http://127.0.0.1:11434/v1
ocr config set custom_providers.ollama.protocol  openai
ocr config set custom_providers.ollama.model     qwen3:32b
ocr config set custom_providers.ollama.api_key   ollama
```

Ollama игнорирует API-ключ, однако для пользовательских провайдеров требуется
непустое значение `api_key` (для них нет резервного варианта с переменной
окружения), поэтому укажите любое значение-заполнитель. Сама модель должна
поддерживать встроенные вызовы инструментов — перед выбором модели прочитайте
раздел [«Не удалось разобрать вызовы инструментов» (локальные модели / Ollama)](../faq/#no-tool-calls-parsed-local-models-ollama)
в FAQ.

### Тайм-ауты

Тайм-аут задачи и тайм-аут отдельного запроса независимы:

- `ocr review --timeout` и `ocr scan --timeout` задают бюджет времени параллельной
  задачи в **минутах** (по умолчанию **15**; `0` отключает срок выполнения задачи).
  В него входят все вызовы LLM, выполнение инструментов и ожидание повторных
  попыток в этой задаче. Для review бюджет умножается на число раундов проверки,
  заданное уровнем effort.
- Тайм-аут отдельного HTTP-запроса задаётся в **секундах** (по умолчанию **300**).
  Увеличение `--timeout` его не меняет, а отключение срока выполнения задачи
  не отключает тайм-ауты запросов. Если оставшийся бюджет задачи меньше,
  действует именно он.

Для каждого HTTP-запроса к LLM действует тайм-аут, по умолчанию **300 секунд**.
Медленным локальным моделям (или большим файлам) может потребоваться больше
времени. Доступны три настройки с возрастающей областью действия:

- `providers.<name>.timeout_sec` / `custom_providers.<name>.timeout_sec`
  — для отдельного провайдера, в секундах.
- `llm.timeout_sec` — для устаревшего раздела `llm`, в секундах.
- Переменная окружения `OCR_LLM_TIMEOUT` — целое число секунд; переопределяет
  значение из файла конфигурации для всех вариантов разрешения настроек.

Оба ключа `timeout_sec` можно задать командой `ocr config set`:

```json
{
  "custom_providers": {
    "ollama": {
      "url": "http://127.0.0.1:11434/v1",
      "protocol": "openai",
      "timeout_sec": 900
    }
  }
}
```

Например, `OCR_LLM_TIMEOUT=900 ocr review --timeout 30` позволяет отдельному
запросу выполняться до 15 минут в пределах бюджета задачи. Если не заданы
эта переменная окружения или `timeout_sec`, запросы по-прежнему завершаются
по тайм-ауту через 5 минут даже с `--timeout 30`.

Истечение срока отдельного запроса завершает вызов без автоматической повторной
отправки, в том числе при чтении тела ответа или потока. Для стабильно медленных
запросов следует увеличить тайм-аут запроса, а не повторять его с тем же лимитом.
Существующая политика повторов SDK не меняется: ошибки соединения и HTTP,
допускающие повтор, обрабатываются с задержками и с учётом подсказок провайдера
`Retry-After`, максимум 5 повторных попыток. Срок каждой попытки SDK также
ограничивает ожидание перед повтором. Отмена или истечение срока задачи
останавливает как запросы, так и ожидание повторных попыток.

Диагностика различает `LLM request timeout` (проверьте `OCR_LLM_TIMEOUT` или
`timeout_sec` провайдера) и `caller deadline exceeded`: последнее означает,
что истёк срок контекста вызывающей операции. Если истёк срок задачи review/scan,
проверьте `--timeout`; у других операций, таких как фоновое сжатие памяти
и `ocr llm test`, есть собственные сроки.

### Получение API-ключа из команды

Вместо того чтобы хранить ключ в файле конфигурации, параметр `api_key_cmd`
получает его во время выполнения из менеджера секретов (1Password, `pass`,
`gopass`, …). Ключом становится однострочный вывод команды в stdout с
отброшенными пробелами по краям. Тот же параметр доступен и для устаревшего
раздела `llm` — под именем `auth_token_cmd`.

```bash
ocr config set providers.anthropic.api_key_cmd "op read op://dev/anthropic/api-key"
```

Точно так же работает связка ключей вашей ОС — через команду, которая уже
входит в её состав, поэтому ключ хранится в Keychain или Secret Service, а не
в `config.json`:

```bash
# macOS Keychain
ocr config set providers.anthropic.api_key_cmd \
  "security find-generic-password -s ocr-anthropic -w"

# Linux (Secret Service: GNOME Keyring, KWallet, …)
ocr config set providers.anthropic.api_key_cmd \
  "secret-tool lookup service ocr-anthropic"
```

Приоритет: заданный `api_key` всегда имеет приоритет над командой (если заданы
оба, команда игнорируется и выводится предупреждение); иначе выполняется
`api_key_cmd`; и только если не задано ни то, ни другое, OCR возвращается к
переменной окружения провайдера.

Команда выполняется один раз за запуск `ocr` и должна завершиться успешно:
ненулевой код возврата, пустой вывод, многострочный вывод или вывод объёмом
больше 64 КиБ считаются ошибкой и прерывают работу (OCR никогда не переключается
на резервный вариант молча). Команда должна уложиться в 60 секунд, включая
время, которое вы тратите на ответ на запрос. Команда наследует stdin и stderr
вашего терминала, поэтому интерактивные запросы (pinentry, Touch ID) и
отображаются, и допускают ответ. Если команда оставляет после себя фоновую
службу, удерживающую её канал stdout (`gpg-agent`, запускаемая при первом
использовании служба `op`), учётные данные всё равно будут получены, но каждый
запуск `ocr` дополнительно ждёт 5 секунд, пока этот канал не закроется, —
перенаправьте вывод службы (`>/dev/null 2>&1`), чтобы избавиться от ожидания.

В Windows команда выполняется через `cmd.exe`, а не через `sh`, поэтому
команда, написанная для одной из этих оболочек, как правило, не переносится в
другую: `%VAR%` и `^` — метасимволы `cmd.exe`, а раскрытие `$VAR` и
экранирование через `\` там не действуют. Аргументы в кавычках передаются без
изменений, поэтому `op read "op://Private/My Vault/api-key"` работает как
написано.

Поскольку это значение выполняется как команда оболочки, `config.json`
считается доверенным вводом — он должен принадлежать вам и быть недоступен для
записи другим пользователям (OCR записывает его с правами `0600`).

### Дополнительные HTTP-коды для повторных попыток

Некоторые LLM-провайдеры используют нестандартные HTTP-коды 4xx для временных
ошибок — например, возвращают `403` или `400` при ограничении частоты запросов.
Параметр `retry_codes` позволяет OCR повторять такие запросы с помощью
существующего механизма повторных попыток SDK.

`retry_codes` — массив целых чисел. Параметр можно задать как
`llm.retry_codes` или `custom_providers.<name>.retry_codes`. При использовании
`ocr config set` передавайте коды через запятую:

```bash
ocr config set llm.retry_codes 403,400
ocr config set custom_providers.my-gateway.retry_codes 403,400
```

Допускаются только HTTP-коды 4xx. SDK уже автоматически повторяет запросы при
ответах с кодами `408`, `409` и `429`, поэтому при чтении файла конфигурации
OCR игнорирует эти избыточные коды. Если задать их через `ocr config set`, OCR также выводит
предупреждение и не сохраняет их в конфигурации. При ответах 5xx SDK уже
выполняет повторные попытки по умолчанию, поэтому такие коды нельзя добавлять
в `retry_codes`.

### Количество повторных попыток

`max_retries` ограничивает число повторов после первого запроса для каждого
вызова SDK, а не для всей проверки. Укажите целое число от `0` до `10`
(по умолчанию `5`). Значение `0` отключает повторы, а `1` разрешает один
повтор — всего не более двух попыток. Ограничение действует и для кодов
из `retry_codes`. Запросы к Responses через подписку ChatGPT не повторяются
независимо от этой настройки.

Лимит можно задать для прежнего LLM-эндпоинта, встроенного или уже настроенного
пользовательского провайдера:

```bash
ocr config set llm.max_retries 1
ocr config set providers.openai.max_retries 1
ocr config set custom_providers.my-gateway.max_retries 1
```

Чтобы снова использовать лимит повторов по умолчанию в OCR, удалите сохранённое
поле, а не задавайте фиксированное значение `5`. Остальные настройки, включая
выбранную модель, сохранятся. Для встроенных и пользовательских провайдеров
используйте префикс `providers`, чтобы случайно не удалить всю запись, если
в имени провайдера есть точки.

```bash
ocr config unset llm.max_retries
ocr config unset providers.openai.max_retries
ocr config unset providers.my-gateway.max_retries
```

Так же можно удалить `timeout_sec`, `retry_codes`, `extra_body` и `extra_headers`.
Если значение поля — объект или список, удаляется всё поле, а не отдельный элемент.

### Лимит запроса

`max_tokens` — это предел **промпта** (входных токенов) для одной подзадачи
(один файл или набор связанных файлов). Встроенные шаблоны по умолчанию дают
200 000 токенов для `ocr review` и 58 888 для `ocr scan`. Если контекстное окно вашей
модели отличается, сохраните `max_tokens`:

```bash
ocr config set max_tokens 400000
```

Эта настройка применяется как к `ocr review`, так и к `ocr scan`. Используйте
`--max-tokens` для разового переопределения без изменения сохранённой
конфигурации:

```bash
ocr review --max-tokens 400000
ocr scan --max-tokens 120000
```

Флаг для конкретного запуска имеет приоритет над `max_tokens`; если не задано
ни то, ни другое, OCR использует встроенное значение по умолчанию из шаблона
задачи. Этот лимит действует только на **промпт**: предел вывода модели задаётся
отдельным параметром `MAX_COMPLETION_TOKENS` (по умолчанию `16384`), поэтому
увеличение `max_tokens` не расширяет бюджет вывода. Он также не зависит от
`--max-tokens-budget`, который ограничивает общее использование токенов за
запуск. Чтобы восстановить встроенное значение по умолчанию, используйте
`ocr config unset max_tokens`.

### Предустановка усилий ревью (effort)

Параметр `effort` определяет, сколько раундов основного цикла выполняется для
каждой подзадачи: `low` — 1 раунд, `medium` — 2 раунда (по умолчанию),
`high` — 3 раунда. Больше раундов — выше полнота находок, но больше времени и
токенов.

```bash
ocr config set effort high     # сохранить в конфигурации
ocr review --effort low        # только для этого запуска
ocr config unset effort        # вернуться к значению medium
```

Приоритет: флаг `--effort` > сохранённое значение `effort` > значение по
умолчанию `medium`.

### Проверка подключения

```bash
ocr llm test
```

### Использование существующих переменных окружения

Если у вас уже настроены переменные Claude Code `ANTHROPIC_*` или собственные
переменные OCR `OCR_LLM_*`, OCR обнаружит их автоматически — файл конфигурации
не нужен.

### Использование CC-Switch

Если вы используете [CC-Switch](https://github.com/farion1231/cc-switch) с
включённой [службой маршрутизации](https://www.ccswitch.io/en/docs?section=proxy&item=service),
укажите локальный прокси в качестве `url` провайдера — дополнительная настройка
не требуется:

```bash
# Claude (Anthropic-compatible)
ocr config set providers.anthropic.url http://127.0.0.1:15721

# Codex / OpenAI-compatible — set that provider's url key instead
ocr config set providers.<name>.url http://127.0.0.1:15721/v1
```

В `api_key` можно указать любое значение. `extra_body` (как и другие поля
конкретного провайдера) продолжает применяться обычным образом.

### Отправка полей, специфичных для поставщика

Некоторым провайдерам требуются нестандартные поля запроса (например,
`thinking` в стиле Bedrock). Используйте `extra_body` (его содержимое
добавляется к каждому запросу), чтобы отправлять их без изменения исходного
кода:

```bash
ocr config set providers.anthropic.extra_body '{"thinking":{"type":"disabled"}}'
```

### Аффинити сессии для кеширования промптов

OCR выводит ключ аффинити кеша промптов для каждого диалога с LLM,
ограниченный областью сессии ревью и задачи внутри неё
(`<ID сессии>-<тип задачи>-<хеш области>`). Кеши промптов сопоставляются
по префиксам, поэтому ключи на уровне диалога удерживают каждый растущий
диалог (например, цикл инструментов при ревью одного файла) на одном и том
же узле кеша, вместо того чтобы стягивать весь запуск к одному «горячему»
ключу; префикс с ID сессии позволяет сопоставлять журналы кеша на стороне
поставщика с записями `ocr session`.

Чтобы включить это, вставьте шаблонную переменную `{ocr_session_key}`
в значения `extra_headers` или `extra_body` там, где её ожидает ваш
поставщик — OCR подставляет ключ диалога в каждый запрос, а без такой
настройки не отправляет ничего:

```bash
# Через поле в теле запроса в стиле OpenAI (например, prompt_cache_key)
ocr config set providers.openai.extra_body '{"prompt_cache_key": "{ocr_session_key}"}'

# Через HTTP-заголовок (например, x-session-affinity)
ocr config set custom_providers.my-gateway.extra_headers "x-session-affinity={ocr_session_key}"
```

## Настройка языка ревью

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
- GitLab CI, Bitbucket Pipelines, CodeUp CI и GitFlic CI: задайте переменную CI `OCR_LANGUAGE=Japanese`. Для совместимости со старыми версиями CLI пример для GitLab также записывает её значение в файл конфигурации.
- Gerrit: в примере закреплена версия OCR `1.14.0`, которая не читает `OCR_LANGUAGE`. Выполните `ocr config set language Japanese` перед ревью.

## См. также

- [Быстрый старт](../quickstart/) — минимальная настройка и первое ревью.
- [Справочник CLI](../cli-reference/) — все флаги, принимаемые командой ревью.
