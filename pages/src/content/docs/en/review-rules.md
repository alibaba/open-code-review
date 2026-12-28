---
title: Review Rules
---

Create `.opencodereview/rule.json` in the repository root. This example skips generated code and adds an API check to the built-in Go rules.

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

The first matching `rules[].path` wins. By default its text replaces the built-in rule. Use `merge_system_rule: true` to keep both. A path rule sets what to check, not which files to select.

## Inspecting which rule wins: `ocr rules check`

```bash
ocr rules check src/api/user.go
```

Preview the selected files and exclusions without calling a model:

```bash
ocr review --preview
```

## How files are filtered {#how-files-are-filtered}

Use `exclude` to skip files. `include` is not an allowlist: it can add files normally skipped by extension or default path, but does not remove other files or override `exclude` or protected secret paths.

```json
{ "include": ["**/*.test.ts"] }
```

| Reason | Fix |
|---|---|
| **`binary`** | Nothing to do — binary files have no reviewable text. |
| **`secret_exclude`** | Nothing to do — credential paths such as `.env`, `id_rsa`, and `.netrc` are never reviewable, even when included. |
| **`user_exclude`** | Remove the pattern from your `exclude` list. |
| **`unsupported_ext`** | Add the extension to your `include` list to bypass the allowlist gate. |
| **`default_path`** | Add the file to `include` — that overrides built-in test-file exclude patterns. |
| **`provider_directory`** | Nothing to do — provider directories such as `vendor/` and `node_modules/` are never reviewable, even when included. |
| **`gitignore`** | Your repository's `.gitignore` matches the file, and an `include` rule cannot override it. Remove or narrow the pattern if the file should be reviewed. In commit and range reviews tracked files are matched too, so a file that was committed before the rule was added is still excluded. Workspace reviews do not apply `.gitignore` to tracked changes. |
| **`deleted`** | Nothing to do — there's no new content to review. |
| **`unchanged`** | If only the file name or mode changed, or the file was added empty, there are no changed lines to review. |
| **`too_large`** | The diff alone exceeds 80% of `max_tokens`. Raise `--max-tokens` (or the saved `max_tokens`), or split the change into smaller commits. |

## Priority chain

OCR resolves rules using a **four-layer priority chain**. For each file
path, the layers are tried in order; the first matching pattern wins.

| Priority    | Source         | Path                                  | Notes                                     |
| ----------- | -------------- | ------------------------------------- | ----------------------------------------- |
| 1 (highest) | `--rule` flag  | user-specified                        | CLI override; always wins when supplied.  |
| 2           | Project config | `<repoDir>/.opencodereview/rule.json` | Per-project rules — safe to commit.       |
| 3           | Global config  | `~/.opencodereview/rule.json`         | User-wide preferences.                    |
| 4 (lowest)  | System default | embedded `system_rules.json`          | Built-in rules covering common languages. |

If a higher-priority layer's file doesn't exist, it's silently skipped —
not an error. So a project that never adds `.opencodereview/rule.json`
just falls through to the global / system layers.

The system layer is **always** present (it ships in the binary), so there
is always _some_ rule resolved.

### Glob features

OCR uses [`bmatcuk/doublestar/v4`](https://pkg.go.dev/github.com/bmatcuk/doublestar/v4)
for matching:

- `*` — match any characters except `/`.
- `**` — match across directory boundaries (`src/**/*.go` covers any
  depth).
- `{a,b,c}` — brace expansion. `*.{ts,tsx,js,jsx}` is expanded to four
  patterns and matched in turn.
- `?` — match a single character.
- `[abc]` — character class.

> Patterns are matched **case-insensitively** (file path is lowercased
> before matching). When in doubt, use `ocr rules check <path>` to confirm.

### Per-PR override

```bash
ocr review --rule ./.review-rules-only-for-this-pr.json
```

Bypasses both the project and global layers — handy when a single PR
needs a totally different review checklist (e.g., security-only review).

### Global personal preferences

Put them at `~/.opencodereview/rule.json` so every repo on your machine
inherits them:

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

### Built-in secret paths

The built-in secret paths are not reviewed (see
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

`.env` and any `.env.*` variant is likewise treated as a secret path, except the templates `.env.example`, `.env.sample`, and `.env.template`.

### Default path exclusions

<details>
<summary>default_exclude_patterns.json</summary>

The built-in exclude list (see
[`internal/config/allowlist/default_exclude_patterns.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/default_exclude_patterns.json))
covers test files, fixtures, snapshots, generated code, dependencies,
caches, and build outputs:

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

`**/build/**` and `**/bin/**` are deliberately absent: projects keep
hand-written sources in both.

The same noisy directories are also filtered earlier, at the diff level in
[`internal/diff/git.go`](https://github.com/alibaba/open-code-review/blob/main/internal/diff/git.go).
That list matches by path prefix, so it catches only a directory at the
**repository root**. `vendor/pkg/x.go` never reaches the per-file filter and
is reported as `provider_directory`; `api/vendor/pkg/x.go` does reach it and
is reported as `default_path`. Only the second can be brought back by an
`include` rule.

To **review** a file that matches one of these patterns, add
it to the user `include` list — that overrides the default-path gate (and, for
a file whose extension is not on the built-in allowlist, the `unsupported_ext`
gate).

</details>

## Rule resolution per file

<details>
<summary>Built-in rules by file pattern</summary>

| Pattern                                         | Rule doc                                                                                              |
| ----------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `**/*.properties`                               | `properties.md` — i18n / configuration files.                                                         |
| `**/*{mapper,dao}*.xml`                         | `mapper_dao_xml.md` — MyBatis-style mapper SQL.                                                       |
| `**/pom.xml`                                    | `pom_xml.md` — Maven dependencies.                                                                    |
| `**/build.gradle`                               | `build_gradle.md` — Gradle dependencies.                                                              |
| `**/package.json`                               | `package_json.md` — NPM dependencies / scripts.                                                       |
| `**/Cargo.toml`                                 | `cargo_toml.md` — Rust manifest.                                                                      |
| `**/Move.toml` | `move_toml.md` — Move package manifest. |
| `**/*.move` | `move.md` — Move source. |
| `**/composer.json`                              | `composer_json.md` — Composer dependencies, autoloading, scripts, plugins, and package configuration. |
| `**/*.{json,json5,jsonc}`                       | `json.md` — generic JSON (also matches `.json5` and `.jsonc`). |
| `.github/workflows/**/*.{yaml,yml}`             | `github_workflows.md` — GitHub Actions workflow YAML.                                                 |
| `.github/**/*.{yaml,yml}`                       | `github_config.md` — other `.github` config YAML.                                                     |
| `**/*.{yaml,yml}`                               | `yaml.md`                                                                                             |
| `**/*.java`                                     | `java.md`                                                                                             |
| `**/*.go`                                       | `go.md` — Go source.                                                                                  |
| `**/*.{ftl,ftlh,ftlx}`                          | `freemarker.md` — FreeMarker templates (SSTI / XSS / null handling).                                  |
| `**/*.{hbs,mustache}`                           | `handlebars_mustache.md` — Handlebars and Mustache templates.                                         |
| `**/*.{jinja2,j2}`                              | `jinja.md` — Jinja templates                                                                          |
| `**/*.tera`                                     | `tera.md` — Tera templates                                                                            |
| `**/*.pug`                          | `pug.md` — Pug templates.                                                                             |
| `**/*.{ejs,liquid,njk}`                         | `ejs_liquid_njk.md` — EJS, Liquid and Nunjucks templates (SSTI / XSS / escaping). |
| `**/*.{haml,slim}`                              | `haml_slim.md` — HAML and Slim templates (SSTI / XSS / escaping / indentation semantics). |
| `**/*.erb`                                      | `erb.md` — ERB templates (SSTI / XSS / escaping / whitespace and output structure). |
| `**/*.ets`                                      | `arkts.md` — ArkTS / HarmonyOS.                                                                       |
| `**/*.astro`                                    | `astro.md` — Astro components and islands.                                                            |
| `**/*.{ts,js,tsx,jsx,mjs,cjs,mts,cts}`          | `ts_js_tsx_jsx.md`                                                                                    |
| `**/*.{kt,kts}`                                 | `kotlin.md`                                                                                           |
| `**/*.scala`                                    | `scala.md` |
| `**/*.{fs,fsi,fsx}`                             | `fsharp.md` — F# implementation, signature, and script files.                                         |
| `**/*.cs`                                       | `csharp.md` — C# source files. |
| `**/*.rs`                                       | `rust.md`                                                                                             |
| `**/*.{cpp,cc,cxx,hpp,hxx}`                     | `cpp.md`                                                                                              |
| `**/*.c`                                        | `c.md`                                                                                                |
| `**/*.{cu,cuh}`                                 | `cuda_hip.md` — CUDA kernels and headers.                                                             |
| `**/*.hip`                                      | `cuda_hip.md` — HIP (AMD ROCm) kernels.                                                               |
| `**/*.{py,pyi,ipynb}`                           | `python.md` — Python source.                                                                          |
| `**/*.{rb,rake}`, `**/*.gemspec`, `**/{Gemfile,Rakefile}` | `ruby.md` — Ruby source, Rake tasks, gemspecs, Gemfile, and Rakefile. |
| `**/*.{php,phtml}`                              | `php.md` — PHP source and PHP templates.                                                              |
| `**/*.proto`                                    | `protobuf.md` — Protocol Buffers wire compatibility.                                                  |
| `**/*.po`                                       | `po.md` — gettext translation source catalogs.                                                        |
| `**/*.pot`                                      | `pot.md` — gettext template files.                                                                    |
| `**/*.{graphql,gql}`                            | `graphql.md` — GraphQL schema and operations.                                                         |
| `**/*.prisma`                                   | `prisma.md` — Prisma schema.                                                                          |
| `**/*.jl`                                       | `julia.md` — Julia source.                                                                            |
| `**/*.R`                                        | `r.md`                                                                                                |
| `**/*.{tf,tofu,hcl,tfvars}`                     | `terraform.md` — Terraform / HCL.                                                                     |
| `**/*.bicep`                                    | `bicep.md` — Bicep (Azure) templates.                                                                 |
| `**/*.dhall` | `dhall.md` — Dhall configuration language. |
| `**/*.nix`                          | `nix.md` — Nix expressions and flakes.                                                                |
| `**/*.{hs,lhs}`                     | `haskell.md` — Haskell source.                                                                        |
| `**/*.{nim,nims,nimble}`            | `nim.md` — Nim source and package manifests.                                                          |
| `**/*.swift`                        | `swift.md` — Swift source.                                                                            |
| `**/*.nu`                                       | `nushell.md` — Nushell scripts.                                                                       |
| `**/*.elm`                                      | `elm.md` - Elm source.                                                                                |
| `**/*.{jsonnet,libsonnet}`                      | `jsonnet.md` — Jsonnet configuration templates and libraries.                                         |
| `**/*.zig`                          | `zig.md` — Zig source.                                                                                |
| `**/*.thrift`                                   | `thrift.md` — Apache Thrift IDL wire compatibility.                                                   |
| `**/*.{bzl,bazel,star}`, `**/{BUILD,WORKSPACE}` | `starlark.md` — Starlark and Bazel build, macro, and rule design.                                     |
| `**/*.capnp`                                    | `capnp.md` — Cap'n Proto schema wire compatibility.                                                   |
| `**/*.{ml,mli}`                     | `ocaml.md` — OCaml source.                                                                            |
| `**/*.{re,rei}`                     | `ocaml.md` — ReasonML source.                                                                         |
| `**/*.{v,sv,vh}`                                | `verilog.md` — Verilog and SystemVerilog RTL.                                                         |
| `**/*.{vhd,vhdl}`                               | `vhdl.md` — VHDL RTL.                                                                                 |
| `**/*.m`                                        | `matlab.md` (or `objc.md` via [content sniffing](#content-sniffing-for-m-files))                      |
| `**/*.mm`                                       | `objc.md` — Objective-C++ source.                                                                     |
| `**/*.sol`                                      | `solidity.md` — Solidity smart contracts.                                                             |
| `**/*.vy`                                       | `vyper.md` — Vyper smart contracts.                                                                   |
| `**/*.rego`                                     | `rego.md` — Rego policy (OPA).                                                                        |
| `**/*.{glsl,hlsl,wgsl,metal}`                   | `shader.md` — GLSL, HLSL, WGSL, and Metal shaders.                                                    |
| `**/*.{ps1,psm1,psd1}`                          | `powershell.md` — PowerShell scripts, modules, and data/manifest files.                               |
| `**/*.{clj,cljs,cljc,edn}`                      | `clojure.md` — Clojure / ClojureScript source and EDN data. |
| `**/*.sql`                                      | `sql.md` — SQL migrations and queries. |
| _(fallback)_                                    | `default.md`                                                                                          |

### Content sniffing for `.m` files

`.m` is shared by MATLAB and Objective-C. OCR peeks at the file's first
non-blank line to disambiguate: if it looks like Objective-C (e.g. `#import`,
`@implementation`, a C-style comment), `objc.md` is used instead of
`matlab.md`. When the content cannot be read, resolution falls back to
`matlab.md`.

> **Stability note.** The sniff heuristic may change between OCR versions. If
> you need deterministic `.m` routing, set an explicit project-level rule for
> your `.m` paths — project rules always outrank the system layer.

</details>

[Code Review](../review/) · [Reviewing against requirements](../reviewing-requirements/) · [FAQ](../faq/)
