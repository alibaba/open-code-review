---
title: Установка
---

Git 2.41+ · macOS / Linux / Windows

## npm (рекомендуется)

```bash
npm install -g @alibaba-group/open-code-review
```

Закрепить конкретную версию:

```bash
npm install -g @alibaba-group/open-code-review@<version>
```

## Homebrew (macOS / Linux)

```bash
brew install open-code-review
```

## Скрипт установки (curl | sh)

macOS / Linux (amd64, arm64)

```bash
curl -fsSL https://open-codereview.ai/install.sh | sh
```

В Windows с PowerShell 5.1 или новее запустите PowerShell-установщик:

```powershell
irm https://open-codereview.ai/install.ps1 | iex
```

Установщик учитывает те же переменные `OCR_INSTALL_DIR`, `OCR_VERSION` и
`OCR_GITHUB_MIRROR` (через `$env:OCR_INSTALL_DIR` /
`$env:OCR_VERSION` / `$env:OCR_GITHUB_MIRROR`). По умолчанию файлы
устанавливаются в `%LOCALAPPDATA%\Programs\ocr`.

<details>
<summary>Использование зеркала GitHub</summary>

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `OCR_INSTALL_DIR` | `/usr/local/bin` | Куда положить бинарник `ocr`. |
| `OCR_VERSION` | последний релиз | Закрепить конкретный тег релиза (например `v1.2.3`). |
| `OCR_GITHUB_MIRROR` | не задана | Скачивать бинарник релиза и его контрольную сумму через зеркало GitHub (например `gh-proxy.com`). |

В некоторых регионах доступ к GitHub может быть медленным. Задайте `OCR_GITHUB_MIRROR` как домен зеркала, чтобы загружать бинарник релиза и его контрольную сумму через него:

```bash
export OCR_GITHUB_MIRROR='YOUR_MIRROR_DOMAIN'
```

Значение должно быть «голым» доменом — без схемы `https://` и без завершающего слэша (`gh-proxy.com`, а не `https://gh-proxy.com/`). Оно используется как зеркало с *префиксом пути*: бинарник загружается с
`https://<зеркало>/github.com/alibaba/open-code-review/releases/download/<версия>/…`.
Зеркала с подменой домена (например, переписывающие `github.com` на `hub.example.org`) не подходят под эту форму — используйте зеркало с префиксом пути.

Зеркало покрывает и бинарник релиза, и его контрольную сумму `sha256sum.txt`. Разрешение версии (когда `OCR_VERSION` не задана) по-прежнему обращается к GitHub API напрямую, а не к зеркалу. Чтобы полностью пропустить разрешение версии, закрепите версию:

```bash
export OCR_VERSION='v1.2.3'
```

> **Примечание по безопасности:** Зеркало — это сторонний сервис, поэтому при заданной `OCR_GITHUB_MIRROR` и бинарник, и его `sha256sum.txt` загружаются с зеркала. Это значит, что вредоносное зеркало может отдать подменённый бинарник вместе с подходящей контрольной суммой; в режиме зеркала гарантия целостности не действует. Если зеркало не заслуживает доверия, сверьте загруженный файл с оригинальным `sha256sum.txt` на [странице релизов](https://github.com/alibaba/open-code-review/releases).

</details>

## Бинарник из GitHub Release

[GitHub Releases](https://github.com/alibaba/open-code-review/releases) — Скачайте файл для вашей ОС и процессора и `sha256sum.txt`. Сверьте сумму по исходному имени и переименуйте в `ocr` (`ocr.exe` для Windows). В macOS и Linux дайте права на исполнение и поместите файл в `PATH`.

## Проверка установки {#verifying-the-install}

```bash
ocr version
ocr review --help
```

## Сборка из исходников {#build-from-source}

[Участие в проекте](../contributing/)

## Обновление {#updating}

При установке через npm `ocr` обновляется автоматически. Статический бинарник
в этом механизме не участвует. При каждом запуске обёртка проверяет реестр npm
в фоне и устанавливает найденное обновление, не прерывая текущее ревью.
Интервал между проверками составляет 18 минут. Изменить его можно через
`OCR_UPDATE_INTERVAL` (в минутах).

Чтобы отключить автообновления, задайте `OCR_NO_UPDATE` любым непустым значением:

```bash
export OCR_NO_UPDATE=1
```

Это отключает фоновые проверки и автоматические обновления. Ранее сохранённая подсказка об обновлении всё ещё может появляться.

```bash
brew upgrade open-code-review
```

## Удаление {#uninstalling}

```bash
npm uninstall -g @alibaba-group/open-code-review
```

```bash
brew uninstall open-code-review
```

[Быстрый старт](../quickstart/) · [Настройка модели](../configuration/) · [Расширенные настройки](../advanced-configuration/) · [FAQ](../faq/)
