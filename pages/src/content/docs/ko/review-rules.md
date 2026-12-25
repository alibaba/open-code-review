---
title: 리뷰 규칙
sidebar:
  order: 7
---

규칙은 OCR이 파일을 리뷰할 때 **무엇에 집중할지** 알려 줍니다. 세 계층의 JSON 파일에
들어 있고, 여기에 바이너리에 내장된 시스템 기본값이 더해집니다.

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

## 규칙 파일 형식 (1~3계층) {#rule-file-format-layers-1-3}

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

서로 독립적인 필드 세 개가 있습니다.

- `include` — 선택. 내장 기본 제외 패턴(아래에서 설명하는 테스트 파일 제외)과
  **확장자 허용 목록**을 _건너뛰는_ glob 패턴입니다. 화이트리스트가 아닙니다. 어떤
  `include` 패턴에도 걸리지 않은 파일도 `unsupported_ext`와 `default_path` 검사를
  계속 거치며 리뷰될 수 있습니다.
- `exclude` — 선택. OCR이 리뷰하면 _안 되는_ 파일의 glob 패턴입니다. 사용자 설정 필터 안에서
  가장 높은 우선순위를 가집니다.
- `rules` — `{path, rule}` 항목의 배열이며 **선언 순서대로** 평가합니다. 파일에
  처음 일치하는 `path`가 그 파일을 리뷰할 때 OCR이 모델에 보낼 프롬프트를 정합니다.

`include`는 내장 허용 목록에 없는 확장자를 리뷰 대상으로 만드는 방법이기도 합니다.
예를 들어 코드와 함께 변경되는 Markdown 계약 문서가 그렇습니다:

```json
{
  "include": ["**/*.md"]
}
```

패턴에 일치하는 파일은 `unsupported_ext` 게이트를 건너뛰고, 패턴 밖의 파일은
평소의 검사를 그대로 받습니다. `rules[].path`는 파일 포함 필터가 아니라 그
파일에 어떤 규칙 텍스트를 적용할지 고르는 필드입니다.

각 `rules` 항목은 세 번째 선택 필드도 받습니다.

- `merge_system_rule` — 선택, 기본값 `false`. `false`(기본값)면 일치한 항목이 그
  파일의 내장 시스템 규칙을 **대체**합니다. `true`면 일치한 시스템 규칙이 유지되고
  사용자 규칙과 **합쳐**집니다.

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

이 항목을 두면 `ocr rules check src/main/java/com/example/UserService.java`가
두 절반을 모두 보고합니다.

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

합쳐진 결과가 어떻게 만들어지는지 알아둘 점이 두 가지 있습니다.

- **시스템 쪽 절반은 파일마다** 해석됩니다. 실행당 한 번이 아닙니다. 위 항목은
  전역을 덮는 하나지만, `.java` 파일은 `java.md`를, `.py` 파일은 `python.md`를,
  OCR이 인식하지 못하는 확장자는 `default.md`를 받습니다. 따라서 항목 하나로
  확장자를 일일이 나열하지 않고도 어디서나 알맞은 언어 규칙 위에 내 규칙을 얹을 수
  있습니다.
- 어느 쪽이든 비어 있을 수 있습니다. 어떤 파일의 시스템 층이 빈 것으로 해석되면
  내 규칙만 받습니다. 내 규칙 텍스트가 비어 있으면 시스템 규칙만 받습니다. 어느
  경우도 다른 절반이 빈 값으로 대체되지는 않습니다.

이 필드는 사용자 층 세 곳 — `--rule`, 프로젝트의 `.opencodereview/rule.json`,
`~/.opencodereview/rule.json` — 모두에서 읽힙니다. 층 우선순위는 그대로입니다. 처음
일치한 항목이 여전히 이기고, 일치한 층이 여전히 아래 층을 가립니다.

기억해 둘 제약: 합침은 **시스템** 층에만 미칩니다. 내 항목 두 개가 같은 파일에
일치하면 앞선 항목이 여전히 완전히 이깁니다. `merge_system_rule`는 그것들을 서로
합치지 않습니다.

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

## 파일을 걸러내는 방식 {#how-files-are-filtered}

필터는
[`internal/agent/selection.go`](https://github.com/alibaba/open-code-review/blob/main/internal/agent/selection.go)에
있는 여섯 관문 알고리즘입니다. diff마다 OCR이 다음을 묻습니다.

1. **`binary`** — 바이너리 파일인가? 그렇다면 제외.
2. **`secret_exclude`** — 이전 경로나 새 경로가 내장 시크릿 경로 보호 대상인가? 그렇다면 제외. 이 보호는 사용자 규칙보다 먼저 적용되며 `include` 패턴으로 우회할 수 없습니다. 패턴 목록은 아래 [내장 시크릿 경로](#built-in-secret-paths)를 참고하세요.

3. **`user_exclude`** — 경로가 사용자 `exclude` 패턴에 걸리는가? 그렇다면 제외.
4. **`user_include`** — 사용자가 `include`를 정의했다면 경로가 거기 걸리는가?
   걸리면 **바로 통과**합니다(아래 `unsupported_ext`와 `default_path` 관문을
   건너뜁니다).
5. **`unsupported_ext`** — 파일 확장자가
   [허용 목록](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/supported_file_types.json)에
   있는가? 없으면 제외.
6. **`default_path`** — 경로가 내장 테스트 파일 제외 패턴(`**/*_test.go`,
   `**/*.test.{js,jsx,ts,tsx,mts,cts}`, `**/*_spec.rb` 등)에 걸리는가? 그렇다면 제외.

여섯 관문을 모두 통과한 파일이 LLM으로 갑니다. 다만 diff만으로 `max_tokens`의
80%를 넘으면 `selectFiles`가 관문 뒤에서 그 상한을 적용해 `too_large`로
제외합니다. `selectFiles`는 새 경로가 `/dev/null`인 파일도 `deleted`로
표시합니다. 리뷰할 새 내용이 없다는 뜻입니다. 토큰을 쓰지 않고 이 필터의 결과만
보려면 `ocr review --preview`를 쓰세요.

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

같은 디렉터리들은 더 앞선 diff 단계
[`internal/diff/git.go`](https://github.com/alibaba/open-code-review/blob/main/internal/diff/git.go) 에서도 걸러집니다.
이 목록은 경로 접두사로 비교하므로 **저장소 루트**의 디렉터리만 잡습니다.
`vendor/pkg/x.go` 는 파일별 필터까지 오지 않고 `provider_directory` 로
보고되고, `api/vendor/pkg/x.go` 는 도달해서 `default_path` 로 제외됩니다.
`include` 규칙으로 되돌릴 수 있는 것은 후자뿐입니다.

위 패턴 중 하나에 걸리는 파일을 **리뷰하고 싶다면** 사용자 `include` 목록에
넣으세요. `include`가 기본 경로 관문(확장자가 내장 허용 목록에 없다면
`unsupported_ext` 관문도)을 덮어씁니다.

## 파일별 규칙 해석 {#rule-resolution-per-file}

필터가 파일을 리뷰하기로 정하고 나면, OCR은 Agent가 따를 규칙 내용을 고릅니다.

1. `--rule`(커스텀) 계층을 선언 순서대로 확인합니다.
2. `<repo>/.opencodereview/rule.json`을 선언 순서대로 확인합니다.
3. `~/.opencodereview/rule.json`을 선언 순서대로 확인합니다.
4. 내장 시스템 규칙 계층으로 넘어갑니다.

내장 `system_rules.json`의 모든 패턴을 상대적인 대조 순서대로 아래에 정리했습니다.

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

해석된 규칙 본문은 plan과 main 작업 프롬프트에서 `{{system_rule}}` 자리에 들어갑니다.

### `.m` 파일의 내용 탐지 {#content-sniffing-for-m-files}

`.m`은 MATLAB과 Objective-C가 함께 씁니다. OCR은 파일의 첫 비어 있지 않은 줄을 살펴
둘을 구분합니다. Objective-C처럼 보이면(예: `#import`, `@implementation`, C 형식
주석) `matlab.md` 대신 `objc.md`를 씁니다. 내용을 읽을 수 없으면 `matlab.md`로
넘어갑니다.

> **안정성 참고.** 이 탐지 방식은 OCR 버전에 따라 바뀔 수 있습니다. `.m` 경로를
> 확실하게 정해 두고 싶다면 프로젝트 수준 규칙을 명시하세요. 프로젝트 규칙은 언제나
> 시스템 계층보다 우선합니다.

## 어떤 규칙이 이겼는지 확인하기: `ocr rules check` {#inspecting-which-rule-wins-ocr-rules-check}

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

규칙이 예상과 다르게 동작할 때마다 쓰세요. 어느 **계층**의 어떤 **패턴**이 이겼는지
알려 줍니다.

## 레시피 {#recipes}

### 프로젝트 수준: 코딩 표준 강제하기 {#project-level-enforce-a-coding-standard}

`<repo>/.opencodereview/rule.json`으로 저장하고 커밋합니다:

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

### 프로젝트 수준: 생성된 코드는 건너뛰고 src에 집중하기 {#project-level-skip-generated-code-focus-on-src}

```json
{
  "include": ["src/**/*.{ts,tsx,js,jsx}"],
  "exclude": ["**/*.gen.ts", "**/generated/**"]
}
```

`include`를 지정하면 `src/` 안의 파일은 내장 기본 제외 패턴에 걸릴 파일(예: 테스트
파일)이라도 남습니다. `src/` 밖의 파일은 평소대로 확장자와 기본 검사를 거칩니다.
`include`는 건너뛰기이지 화이트리스트가 아닙니다.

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

### 내장 언어 규칙 위에 얹는 전역 보안 규칙

전역 사용자 규칙은 기본적으로 내장 언어별 규칙을 **대체**하므로, `**/*`에 항목을
하나 추가하면 여기저기서 `java.md`, `python.md` 등이 조용히 사라집니다.
`merge_system_rule`를 켜면 둘 다 유지됩니다.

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

모든 저장소에 적용하려면 `~/.opencodereview/rule.json`에, 하나에만 적용하려면
`<repo>/.opencodereview/rule.json`에 저장하세요. 시스템 쪽 절반은 파일마다
해석되므로, 각 언어는 내 규칙과 함께 자기 내장 규칙을 그대로 받습니다. 확장자를
나열할 필요가 없습니다.

전역 파일은 세 사용자 계층 중 **가장 낮은** 계층입니다. `--rule` 또는 프로젝트의
`.opencodereview/rule.json`에 같은 파일에 맞는 항목이 있으면 그 항목이 이겨서
전역 항목은 아예 읽히지 않습니다 — 포괄 항목은 한 곳에만 두세요.

## 관련 문서 {#see-also}

- [CLI 레퍼런스](../cli-reference/) — `ocr review --rule`, `--preview`,
  `ocr rules check`입니다.
- [설정](../configuration/) — 설정 파일 위치와 계층 해석 사슬입니다.
- [아키텍처](../architecture/) — 해석된 규칙이 Agent 프롬프트로 들어가는 과정입니다.
