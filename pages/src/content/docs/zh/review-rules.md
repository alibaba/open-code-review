---
title: 审查规则
---

在仓库根目录创建 `.opencodereview/rule.json`。下面的配置会跳过生成代码，并在 Go 内置规则的基础上增加一项 API 检查。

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

`rules[].path` 按声明顺序匹配，第一条命中的规则生效。默认替换内置规则，设为 `merge_system_rule: true` 则保留两者。路径规则决定检查什么，不决定文件是否入选。

## 查看哪条规则生效：`ocr rules check`

```bash
ocr rules check src/api/user.go
```

先确认哪些文件会被审查、哪些被排除。预览不会调用模型：

```bash
ocr review --preview
```

## 文件如何被过滤 {#how-files-are-filtered}

用 `exclude` 跳过文件。`include` 不是白名单：它能额外纳入因扩展名或默认路径被跳过的文件，但不会排除其他文件，也不能覆盖 `exclude` 或内置敏感路径保护。

```json
{ "include": ["**/*.test.ts"] }
```

| 原因 | 修复 |
|---|---|
| **`binary`** | 无需处理——二进制文件无可审查文本。 |
| **`secret_exclude`** | 无需操作——`.env`、`id_rsa`、`.netrc` 等凭据路径永远不可审查，即使被 `include` 匹配也是如此。 |
| **`user_exclude`** | 从你的 `exclude` 列表移除该模式。 |
| **`unsupported_ext`** | 把扩展名加入你的 `include` 列表以绕过白名单门。 |
| **`default_path`** | 命中默认排除模式，例如测试文件或生成代码。需要审查时，将路径加入 `include`。 |
| **`provider_directory`** | 获取 diff 时已跳过仓库根目录下的 `vendor/`、`node_modules/` 等目录，`include` 无法覆盖。 |
| **`gitignore`** | 仓库的 `.gitignore` 匹配到了该文件，且 `include` 无法覆盖它。如果需要审查，请删除或收窄该模式。在提交和范围审查中，已跟踪的文件同样会被匹配，因此在添加该规则之前就已提交的文件仍会被排除。工作区模式审查不会对已跟踪文件的改动应用 `.gitignore`。 |
| **`deleted`** | 无需处理——没有新内容可审查。 |
| **`unchanged`** | 如果只是重命名文件、更改文件模式或新增空文件，就没有需要审查的改动行。 |
| **`too_large`** | 仅 diff 本身就超过 `max_tokens` 的 80%。调高 `--max-tokens`（或已保存的 `max_tokens`），或把改动拆成更小的 commit。 |
| **`snapshot_size_limit`** | 未跟踪文件超过 8 MiB，未被工作区快照捕获。可拆分文件，或审查包含它的提交。 |
| **`empty`** | 无需处理——`ocr scan` 会跳过没有内容的文件，比如空的 `__init__.py`。 |

## 优先级链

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

### glob 能力

OCR 用 [`bmatcuk/doublestar/v4`](https://pkg.go.dev/github.com/bmatcuk/doublestar/v4)
做匹配：

- `*`——匹配除 `/` 外的任意字符。
- `**`——跨目录边界匹配（`src/**/*.go` 覆盖任意深度）。
- `{a,b,c}`——花括号展开。`*.{ts,tsx,js,jsx}` 展开为四个模式并依次匹配。
- `?`——匹配单个字符。
- `[abc]`——字符类。

> 模式匹配**不区分大小写**（匹配前文件路径会被小写化）。不确定时用
> `ocr rules check <path>` 确认。

### 按 PR 覆盖

```bash
ocr review --rule ./.review-rules-only-for-this-pr.json
```

同时绕过项目层与全局层——当单个 PR 需要完全不同的审查清单（如仅安全审查）时
很方便。

### 全局个人偏好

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
- `**/.docker/config.json`
- `**/.aws/credentials`
- `**/.kube/config`
- `**/.git-credentials`
- `**/.pgpass`
- `**/.cargo/credentials`
- `**/.cargo/credentials.toml`
- `**/.gem/credentials`
- `**/.vault-token`
- `**/.config/gh/hosts.yml`

此外，`.env` 和任何 `.env.*` 变体（`.env.example`、`.env.sample`、`.env.template` 除外）也按敏感路径处理。

### 默认路径排除

<details>
<summary>default_exclude_patterns.json</summary>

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

例如，`vendor/pkg/x.go` 命中 `provider_directory`，而 `api/vendor/pkg/x.go` 命中 `default_path`。只有后者能通过 `include` 重新纳入审查。

</details>

## 每文件的规则解析

<details>
<summary>内置规则匹配表</summary>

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
| `**/*.m`                                        | `matlab.md`（或通过[内容嗅探](#针对-m-文件的内容嗅探)使用 `objc.md`） |
| `**/*.mm`                                       | `objc.md`——Objective-C++ 源代码。                                     |
| `**/*.sol`                                      | `solidity.md`——Solidity 智能合约。                                    |
| `**/*.vy`                                       | `vyper.md`——Vyper 智能合约。                                          |
| `**/*.rego`                                     | `rego.md`——Rego 策略（OPA）。                                         |
| `**/*.{glsl,hlsl,wgsl,metal}`                   | `shader.md` - GLSL、HLSL、WGSL、Metal 着色器。                        |
| `**/*.{ps1,psm1,psd1}`                          | `powershell.md`——PowerShell 脚本、模块和数据/清单文件。               |
| `**/*.{clj,cljs,cljc,edn}`                      | `clojure.md`——Clojure / ClojureScript 源代码和 EDN 数据。 |
| `**/*.sql`                                      | `sql.md`——SQL 迁移与查询。 |
| _(fallback)_                                    | `default.md`                                                          |

### 针对 `.m` 文件的内容嗅探

`.m` 被 MATLAB 和 Objective-C 共用。OCR 会窥探文件首个非空行来区分：如果
看起来像 Objective-C（如 `#import`、`@implementation`、C 风格注释），则使用
`objc.md` 而非 `matlab.md`。无法读取内容时回退到 `matlab.md`。

若希望所有 `.m` 文件使用同一套规则，可在项目中为 `**/*.m` 显式指定规则。

</details>

[代码审查](../review/) · [结合需求审查](../reviewing-requirements/) · [常见问题](../faq/)
