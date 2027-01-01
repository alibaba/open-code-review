---
title: 리뷰 규칙
---

저장소 루트에 `.opencodereview/rule.json`을 만드세요. 아래 예시는 생성 코드를 제외하고 Go 기본 규칙에 API 검사를 추가합니다.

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

처음 일치한 `rules[].path`가 적용됩니다. 기본적으로 내장 규칙을 대체하며 `merge_system_rule: true`로 둘 다 유지할 수 있습니다. 경로 규칙은 파일 선택이 아니라 검사 내용을 정합니다.

## 어떤 규칙이 이겼는지 확인하기: `ocr rules check` {#inspecting-which-rule-wins-ocr-rules-check}

```bash
ocr rules check src/api/user.go
```

모델을 호출하지 않고 대상 파일과 제외 사유를 확인하세요.

```bash
ocr review --preview
```

## 파일을 걸러내는 방식 {#how-files-are-filtered}

파일을 제외하려면 `exclude`를 쓰세요. `include`는 허용 목록이 아닙니다. 확장자나 기본 경로로 제외된 파일을 추가하지만 다른 파일을 제외하거나 `exclude` 또는 민감한 경로 보호를 무시하지 않습니다.

```json
{ "include": ["**/*.test.ts"] }
```

| 사유 | 해결 |
|---|---|
| **`binary`** | 할 일이 없습니다. 바이너리 파일에는 리뷰할 텍스트가 없습니다. |
| **`secret_exclude`** | 조치할 필요가 없습니다. `.env`, `id_rsa`, `.netrc` 같은 자격 증명 경로는 `include`와 일치해도 검토 대상이 될 수 없습니다. |
| **`user_exclude`** | `exclude` 목록에서 해당 패턴을 빼세요. |
| **`unsupported_ext`** | 확장자를 `include` 목록에 넣어 허용 목록 관문을 건너뛰세요. |
| **`default_path`** | 테스트나 생성 코드 등 기본 제외 패턴에 해당합니다. 검토하려면 경로를 `include`에 추가하세요. |
| **`provider_directory`** | 저장소 루트의 `vendor/`, `node_modules/` 등은 diff를 가져올 때 제외되며 `include`로 재정의할 수 없습니다. |
| **`gitignore`** | 저장소의 `.gitignore`가 이 파일과 일치합니다. `include`로는 덮어쓸 수 없으므로, 검토하려면 패턴을 제거하거나 범위를 좁히세요. 커밋 및 범위 리뷰에서는 추적 중인 파일도 일치하므로 규칙을 추가하기 전에 커밋된 파일도 제외됩니다. 워크스페이스 모드에서는 추적 중인 파일의 변경에 `.gitignore`를 적용하지 않습니다. |
| **`deleted`** | 할 일이 없습니다. 리뷰할 새 내용이 없습니다. |
| **`unchanged`** | 파일 이름이나 모드만 바꾸거나 빈 파일을 추가하면 리뷰할 변경 줄이 없습니다. |
| **`too_large`** | diff만으로 `max_tokens`의 80%를 넘습니다. `--max-tokens`(또는 저장된 `max_tokens`)를 올리거나 변경을 더 작은 커밋으로 나누세요. |
| **`snapshot_size_limit`** | 8 MiB를 초과하는 미추적 파일은 작업 공간 스냅샷에 포함되지 않습니다. 파일을 나누거나 해당 파일이 포함된 커밋을 리뷰하세요. |
| **`empty`** | 할 일이 없습니다. `ocr scan`은 빈 `__init__.py`처럼 내용이 없는 파일을 건너뜁니다. |

## 우선순위 사슬 {#priority-chain}

OCR은 **네 겹의 우선순위 사슬**로 규칙을 해석합니다. 파일 경로마다 계층을 순서대로
훑고, 처음 일치한 패턴이 이깁니다.

| 우선순위     | 출처            | 경로                                  | 설명                                  |
| ------------ | --------------- | ------------------------------------- | ------------------------------------- |
| 1(가장 높음) | `--rule` 플래그 | 사용자가 지정                         | CLI 재정의. 지정하면 언제나 이깁니다. |
| 2            | 프로젝트 설정   | `<repoDir>/.opencodereview/rule.json` | 프로젝트별 규칙. 커밋해도 됩니다.     |
| 3            | 전역 설정       | `~/.opencodereview/rule.json`         | 사용자 전체에 적용할 취향.            |
| 4(가장 낮음) | 시스템 기본값   | 내장 `system_rules.json`              | 주요 언어를 다루는 내장 규칙.         |

우선순위가 높은 계층의 파일이 없으면 오류 없이 조용히 건너뜁니다. 그래서
`.opencodereview/rule.json`을 두지 않은 프로젝트는 그대로 전역·시스템 계층으로
내려갑니다.

시스템 계층은 바이너리에 들어 있어 **항상** 존재하므로, 어떤 파일이든 규칙 하나는
해석됩니다.

### glob 기능 {#glob-features}

OCR은 [`bmatcuk/doublestar/v4`](https://pkg.go.dev/github.com/bmatcuk/doublestar/v4)로
패턴을 맞춥니다.

- `*` — `/`를 제외한 모든 문자와 일치합니다.
- `**` — 디렉터리 경계를 넘어 일치합니다(`src/**/*.go`는 깊이에 상관없이 걸립니다).
- `{a,b,c}` — 중괄호 확장입니다. `*.{ts,tsx,js,jsx}`는 네 패턴으로 펼쳐져 차례로
  대조됩니다.
- `?` — 한 글자와 일치합니다.
- `[abc]` — 문자 클래스입니다.

> 패턴은 **대소문자를 가리지 않고** 대조합니다(파일 경로를 소문자로 바꾼 뒤
> 맞춥니다). 헷갈리면 `ocr rules check <path>`로 확인하세요.

### PR 단위 재정의 {#per-pr-override}

```bash
ocr review --rule ./.review-rules-only-for-this-pr.json
```

프로젝트 계층과 전역 계층을 모두 건너뜁니다. PR 하나에만 전혀 다른 리뷰
체크리스트(예: 보안만 보는 리뷰)가 필요할 때 쓸 만합니다.

### 개인 전역 설정 {#global-personal-preferences}

`~/.opencodereview/rule.json`에 두면 그 머신의 모든 저장소가 물려받습니다:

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

### 내장 시크릿 경로 {#built-in-secret-paths}

내장 시크릿 경로는 리뷰되지 않습니다
([`internal/config/allowlist/default_secret_patterns.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/default_secret_patterns.json)
참고):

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

또한 `.env`와 `.env.*` 변형도 시크릿 경로로 처리합니다(`.env.example`, `.env.sample`, `.env.template` 제외).

### 기본 경로 제외 목록 {#default-path-exclusions}

<details>
<summary>default_exclude_patterns.json</summary>

내장 제외 목록([`internal/config/allowlist/default_exclude_patterns.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/default_exclude_patterns.json) 참고)에는 테스트 파일, 테스트 픽스처, 스냅샷, 생성된 코드, 종속성, 캐시, 빌드 결과물이 포함됩니다.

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

이 패턴들은 대소문자를 구분하지 않고 매칭되지만, 한 가지 예외가 있습니다. 파일 이름 부분이 `*` 뒤에 대문자로 시작하는 단어가 오는 패턴(`**/*Test.java`, `**/*Tests.swift`, `**/*Spec.hs`)은 그 단어가
파일 이름 안에서 새 단어로 시작할 때만 매칭됩니다. `FooTest.java`, `FooTEST.java`, `foo_test.java` 는 제외되고, `Contest.java`, `Latest.swift`, `Aspec.hs` 는 리뷰 대상에 남습니다.

`**/build/**` 와 `**/bin/**` 은 의도적으로 빠져 있습니다. 많은 프로젝트가 손으로
작성한 소스를 그 안에 두기 때문입니다.

예를 들어 `vendor/pkg/x.go`는 `provider_directory`로, `api/vendor/pkg/x.go`는 `default_path`로 제외됩니다. 두 번째 파일만 `include`로 다시 포함할 수 있습니다.

</details>

## 파일별 규칙 해석 {#rule-resolution-per-file}

<details>
<summary>파일 패턴별 내장 규칙</summary>

| 패턴                                            | 규칙 문서                                                                        |
| ----------------------------------------------- | -------------------------------------------------------------------------------- |
| `**/*.properties`                               | `properties.md` — i18n / 설정 파일.                                              |
| `**/*{mapper,dao}*.xml`                         | `mapper_dao_xml.md` — MyBatis 형식의 매퍼 SQL.                                   |
| `**/pom.xml`                                    | `pom_xml.md` — Maven 의존성.                                                     |
| `**/build.gradle`                               | `build_gradle.md` — Gradle 의존성.                                               |
| `**/package.json`                               | `package_json.md` — NPM 의존성 / 스크립트.                                       |
| `**/Cargo.toml`                                 | `cargo_toml.md` — Rust 매니페스트.                                               |
| `**/Move.toml` | `move_toml.md` — Move 패키지 매니페스트. |
| `**/*.move` | `move.md` — Move 소스 코드. |
| `**/composer.json`                              | `composer_json.md` — Composer 의존성, 오토로딩, 스크립트, 플러그인, 패키지 설정. |
| `**/*.{json,json5,jsonc}`                       | `json.md` — 일반 JSON(`.json5`와 `.jsonc`도 포함). |
| `.github/workflows/**/*.{yaml,yml}`             | `github_workflows.md` — GitHub Actions 워크플로 YAML.                            |
| `.github/**/*.{yaml,yml}`                       | `github_config.md` — 그 밖의 `.github` 설정 YAML.                                |
| `**/*.{yaml,yml}`                               | `yaml.md`                                                                        |
| `**/*.java`                                     | `java.md`                                                                        |
| `**/*.go`                                       | `go.md` — Go 소스.                                                               |
| `**/*.{ftl,ftlh,ftlx}`                          | `freemarker.md` — FreeMarker 템플릿(SSTI / XSS / null 처리).                     |
| `**/*.{hbs,mustache}`                           | `handlebars_mustache.md` — Handlebars 및 Mustache 템플릿.                        |
| `**/*.{jinja2,j2}`                              | `jinja.md` — Jinja 템플릿.                                                       |
| `**/*.tera`                                     | `tera.md` — Tera 템플릿.                                                         |
| `**/*.pug`                          | `pug.md` — Pug 템플릿.                                                              |
| `**/*.{ejs,liquid,njk}`                         | `ejs_liquid_njk.md` — EJS, Liquid, Nunjucks 템플릿(SSTI / XSS / 이스케이프). |
| `**/*.{haml,slim}`                              | `haml_slim.md` — HAML 및 Slim 템플릿(SSTI / XSS / 이스케이프 / 들여쓰기 의미론). |
| `**/*.erb`                                      | `erb.md` — ERB 템플릿(SSTI / XSS / 이스케이프 / 공백 및 출력 구조). |
| `**/*.ets`                                      | `arkts.md` — ArkTS / HarmonyOS.                                                  |
| `**/*.astro`                                    | `astro.md` — Astro 컴포넌트와 아일랜드.                                          |
| `**/*.{ts,js,tsx,jsx,mjs,cjs,mts,cts}`          | `ts_js_tsx_jsx.md`                                                               |
| `**/*.{kt,kts}`                                 | `kotlin.md`                                                                      |
| `**/*.scala`                                    | `scala.md` |
| `**/*.{fs,fsi,fsx}`                             | `fsharp.md` — F# 구현, 시그니처, 스크립트 파일.                                  |
| `**/*.cs`                                       | `csharp.md` — C# 소스 파일. |
| `**/*.rs`                                       | `rust.md`                                                                        |
| `**/*.{cpp,cc,cxx,hpp,hxx}`                     | `cpp.md`                                                                         |
| `**/*.c`                                        | `c.md`                                                                           |
| `**/*.{cu,cuh}`                                 | `cuda_hip.md` — CUDA 커널 및 헤더.                                               |
| `**/*.hip`                                      | `cuda_hip.md` — HIP(AMD ROCm) 커널.                                              |
| `**/*.{py,pyi,ipynb}`                           | `python.md` — Python 소스.                                                       |
| `**/*.{rb,rake}`, `**/*.gemspec`, `**/{Gemfile,Rakefile}` | `ruby.md` — Ruby 소스, Rake 작업, gemspec, Gemfile, Rakefile. |
| `**/*.{php,phtml}`                              | `php.md` — PHP 소스와 PHP 템플릿.                                                |
| `**/*.proto`                                    | `protobuf.md` — Protocol Buffers 통신 호환성.                                    |
| `**/*.po`                                       | `po.md` — gettext 번역 원본 카탈로그.                                            |
| `**/*.pot`                                      | `pot.md` — gettext 템플릿 파일.                                                  |
| `**/*.{graphql,gql}`                            | `graphql.md` — GraphQL 스키마와 오퍼레이션.                                      |
| `**/*.prisma`                                   | `prisma.md` — Prisma 스키마.                                                     |
| `**/*.jl`                                       | `julia.md` — Julia 소스.                                                         |
| `**/*.R`                                        | `r.md`                                                                           |
| `**/*.{tf,tofu,hcl,tfvars}`                     | `terraform.md` — Terraform / HCL.                                                |
| `**/*.bicep`                                    | `bicep.md` — Bicep(Azure) 템플릿.                                                |
| `**/*.dhall` | `dhall.md` — Dhall 설정 언어. |
| `**/*.nix`                          | `nix.md` — Nix 식과 flake.                                                         |
| `**/*.{hs,lhs}`                     | `haskell.md` — Haskell 소스.                                                       |
| `**/*.{nim,nims,nimble}`            | `nim.md` — Nim 소스와 패키지 매니페스트.                                                    |
| `**/*.swift`                        | `swift.md` — Swift 소스.                                                           |
| `**/*.nu`                                       | `nushell.md` — Nushell 스크립트.                                                 |
| `**/*.elm`                                      | `elm.md` — Elm 소스.                                                             |
| `**/*.{jsonnet,libsonnet}`                      | `jsonnet.md` — Jsonnet 설정 템플릿과 라이브러리.                                 |
| `**/*.zig`                          | `zig.md` — Zig 소스.                                                               |
| `**/*.thrift`                                   | `thrift.md` — Apache Thrift IDL 통신 호환성.                                     |
| `**/*.{bzl,bazel,star}`, `**/{BUILD,WORKSPACE}` | `starlark.md` — Starlark 및 Bazel 빌드, 매크로, 규칙 설계.                       |
| `**/*.capnp`                                    | `capnp.md` — Cap'n Proto 스키마 통신 호환성.                                     |
| `**/*.{ml,mli}`                     | `ocaml.md` — OCaml 소스.                                                           |
| `**/*.{re,rei}`                     | `ocaml.md` — ReasonML 소스.                                                        |
| `**/*.{v,sv,vh}`                                | `verilog.md` — Verilog 및 SystemVerilog RTL.                                     |
| `**/*.{vhd,vhdl}`                               | `vhdl.md` — VHDL RTL.                                                            |
| `**/*.m`                                        | `matlab.md`(또는 [내용 탐지](#content-sniffing-for-m-files)로 `objc.md`)         |
| `**/*.mm`                                       | `objc.md` — Objective-C++ 소스.                                                  |
| `**/*.sol`                                      | `solidity.md` — Solidity 스마트 컨트랙트.                                        |
| `**/*.vy`                                       | `vyper.md` — Vyper 스마트 컨트랙트.                                              |
| `**/*.rego`                                     | `rego.md` — Rego 정책 (OPA).                                                     |
| `**/*.{glsl,hlsl,wgsl,metal}`                   | `shader.md` — GLSL, HLSL, WGSL 및 Metal 셰이더.                                  |
| `**/*.{ps1,psm1,psd1}`                          | `powershell.md` — PowerShell 스크립트, 모듈 및 데이터/매니페스트 파일.           |
| `**/*.{clj,cljs,cljc,edn}`                      | `clojure.md` — Clojure / ClojureScript 소스 코드 및 EDN 데이터. |
| `**/*.sql`                                      | `sql.md` — SQL 마이그레이션 및 쿼리. |
| _(대체값)_                                      | `default.md`                                                                     |

### `.m` 파일의 내용 탐지 {#content-sniffing-for-m-files}

`.m`은 MATLAB과 Objective-C가 함께 씁니다. OCR은 파일의 첫 비어 있지 않은 줄을 살펴
둘을 구분합니다. Objective-C처럼 보이면(예: `#import`, `@implementation`, C 형식
주석) `matlab.md` 대신 `objc.md`를 씁니다. 내용을 읽을 수 없으면 `matlab.md`로
넘어갑니다.

내용에 관계없이 `.m` 파일에 같은 규칙을 적용하려면 `**/*.m`에 프로젝트 규칙을 지정하세요.

</details>

[코드 리뷰](../review/) · [요구사항에 따른 리뷰](../reviewing-requirements/) · [FAQ](../faq/)
