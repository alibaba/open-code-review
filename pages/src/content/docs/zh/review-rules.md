---
title: 评审规则
sidebar:
  order: 7
---

规则告诉 OCR 评审每个文件时**应关注什么**。它们存放在三层的 JSON 文件中，
外加随二进制发布的一个内嵌系统默认规则。

## 优先级链 {#priority-chain}

OCR 用一条**四层优先级链**解析规则。对每个文件路径，按序尝试各层；第一个匹配
的模式生效。

| 优先级    | 来源          | 路径                                  | 说明                           |
| --------- | ------------- | ------------------------------------- | ------------------------------ |
| 1（最高） | `--rule` 参数 | 用户指定                              | CLI 覆盖；只要提供就总是生效。 |
| 2         | 项目配置      | `<repoDir>/.opencodereview/rule.json` | 项目级规则——可安全提交。       |
| 3         | 全局配置      | `~/.opencodereview/rule.json`         | 用户级偏好。                   |
| 4（最低） | 系统默认      | 内嵌 `system_rules.json`              | 覆盖常见语言的内置规则。       |

若更高优先级层的文件不存在，会被静默跳过——不是错误。因此从未添加
`.opencodereview/rule.json` 的项目会直接落到全局 / 系统层。

系统层**始终**存在（随二进制发布），因此总会解析出*某个*规则。

## 规则文件格式（层 1–3） {#rule-file-format-layers-1-3}

```json
{
  "include": ["src/**/*.{ts,tsx}", "src/**/*.go"],
  "exclude": ["**/*.test.ts", "**/generated/**"],
  "rules": [
    {
      "path": "src/api/**/*.go",
      "rule": "All exported handlers must validate request bodies before use."
    },
    {
      "path": "**/*mapper*.xml",
      "rule": "Check SQL for injection risks, parameter errors, and missing closing tags."
    }
  ]
}
```

三个独立字段：

- `include`——可选。glob 模式，用于*绕过*内置的默认排除模式（测试文件排除——见
  下文）**以及扩展名允许列表**。它不是白名单：不匹配任何 `include` 模式的
  文件仍会经过 `unsupported_ext` 和 `default_path` 检查，可能仍被评审。
- `exclude`——可选。OCR 不予评审的文件 glob 模式。在用户配置的过滤规则中优先级最高。
- `rules`——`{path, rule}` 条目数组，按**声明顺序**求值。第一个 `path` glob
  匹配该文件的条目，决定 OCR 发给模型的 prompt。

`include` 也是评审内置允许列表之外的扩展名的方式——例如与代码一起变更的
Markdown 契约文档：

```json
{
  "include": ["**/*.md"]
}
```

匹配该模式的文件会跳过 `unsupported_ext` 闸门；不在模式内的文件仍走正常检查。
`rules[].path` 不是文件纳入过滤器——它只决定某个文件适用哪段规则文本。

每个 `rules` 条目还接受一个可选的第三个字段：

- `merge_system_rule`——可选，默认为 `false`。为 `false`（默认）时，匹配到的条目会
  **替换**该文件的内置系统规则。为 `true` 时，保留匹配到的系统规则，用户规则与
  之**合并**。

```json
{
  "rules": [
    {
      "path": "**/*",
      "rule": "Security review: flag hardcoded secrets, unvalidated redirects, and missing authz checks.",
      "merge_system_rule": true
    }
  ]
}
```

配上该条目后，`ocr rules check src/main/java/com/example/UserService.java`
会同时报告两半：

```
$ ocr rules check src/main/java/com/example/UserService.java
Source: Project (.opencodereview/rule.json)
Pattern: **/*
Rule:
────────────────────────────────────────
## System-Specific Rules (Mandatory)

…contents of java.md…

---

## User-Specific Rules (Mandatory)

Security review: flag hardcoded secrets, unvalidated redirects, and missing authz checks.
────────────────────────────────────────
```

关于合并是如何拼装的，有两点值得知道：

- **系统那一半是按文件解析的**，不是整个运行只解析一次。上面那条是通配条目，
  但 `.java` 文件得到 `java.md`，`.py` 文件得到 `python.md`，OCR 不认识的扩展名
  回落到 `default.md`。因此一条条目就能把你的规则加在到处都正确的语言规则之上，
  无需按扩展名重复书写。
- 任何一半都可能是空的。如果某个文件的系统层解析结果为空，你只会得到你的规则；
  如果你的规则文本为空，你只会得到系统规则。这两种情况下另一半都不会被替换成空。

该字段会从全部三个用户层读取——`--rule`、项目的 `.opencodereview/rule.json`，
以及 `~/.opencodereview/rule.json`。层优先级不变：第一个匹配的条目仍然胜出，
匹配到的层仍然遮蔽其下的层。

需要牢记的限制：合并只触及**系统**层。如果你自己的两条条目匹配同一个文件，
靠前的那条仍然完全胜出——`merge_system_rule` 不会把它们彼此合并。

### glob 能力 {#glob-features}

OCR 用 [`bmatcuk/doublestar/v4`](https://pkg.go.dev/github.com/bmatcuk/doublestar/v4)
做匹配：

- `*`——匹配除 `/` 外的任意字符。
- `**`——跨目录边界匹配（`src/**/*.go` 覆盖任意深度）。
- `{a,b,c}`——花括号展开。`*.{ts,tsx,js,jsx}` 展开为四个模式并依次匹配。
- `?`——匹配单个字符。
- `[abc]`——字符类。

> 模式匹配**不区分大小写**（匹配前文件路径会被小写化）。不确定时用
> `ocr rules check <path>` 确认。

## 文件如何被过滤 {#how-files-are-filtered}

过滤是一个六重门算法，位于
[`internal/agent/selection.go`](https://github.com/alibaba/open-code-review/blob/main/internal/agent/selection.go)。
对每个 diff，OCR 依次问：

1. **`binary`**——文件是二进制吗？排除。
2. **`secret_exclude`**——旧路径或新路径是否命中内置敏感路径保护？若是，排除。此保护在用户规则之前执行，不能被 `include` 模式覆盖；模式清单见下文[内置敏感路径](#built-in-secret-paths)。

3. **`user_exclude`**——路径匹配任何用户 `exclude` 模式吗？排除。
4. **`user_include`**——若用户定义了 `include`，路径匹配吗？若是，**立即保留**
   （绕过下面的 `unsupported_ext` 和 `default_path` 门）。
5. **`unsupported_ext`**——文件扩展名在
   [白名单](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/supported_file_types.json)
   里吗？不在则排除。
6. **`default_path`**——路径匹配某个内置测试文件排除模式
   （`**/*_test.go`、`**/*.test.{js,jsx,ts,tsx,mts,cts}`、`**/*_spec.rb`……）吗？排除。

通过全部六重门的文件才发给 LLM，除非仅 diff 本身就超过 `max_tokens` 的 80%：
`selectFiles` 在各门之后施加该上限，并把文件排除为 `too_large`。它同样把新路径
为 `/dev/null` 的文件标记为 `deleted`；没有新内容可评审。用 `ocr review
--preview` 可在不花 token 的情况下打印此过滤结果。

### 内置敏感路径 {#built-in-secret-paths}

内置的敏感路径不会被审查（见
[`internal/config/allowlist/default_secret_patterns.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/default_secret_patterns.json)）：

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

此外，`.env` 和任何 `.env.*` 变体（`.env.example`、`.env.sample`、`.env.template` 除外）也按敏感路径处理。

### 默认路径排除 {#default-path-exclusions}

内置排除列表（见
[`internal/config/allowlist/default_exclude_patterns.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/default_exclude_patterns.json)）
涵盖测试文件、测试夹具、快照、生成代码、依赖项、缓存和构建产物：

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

`**/build/**` 和 `**/bin/**` 有意不在其中：很多项目会把手写源码放在这两个目录下。

同样这些噪声目录在更早的 diff 层也会被过滤，位于
[`internal/diff/git.go`](https://github.com/alibaba/open-code-review/blob/main/internal/diff/git.go)。
该列表按路径前缀匹配，因此只能命中**仓库根目录**下的目录：`vendor/pkg/x.go`
根本不会进入 per-file 过滤，会被报告为 `provider_directory`；而
`api/vendor/pkg/x.go` 会进入，并由 `default_path` 排除。只有后者可以用
`include` 规则重新纳入评审。

要**评审**一个匹配上述任一模式的文件，把它加入用户 `include` 列表——那会
覆盖 default-path 门（如果扩展名不在内置允许列表中，也会覆盖 `unsupported_ext` 门）。

## 每文件的规则解析 {#rule-resolution-per-file}

过滤决定某文件*将被*评审后，OCR 选择 agent 应遵循的规则文本：

1. 按声明顺序试 `--rule`（custom）层。
2. 按声明顺序试 `<repo>/.opencodereview/rule.json`。
3. 按声明顺序试 `~/.opencodereview/rule.json`。
4. 回退到内嵌系统规则层。

以下列出内嵌 `system_rules.json` 的全部模式，按相对匹配顺序排列：

| 模式                                            | 规则文档                                                              |
| ----------------------------------------------- | --------------------------------------------------------------------- |
| `**/*.properties`                               | `properties.md`——i18n / 配置文件。                                    |
| `**/*{mapper,dao}*.xml`                         | `mapper_dao_xml.md`——MyBatis 风格 mapper SQL。                        |
| `**/pom.xml`                                    | `pom_xml.md`——Maven 依赖。                                            |
| `**/build.gradle`                               | `build_gradle.md`——Gradle 依赖。                                      |
| `**/package.json`                               | `package_json.md`——NPM 依赖 / 脚本。                                  |
| `**/Cargo.toml`                                 | `cargo_toml.md`——Rust manifest。                                      |
| `**/Move.toml` | `move_toml.md`——Move package manifest。 |
| `**/*.move` | `move.md`——Move 源代码。 |
| `**/composer.json`                              | `composer_json.md`——Composer 依赖、自动加载、脚本、插件和包配置。     |
| `**/*.{json,json5,jsonc}`                       | `json.md`——通用 JSON（也匹配 `.json5` 和 `.jsonc`）。 |
| `.github/workflows/**/*.{yaml,yml}`             | `github_workflows.md`——GitHub Actions 工作流 YAML。                   |
| `.github/**/*.{yaml,yml}`                       | `github_config.md`——其他 `.github` 配置 YAML。                        |
| `**/*.{yaml,yml}`                               | `yaml.md`                                                             |
| `**/*.java`                                     | `java.md`                                                             |
| `**/*.go`                                       | `go.md`——Go 源代码。                                                  |
| `**/*.{ftl,ftlh,ftlx}`                          | `freemarker.md`——FreeMarker 模板（SSTI / XSS / null 处理）。          |
| `**/*.{hbs,mustache}`                           | `handlebars_mustache.md`——Handlebars 与 Mustache 模板。               |
| `**/*.{jinja2,j2}`                              | `jinja.md`——Jinja 模板                                                |
| `**/*.tera`                                     | `tera.md`——Tera 模板                                                  |
| `**/*.pug`                          | `pug.md`——Pug 模板。                                                 |
| `**/*.{ejs,liquid,njk}`                         | `ejs_liquid_njk.md`——EJS、Liquid 与 Nunjucks 模板（SSTI / XSS / 转义）。 |
| `**/*.{haml,slim}`                              | `haml_slim.md`——HAML 与 Slim 模板（SSTI / XSS / 转义 / 缩进语义）。 |
| `**/*.erb`                                      | `erb.md`——ERB 模板（SSTI / XSS / 转义 / 空白与输出结构）。 |
| `**/*.ets`                                      | `arkts.md`——ArkTS / HarmonyOS。                                       |
| `**/*.astro`                                    | `astro.md`——Astro 组件与 islands。                                    |
| `**/*.{ts,js,tsx,jsx,mjs,cjs,mts,cts}`          | `ts_js_tsx_jsx.md`                                                    |
| `**/*.{kt,kts}`                                 | `kotlin.md`                                                           |
| `**/*.scala`                                    | `scala.md` |
| `**/*.{fs,fsi,fsx}`                             | `fsharp.md`——F# 实现、签名和脚本文件。                                |
| `**/*.cs`                                       | `csharp.md`——C# 源文件。 |
| `**/*.rs`                                       | `rust.md`                                                             |
| `**/*.{cpp,cc,cxx,hpp,hxx}`                     | `cpp.md`                                                              |
| `**/*.c`                                        | `c.md`                                                                |
| `**/*.{cu,cuh}`                                 | `cuda_hip.md`——CUDA 内核与头文件。                                    |
| `**/*.hip`                                      | `cuda_hip.md`——HIP（AMD ROCm）内核。                                  |
| `**/*.{py,pyi,ipynb}`                           | `python.md`——Python 源代码。                                          |
| `**/*.{rb,rake}`, `**/*.gemspec`, `**/{Gemfile,Rakefile}` | `ruby.md`——Ruby 源文件、Rake 任务、gemspec、Gemfile 和 Rakefile。 |
| `**/*.{php,phtml}`                              | `php.md`——PHP 源代码和 PHP 模板。                                     |
| `**/*.proto`                                    | `protobuf.md`——Protocol Buffers 线协议兼容性。                        |
| `**/*.po`                                       | `po.md`——gettext 翻译源目录。                                         |
| `**/*.pot`                                      | `pot.md`——gettext 模板文件。                                          |
| `**/*.{graphql,gql}`                            | `graphql.md`——GraphQL schema 与操作。                                 |
| `**/*.prisma`                                   | `prisma.md`——Prisma schema。                                          |
| `**/*.jl`                                       | `julia.md`——Julia 源代码。                                            |
| `**/*.R`                                        | `r.md`                                                                |
| `**/*.{tf,tofu,hcl,tfvars}`                     | `terraform.md`——Terraform / HCL。                                     |
| `**/*.bicep`                                    | `bicep.md`——Bicep（Azure）模板。                                      |
| `**/*.dhall` | `dhall.md`——Dhall 配置语言。 |
| `**/*.nix`                          | `nix.md`——Nix 表达式与 flake。                                         |
| `**/*.{hs,lhs}`                     | `haskell.md`——Haskell 源代码。                                        |
| `**/*.{nim,nims,nimble}`            | `nim.md`——Nim 源代码与包清单。                                            |
| `**/*.swift`                        | `swift.md`——Swift 源代码。                                            |
| `**/*.nu`                                       | `nushell.md`——Nushell 脚本。                                          |
| `**/*.elm`                                      | `elm.md` - Elm 源代码。                                               |
| `**/*.{jsonnet,libsonnet}`                      | `jsonnet.md`——Jsonnet 配置模板与库。                                  |
| `**/*.zig`                          | `zig.md`——Zig 源代码。                                                |
| `**/*.thrift`                                   | `thrift.md`——Apache Thrift IDL 线协议兼容性。                         |
| `**/*.{bzl,bazel,star}`, `**/{BUILD,WORKSPACE}` | `starlark.md`——Starlark 和 Bazel 构建、宏与规则设计。                 |
| `**/*.capnp`                                    | `capnp.md`——Cap'n Proto schema 线协议兼容性。                         |
| `**/*.{ml,mli}`                     | `ocaml.md`——OCaml 源代码。                                            |
| `**/*.{re,rei}`                     | `ocaml.md`——ReasonML 源代码。                                         |
| `**/*.{v,sv,vh}`                                | `verilog.md`——Verilog 与 SystemVerilog RTL。                          |
| `**/*.{vhd,vhdl}`                               | `vhdl.md`——VHDL RTL。                                                 |
| `**/*.m`                                        | `matlab.md`（或通过[内容嗅探](#content-sniffing-for-m-files)使用 `objc.md`） |
| `**/*.mm`                                       | `objc.md`——Objective-C++ 源代码。                                     |
| `**/*.sol`                                      | `solidity.md`——Solidity 智能合约。                                    |
| `**/*.vy`                                       | `vyper.md`——Vyper 智能合约。                                          |
| `**/*.rego`                                     | `rego.md`——Rego 策略（OPA）。                                         |
| `**/*.{glsl,hlsl,wgsl,metal}`                   | `shader.md` - GLSL、HLSL、WGSL、Metal 着色器。                        |
| `**/*.{ps1,psm1,psd1}`                          | `powershell.md`——PowerShell 脚本、模块和数据/清单文件。               |
| `**/*.{clj,cljs,cljc,edn}`                      | `clojure.md`——Clojure / ClojureScript 源代码和 EDN 数据。 |
| `**/*.sql`                                      | `sql.md`——SQL 迁移与查询。 |
| _(fallback)_                                    | `default.md`                                                          |

解析出的规则正文成为 plan 和 main task prompt 中 `{{system_rule}}` 占位符的内容。

### 针对 `.m` 文件的内容嗅探 {#content-sniffing-for-m-files}

`.m` 被 MATLAB 和 Objective-C 共用。OCR 会窥探文件首个非空行来区分：如果
看起来像 Objective-C（如 `#import`、`@implementation`、C 风格注释），则使用
`objc.md` 而非 `matlab.md`。无法读取内容时回退到 `matlab.md`。

> **稳定性说明。** 嗅探启发式可能在 OCR 版本之间变化。如果你需要确定性的 `.m`
> 路由，请为 `.m` 路径设置显式的项目级规则——项目规则始终优先于系统层。

## 查看哪条规则生效：`ocr rules check` {#inspecting-which-rule-wins-ocr-rules-check}

```bash
$ ocr rules check src/main/java/com/example/UserService.java
File: src/main/java/com/example/UserService.java
Source: System built-in
Pattern: **/*.java
Rule:
────────────────────────────────────────
…contents of java.md…
────────────────────────────────────────
```

```bash
$ ocr rules check --rule custom.json src/main/resources/mapper/UserMapper.xml
File: src/main/resources/mapper/UserMapper.xml
Source: Custom (--rule)
Pattern: **/*mapper*.xml
Rule:
────────────────────────────────────────
…contents of your custom rule…
────────────────────────────────────────
```

当某条规则未按预期生效时用它——它会显示生效的**层**与**模式**。

## 配方 {#recipes}

### 项目级：强制编码规范 {#project-level-enforce-a-coding-standard}

保存为 `<repo>/.opencodereview/rule.json` 并提交：

```json
{
  "rules": [
    {
      "path": "src/api/**/*.go",
      "rule": "Every public handler must `defer tx.Rollback()` immediately after starting a transaction."
    },
    {
      "path": "**/*mapper*.xml",
      "rule": "Check SQL for injection risks, missing parameter binding, and unclosed XML tags."
    }
  ]
}
```

### 项目级：跳过生成代码，聚焦 src {#project-level-skip-generated-code-focus-on-src}

```json
{
  "include": ["src/**/*.{ts,tsx,js,jsx}"],
  "exclude": ["**/*.gen.ts", "**/generated/**"]
}
```

设置 `include` 后，`src/` 内的文件即使本会被内置默认排除模式（如测试文件）剔除
也会被保留。`src/` 之外的文件仍走正常的 ext / default 检查——`include` 是绕过机制，
不是白名单。

### 按 PR 覆盖 {#per-pr-override}

```bash
ocr review --rule ./.review-rules-only-for-this-pr.json
```

同时绕过项目层与全局层——当单个 PR 需要完全不同的评审清单（如仅安全评审）时
很方便。

### 全局个人偏好 {#global-personal-preferences}

放到 `~/.opencodereview/rule.json`，你机器上每个仓库都会继承：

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

### 在内置语言规则之上叠加全局安全规则 {#global-security-rules-on-top-of-the-built-in-language-rules}

默认情况下，通配用户规则会**替换**内置的按语言规则，因此为 `**/*` 添加一条条目
会在各处悄悄丢掉 `java.md`、`python.md` 等等。设置 `merge_system_rule` 即可两者
兼得：

```json
{
  "rules": [
    {
      "path": "**/*",
      "rule": "Security review: flag hardcoded secrets, unvalidated redirects, and missing authz checks.",
      "merge_system_rule": true
    }
  ]
}
```

把它放到 `~/.opencodereview/rule.json` 即可应用于每个仓库，或放到
`<repo>/.opencodereview/rule.json` 只应用于某一个。由于系统那一半是按文件解析的，
每种语言仍然会在你的规则之外获得自己的内置规则——无需枚举扩展名。

全局文件是三个用户层中**最低**的一层。如果 `--rule` 或项目的
`.opencodereview/rule.json` 中有条目匹配同一个文件，那条条目会胜出，
全局规则根本不会被读到——所以这条通配规则只放在一处。

## 另见 {#see-also}

- [CLI 参考](../cli-reference/)——`ocr review --rule`、`--preview` 与 `ocr rules check`。
- [配置](../configuration/)——config 文件位置与分层解析链。
- [架构](../architecture/)——解析出的规则如何馈入 agent prompt。
