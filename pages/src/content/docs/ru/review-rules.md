---
title: Правила ревью
---

Создайте `.opencodereview/rule.json` в корне репозитория. Пример исключает сгенерированный код и добавляет проверку API к встроенным правилам Go.

```json
{
  "exclude": ["**/generated/**", "**/*.gen.go"],
  "rules": [
    {
      "path": "src/api/**/*.go",
      "rule": "Validate request parameters before processing an order.",
      "merge_system_rule": true
    }
  ]
}
```

Действует первое совпадение `rules[].path`. По умолчанию текст заменяет встроенное правило, а `merge_system_rule: true` сохраняет оба. Путь определяет содержание проверки, но не отбор файлов.

## Проверка, какое правило выиграло: `ocr rules check`

```bash
ocr rules check src/api/user.go
```

Посмотрите список файлов и причины исключения без вызова модели:

```bash
ocr review --preview
```

## Как фильтруются файлы {#how-files-are-filtered}

Исключайте файлы через `exclude`. `include` не ограничивает выборку: он добавляет файлы, пропущенные из-за расширения или пути, не отменяя `exclude` и защиту секретных путей.

```json
{ "include": ["**/*.test.ts"] }
```

| Причина | Исправление |
|---|---|
| **`binary`** | Ничего делать не нужно: бинарные файлы не содержат текста, пригодного для ревью. |
| **`secret_exclude`** | Ничего делать не нужно: пути к учётным данным, например `.env`, `id_rsa` и `.netrc`, никогда не проверяются, даже если соответствуют `include`. |
| **`user_exclude`** | Удалите шаблон из списка `exclude`. |
| **`unsupported_ext`** | Добавьте расширение в список `include`, чтобы обойти проверку списка разрешённых типов. |
| **`default_path`** | Добавьте файл в `include`: это переопределяет встроенные шаблоны исключения тестовых файлов. |
| **`provider_directory`** | Ничего делать не нужно: каталоги provider, например `vendor/` и `node_modules/`, никогда не проверяются, даже если соответствуют `include`. |
| **`gitignore`** | Файл подпадает под `.gitignore` репозитория, и `include` это не переопределяет. Удалите или сузьте шаблон, если файл нужно проверять. При проверке коммита или диапазона отслеживаемые файлы тоже подпадают под него, поэтому файл, закоммиченный до добавления правила, всё равно исключается. В режиме рабочей области `.gitignore` к изменениям отслеживаемых файлов не применяется. |
| **`deleted`** | Ничего делать не нужно: нового содержимого для ревью нет. |
| **`too_large`** | Один только diff превышает 80% от `max_tokens`. Увеличьте `--max-tokens` (или сохранённое значение `max_tokens`) либо разбейте изменение на более мелкие коммиты. |
| **`empty`** | Ничего делать не нужно: `ocr scan` пропускает файлы без содержимого, например пустой `__init__.py`. |

## Цепочка приоритетов

OCR разрешает правила через **четырёхуровневую цепочку приоритетов**. Для
каждого пути файла уровни опробуются по порядку; побеждает первый совпавший
шаблон.

| Приоритет     | Источник           | Путь                                  | Примечания                                                |
| ------------- | ------------------ | ------------------------------------- | --------------------------------------------------------- |
| 1 (наивысший) | флаг `--rule`      | пользовательский                      | Переопределение через CLI; всегда побеждает, если задано. |
| 2             | Конфиг проекта     | `<repoDir>/.opencodereview/rule.json` | Правила уровня проекта — безопасно коммитить.             |
| 3             | Глобальный конфиг  | `~/.opencodereview/rule.json`         | Пользовательские предпочтения.                            |
| 4 (низший)    | Системный стандарт | встроенный `system_rules.json`        | Встроенные правила для распространённых языков.           |

Если файл более приоритетного уровня не существует, он тихо
пропускается — это не ошибка. Поэтому проект, в котором никогда не добавляли
`.opencodereview/rule.json`, просто проваливается на глобальный / системный
уровни.

Системный уровень **всегда** присутствует (он вшит в бинарник), поэтому всегда
разрешается _какое-то_ правило.

### Возможности glob

OCR использует [`bmatcuk/doublestar/v4`](https://pkg.go.dev/github.com/bmatcuk/doublestar/v4)
для сопоставления:

- `*` — любые символы, кроме `/`.
- `**` — через границы каталогов (`src/**/*.go` покрывает любую глубину).
- `{a,b,c}` — раскрытие скобок. `*.{ts,tsx,js,jsx}` раскрывается в четыре
  шаблона, сопоставляемых по очереди.
- `?` — один символ.
- `[abc]` — класс символов.

> Шаблоны сопоставляются **без учёта регистра** (путь файла приводится к нижнему
> регистру перед сопоставлением). Если сомневаетесь, используйте `ocr rules check
<path>` для проверки.

### Переопределение для отдельного PR

```bash
ocr review --rule ./.review-rules-only-for-this-pr.json
```

Обходит и проектный, и глобальный уровни — удобно, когда один PR требует
совсем другого чек-листа ревью (например, только ревью безопасности).

### Глобальные личные предпочтения

Поместите их в `~/.opencodereview/rule.json`, чтобы каждый репозиторий на вашей
машине наследовал их:

```json
{
  "rules": [
    {
      "path": "**/*.{ts,tsx,js,jsx}",
      "rule": "Always check for unhandled promise rejections; warn on `// eslint-disable` without a reason comment."
    }
  ]
}
```

### Встроенные секретные пути {#built-in-secret-paths}

Встроенные секретные пути не попадают в ревью (см.
[`internal/config/allowlist/default_secret_patterns.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/default_secret_patterns.json)):

- `**/.ssh/**`
- `**/id_rsa`
- `**/id_dsa`
- `**/id_ecdsa`
- `**/id_ed25519`
- `**/.netrc`
- `**/_netrc`
- `**/.npmrc`
- `**/.pypirc`
- `**/.dockercfg`

Кроме того, `.env` и любой вариант `.env.*` тоже считаются секретным путём; исключение — шаблоны `.env.example`, `.env.sample` и `.env.template`.

### Стандартные исключения путей

<details>
<summary>default_exclude_patterns.json</summary>

Встроенный список исключений (см.
[`internal/config/allowlist/default_exclude_patterns.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/default_exclude_patterns.json))
охватывает тестовые файлы и фикстуры, снапшоты, сгенерированный код,
зависимости, кеши и результаты сборки:

- `**/*_test.go`
- `**/src/test/java/**/*.java`
- `**/src/test/**/*.{kt,kts}`
- `**/*Test.fs`
- `**/*.test.{js,jsx,ts,tsx,mts,cts}`
- `**/*.spec.{js,jsx,ts,tsx,mts,cts}`
- `**/__tests__/**`
- `**/test/**/*_test.py`
- `**/tests/**/*_test.py`
- `**/*_test.py`
- `**/test_*.py`
- `**/*_spec.rb`
- `**/spec/**/*_spec.rb`
- `**/*Test.java`
- `**/*Tests.java`
- `**/*_test.rs`
- `**/*_tests.rs`
- `**/tests.rs`
- `**/tests/**/*.rs`
- `**/benches/**/*.rs`
- `**/*_{test,tests,unittest,benchmark}.{c,cc,cpp,cxx}`
- `**/{test,tests,unittests}/**/*.{c,h,cc,cpp,cxx,hpp,hxx}`
- `**/{bench,benchmarks}/**/*.{c,h,cc,cpp,cxx,hpp,hxx}`
- `**/oh_modules/**`
- `**/*.test.ets`
- `**/test/**/*.jl`
- `**/test/**/*.hs`
- `**/*Spec.hs`
- `**/test/**/*.lhs`
- `**/*Spec.lhs`
- `**/tests/**/*.nim`
- `**/tests/**/*.nu`
- `**/test/**/*.nu`
- `**/*_test.nu`
- `**/test_*.nu`
- `**/test-*.nu`
- `**/tests/**/*.R`
- `**/test/**/*.{clj,cljs,cljc}`
- `**/*_test.{clj,cljs,cljc}`
- `**/resources/public/js/compiled/**/*.{js,cljs,cljc,edn}`
- `**/.cpcache/**`
- `**/.shadow-cljs/**`
- `**/__snapshots__/**`
- `**/*.snap`
- `**/testdata/**`
- `**/fixtures/**`
- `**/.ipynb_checkpoints/**`
- `**/*.generated.*`
- `**/*.gen.go`
- `**/*.pb.go`
- `**/*.pb.cc`
- `**/*.pb.h`
- `**/*Test.swift`
- `**/*Tests.swift`
- `**/Tests/**/*.swift`
- `**/tests/**/*.elm`
- `**/test/**/*.zig`
- `**/*_test.zig`
- `**/kitex_gen/**/*.go`
- `**/*.capnp.h`
- `**/*.capnp.go`
- `**/*.capnp.ts`
- `**/*_capnp.rs`
- `**/*_capnp.py`
- `**/build/**/*.move`
- `**/tests/**/*.move`
- `**/*_test.move`
- `**/*_tests.move`
- `**/test/**/*.ml`
- `**/tb_*.{v,sv,vhd,vhdl}`
- `**/*_tb.{v,sv,vhd,vhdl}`
- `lib/**/*.sol`
- `**/*.t.sol`
- `**/test/**/*.sol`
- `**/tests/**/*.sol`
- `**/test/**/*.vy`
- `**/tests/**/*.vy`
- `**/node_modules/**`
- `**/bower_components/**`
- `**/.pnpm-store/**`
- `**/.yarn/{cache,unplugged,releases,sdks,patches}/**`
- `**/.pnp.cjs`
- `**/.pnp.loader.mjs`
- `**/package-lock.json`
- `**/pnpm-lock.yaml`
- `**/npm-shrinkwrap.json`
- `**/*.min.{js,css}`
- `**/dist/**`
- `**/.next/**`
- `**/.nuxt/**`
- `**/.svelte-kit/**`
- `**/.astro/**`
- `**/.turbo/**`
- `**/.angular/**`
- `**/.parcel-cache/**`
- `**/.docusaurus/**`
- `**/vendor/**`
- `**/.bundle/**`
- `**/target/**`
- `**/.gradle/**`
- `**/__pycache__/**`
- `**/.venv/**`
- `**/venv/**`
- `**/site-packages/**`
- `**/*.egg-info/**`
- `**/.tox/**`
- `**/.mypy_cache/**`
- `**/.pytest_cache/**`
- `**/.ruff_cache/**`
- `**/Pods/**`
- `**/Carthage/**`
- `**/.build/**`
- `**/obj/**`
- `**/.dart_tool/**`
- `**/.terraform/**`
- `**/.terraform.lock.hcl`
- `**/.stack-work/**`
- `**/coverage/lcov-report/**`

`**/build/**` и `**/bin/**` намеренно отсутствуют: во многих проектах в них
лежат написанные вручную исходники.

Те же шумные каталоги фильтруются и раньше, на уровне diff в
[`internal/diff/git.go`](https://github.com/alibaba/open-code-review/blob/main/internal/diff/git.go).
Этот список сопоставляется по префиксу пути, поэтому ловит каталог только в
**корне репозитория**: `vendor/pkg/x.go` не доходит до файлового фильтра и
отмечается как `provider_directory`, а `api/vendor/pkg/x.go` доходит и
исключается как `default_path`. Вернуть правилом `include` можно только
второй.

Чтобы **отревьюить** файл, совпадающий с одним из этих шаблонов,
добавьте его в пользовательский список `include` — это переопределяет
этап default_path (а если расширения нет во встроенном списке — и проверку
`unsupported_ext`).

</details>

## Разрешение правила для файла

<details>
<summary>Встроенные правила по шаблонам</summary>

| Шаблон                                          | Документ правила                                                                                 |
| ----------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| `**/*.properties`                               | `properties.md` — i18n / файлы конфигурации.                                                     |
| `**/*{mapper,dao}*.xml`                         | `mapper_dao_xml.md` — MyBatis-стиль mapper SQL.                                                  |
| `**/pom.xml`                                    | `pom_xml.md` — зависимости Maven.                                                                |
| `**/build.gradle`                               | `build_gradle.md` — зависимости Gradle.                                                          |
| `**/package.json`                               | `package_json.md` — зависимости / скрипты NPM.                                                   |
| `**/Cargo.toml`                                 | `cargo_toml.md` — манифест Rust.                                                                 |
| `**/Move.toml` | `move_toml.md` — манифест пакета Move. |
| `**/*.move` | `move.md` — исходный код Move. |
| `**/composer.json`                              | `composer_json.md` — зависимости Composer, автозагрузка, скрипты, плагины и конфигурация пакета. |
| `**/*.{json,json5,jsonc}`                       | `json.md` — обычный JSON (также совпадает `.json5` и `.jsonc`). |
| `.github/workflows/**/*.{yaml,yml}`             | `github_workflows.md` — YAML workflow GitHub Actions.                                            |
| `.github/**/*.{yaml,yml}`                       | `github_config.md` — прочий конфигурационный YAML `.github`.                                     |
| `**/*.{yaml,yml}`                               | `yaml.md`                                                                                        |
| `**/*.java`                                     | `java.md`                                                                                        |
| `**/*.go`                                       | `go.md` — исходный код Go.                                                                       |
| `**/*.{ftl,ftlh,ftlx}`                          | `freemarker.md` — шаблоны FreeMarker (SSTI / XSS / обработка null).                              |
| `**/*.{hbs,mustache}`                           | `handlebars_mustache.md` — шаблоны Handlebars и Mustache.                                        |
| `**/*.{jinja2,j2}`                              | `jinja.md` — шаблоны Jinja                                                                       |
| `**/*.tera`                                     | `tera.md` — шаблоны Tera                                                                         |
| `**/*.pug`                          | `pug.md` — шаблоны Pug.                                                                          |
| `**/*.{ejs,liquid,njk}`                         | `ejs_liquid_njk.md` — шаблоны EJS, Liquid и Nunjucks (SSTI / XSS / экранирование). |
| `**/*.{haml,slim}`                              | `haml_slim.md` — шаблоны HAML и Slim (SSTI / XSS / экранирование / семантика отступов). |
| `**/*.erb`                                      | `erb.md` — шаблоны ERB (SSTI / XSS / экранирование / пробелы и структура вывода). |
| `**/*.ets`                                      | `arkts.md` — ArkTS / HarmonyOS.                                                                  |
| `**/*.astro`                                    | `astro.md` — компоненты и islands Astro.                                                         |
| `**/*.{ts,js,tsx,jsx,mjs,cjs,mts,cts}`          | `ts_js_tsx_jsx.md`                                                                               |
| `**/*.{kt,kts}`                                 | `kotlin.md`                                                                                      |
| `**/*.scala`                                    | `scala.md` |
| `**/*.{fs,fsi,fsx}`                             | `fsharp.md` — файлы реализации, сигнатур и скриптов F#.                                          |
| `**/*.cs`                                       | `csharp.md` — исходные файлы C#. |
| `**/*.rs`                                       | `rust.md`                                                                                        |
| `**/*.{cpp,cc,cxx,hpp,hxx}`                     | `cpp.md`                                                                                         |
| `**/*.c`                                        | `c.md`                                                                                           |
| `**/*.{cu,cuh}`                                 | `cuda_hip.md` — ядра и заголовки CUDA.                                                           |
| `**/*.hip`                                      | `cuda_hip.md` — ядра HIP (AMD ROCm).                                                             |
| `**/*.{py,pyi,ipynb}`                           | `python.md` — исходный код Python.                                                               |
| `**/*.{rb,rake}`, `**/*.gemspec`, `**/{Gemfile,Rakefile}` | `ruby.md` — исходный код Ruby, задачи Rake, gemspec, Gemfile и Rakefile. |
| `**/*.{php,phtml}`                              | `php.md` — исходный код PHP и шаблоны PHP.                                                       |
| `**/*.proto`                                    | `protobuf.md` — совместимость Protocol Buffers на уровне wire.                                   |
| `**/*.po`                                       | `po.md` — исходные каталоги переводов gettext.                                                   |
| `**/*.pot`                                      | `pot.md` — файлы шаблонов gettext.                                                               |
| `**/*.{graphql,gql}`                            | `graphql.md` — схема и операции GraphQL.                                                         |
| `**/*.prisma`                                   | `prisma.md` — схема Prisma.                                                                      |
| `**/*.jl`                                       | `julia.md` — исходный код Julia.                                                                 |
| `**/*.R`                                        | `r.md`                                                                                           |
| `**/*.{tf,tofu,hcl,tfvars}`                     | `terraform.md` — Terraform / HCL.                                                                |
| `**/*.bicep`                                    | `bicep.md` — шаблоны Bicep (Azure).                                                              |
| `**/*.dhall` | `dhall.md` — язык конфигурации Dhall. |
| `**/*.nix`                          | `nix.md` — выражения Nix и flake.                                                                |
| `**/*.{hs,lhs}`                     | `haskell.md` — исходный код Haskell.                                                             |
| `**/*.{nim,nims,nimble}`            | `nim.md` — исходный код Nim и манифесты пакетов.                                                 |
| `**/*.swift`                        | `swift.md` — исходный код Swift.                                                                 |
| `**/*.nu`                                       | `nushell.md` — скрипты Nushell.                                                                  |
| `**/*.elm`                                      | `elm.md` - исходный код Elm.                                                                     |
| `**/*.{jsonnet,libsonnet}`                      | `jsonnet.md` — шаблоны конфигурации и библиотеки Jsonnet.                                        |
| `**/*.zig`                          | `zig.md` — исходный код Zig.                                                                     |
| `**/*.thrift`                                   | `thrift.md` — совместимость Apache Thrift IDL на уровне wire.                                    |
| `**/*.{bzl,bazel,star}`, `**/{BUILD,WORKSPACE}` | `starlark.md` — проектирование сборок, макросов и правил Starlark и Bazel.                       |
| `**/*.capnp`                                    | `capnp.md` — совместимость схем Cap'n Proto на уровне wire.                                      |
| `**/*.{ml,mli}`                     | `ocaml.md` — исходный код OCaml.                                                                 |
| `**/*.{re,rei}`                     | `ocaml.md` — исходный код ReasonML.                                                              |
| `**/*.{v,sv,vh}`                                | `verilog.md` — RTL на Verilog и SystemVerilog.                                                   |
| `**/*.{vhd,vhdl}`                               | `vhdl.md` — RTL на VHDL.                                                                         |
| `**/*.m`                                        | `matlab.md` (или `objc.md` через [определение содержимого](#content-sniffing-for-m-files))       |
| `**/*.mm`                                       | `objc.md` — исходный код Objective-C++.                                                          |
| `**/*.sol`                                      | `solidity.md` — смарт-контракты Solidity.                                                        |
| `**/*.vy`                                       | `vyper.md` — смарт-контракты Vyper.                                                              |
| `**/*.rego`                                     | `rego.md` — политики Rego (OPA).                                                                 |
| `**/*.{glsl,hlsl,wgsl,metal}`                   | `shader.md` - шейдеры GLSL, HLSL, WGSL и Metal.                                                  |
| `**/*.{ps1,psm1,psd1}`                          | `powershell.md` — скрипты, модули и файлы данных/манифестов PowerShell.                          |
| `**/*.{clj,cljs,cljc,edn}`                      | `clojure.md` — исходный код Clojure / ClojureScript и данные EDN. |
| `**/*.sql`                                      | `sql.md` — SQL-миграции и запросы. |
| _(fallback)_                                    | `default.md`                                                                                     |

### Определение содержимого для файлов `.m` {#content-sniffing-for-m-files}

Расширение `.m` используется и MATLAB, и Objective-C. OCR заглядывает в первую
непустую строку файла для различения: если она выглядит как Objective-C
(например, `#import`, `@implementation`, комментарий в стиле C), вместо
`matlab.md` используется `objc.md`. Если содержимое прочитать не удаётся,
разрешение откатывается к `matlab.md`.

> **Примечание о стабильности.** Эвристика определения может изменяться между
> версиями OCR. Если вам нужна детерминированная маршрутизация `.m`, задайте
> для `.m`-путей явное правило на уровне проекта — правила проекта всегда
> имеют приоритет над системным уровнем.

</details>

[Ревью изменений](../review/) · [Ревью с учётом требований](../reviewing-requirements/) · [FAQ](../faq/)
