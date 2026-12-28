---
title: レビュールール
---

リポジトリのルートに `.opencodereview/rule.json` を作成します。この例は生成コードを除外し、Go の組み込みルールに API チェックを追加します。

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

最初に一致する `rules[].path` が適用されます。既定では組み込みルールを置き換えます。両方使うには `merge_system_rule: true` にします。パスのルールは確認内容を決めるもので、対象の選択には使いません。

## どのルールが有効かを確認する: `ocr rules check`

```bash
ocr rules check src/api/user.go
```

モデルを呼び出さずに対象ファイルと除外理由を確認できます。

```bash
ocr review --preview
```

## ファイルがどのようにフィルタリングされるか {#how-files-are-filtered}

除外には `exclude` を使います。`include` は許可リストではなく、拡張子や既定パスで除外されたファイルを追加します。他のファイルを除外せず、`exclude` や機密パス保護も上書きしません。

```json
{ "include": ["**/*.test.ts"] }
```

| 理由 | 修正方法 |
|---|---|
| **`binary`** | 対処不要——バイナリファイルにはレビュー可能なテキストがありません。 |
| **`secret_exclude`** | 対応は不要です。`.env`、`id_rsa`、`.netrc` などの認証情報パスは、`include` に一致してもレビュー対象にはなりません。 |
| **`user_exclude`** | あなたの `exclude` リストからそのパターンを削除してください。 |
| **`unsupported_ext`** | ホワイトリストゲートを回避するため、拡張子を `include` リストに追加してください。 |
| **`default_path`** | ファイルを `include` に追加してください——組み込みのテストファイル除外パターンを上書きします。 |
| **`provider_directory`** | 対応は不要です。`vendor/` や `node_modules/` などの provider ディレクトリは、`include` に一致してもレビュー対象にはなりません。 |
| **`gitignore`** | リポジトリの `.gitignore` がこのファイルに一致しています。`include` で上書きすることはできないため、レビューしたい場合はパターンを削除するか範囲を狭めてください。コミットおよび範囲のレビューでは追跡済みのファイルも一致するため、ルールを追加する前にコミットされたファイルも除外されます。ワークスペースモードでは、追跡済みファイルの変更に `.gitignore` は適用されません。 |
| **`deleted`** | 対処不要——レビュー対象の新しい内容がありません。 |
| **`too_large`** | diff だけで `max_tokens` の 80% を超えています。`--max-tokens`（または保存された `max_tokens`）を引き上げるか、変更をより小さな commit に分割してください。 |
| **`empty`** | 対処不要——`ocr scan` は空の `__init__.py` のような中身のないファイルをスキップします。 |

## 優先順位チェーン

OCR は**4 層の優先順位チェーン**でルールを解決します。各ファイルパスについて、層を順に試し、最初に一致したパターンが有効になります。

| 優先順位  | 出所               | パス                                  | 説明                                                     |
| --------- | ------------------ | ------------------------------------- | -------------------------------------------------------- |
| 1（最高） | `--rule` 引数      | ユーザー指定                          | CLI による上書き。指定されている限り常に有効になります。 |
| 2         | プロジェクト設定   | `<repoDir>/.opencodereview/rule.json` | プロジェクトレベルのルール。安全に commit できます。     |
| 3         | グローバル設定     | `~/.opencodereview/rule.json`         | ユーザーレベルの好み。                                   |
| 4（最低） | システムデフォルト | 埋め込み `system_rules.json`          | 一般的な言語をカバーする組み込みルール。                 |

より高い優先順位の層のファイルが存在しない場合は静かにスキップされます。エラーではありません。したがって `.opencodereview/rule.json` を一度も追加していないプロジェクトは、そのままグローバル / システム層に落ちます。

システム層は**常に**存在するため（バイナリに同梱）、必ず*何らかの*ルールが解決されます。

### glob の機能

OCR は [`bmatcuk/doublestar/v4`](https://pkg.go.dev/github.com/bmatcuk/doublestar/v4) でマッチングを行います:

- `*`: `/` 以外の任意の文字に一致します。
- `**`: ディレクトリ境界をまたいで一致します（`src/**/*.go` は任意の深さをカバー）。
- `{a,b,c}`: 波括弧の展開。`*.{ts,tsx,js,jsx}` は 4 つのパターンに展開され、順に一致が試されます。
- `?`: 単一の文字に一致します。
- `[abc]`: 文字クラス。

> パターンマッチングは**大文字小文字を区別しません**（マッチング前にファイルパスは小文字化されます）。確信が持てないときは `ocr rules check <path>` で確認してください。

### PR ごとの上書き

```bash
ocr review --rule ./.review-rules-only-for-this-pr.json
```

プロジェクト層とグローバル層の両方を同時にバイパスします。単一の PR が完全に異なるレビューチェックリスト（例: セキュリティレビューのみ）を必要とするときに便利です。

### グローバルな個人設定

`~/.opencodereview/rule.json` に置くと、自分のマシン上のすべてのリポジトリが継承します:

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

### 組み込みのシークレットパス {#built-in-secret-paths}

組み込みのシークレットパスはレビューされません（
[`internal/config/allowlist/default_secret_patterns.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/default_secret_patterns.json)
を参照）:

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

また、`.env` と `.env.*` の各変種（`.env.example`、`.env.sample`、`.env.template` を除く）もシークレットパスとして扱われます。

### デフォルトパスの除外

<details>
<summary>default_exclude_patterns.json</summary>

組み込みの除外リスト（[`internal/config/allowlist/default_exclude_patterns.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/default_exclude_patterns.json) を参照）には、テストファイル、テストフィクスチャ、スナップショット、生成コード、依存関係、キャッシュ、ビルド成果物が含まれます。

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

`**/build/**` と `**/bin/**` は意図的に含めていません。手書きのソースをそこに置くプロジェクトが多いためです。

同じディレクトリは、より早い [`internal/diff/git.go`](https://github.com/alibaba/open-code-review/blob/main/internal/diff/git.go) の diff 層でもフィルタリングされます。このリストはパスの接頭辞で照合するため、**リポジトリルート**のディレクトリしか捕捉しません。`vendor/pkg/x.go` はファイルごとのフィルタに届かず `provider_directory` として報告され、`api/vendor/pkg/x.go` は届いて `default_path` で除外されます。`include` ルールで戻せるのは後者だけです。

上記いずれかのパターンに一致するファイルを**レビューする**には、それをユーザー `include` リストに追加してください。それが default-path ゲート（拡張子が組み込みの許可リストにない場合は `unsupported_ext` ゲートも）を上書きします。

</details>

## ファイルごとのルール解決

<details>
<summary>パターン別の組み込みルール</summary>

| パターン                                        | ルールドキュメント                                                                              |
| ----------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| `**/*.properties`                               | `properties.md`: i18n / 設定ファイル。                                                          |
| `**/*{mapper,dao}*.xml`                         | `mapper_dao_xml.md`: MyBatis 形式の mapper SQL。                                                |
| `**/pom.xml`                                    | `pom_xml.md`: Maven 依存関係。                                                                  |
| `**/build.gradle`                               | `build_gradle.md`: Gradle 依存関係。                                                            |
| `**/package.json`                               | `package_json.md`: NPM 依存関係 / スクリプト。                                                  |
| `**/Cargo.toml`                                 | `cargo_toml.md`: Rust manifest。                                                                |
| `**/Move.toml` | `move_toml.md`: Move package manifest。 |
| `**/*.move` | `move.md`: Move ソースコード。 |
| `**/composer.json`                              | `composer_json.md`: Composer の依存関係、自動読み込み、スクリプト、プラグイン、パッケージ設定。 |
| `**/*.{json,json5,jsonc}`                       | `json.md`: 汎用 JSON（`.json5` と `.jsonc` にも一致）。 |
| `.github/workflows/**/*.{yaml,yml}`             | `github_workflows.md`: GitHub Actions ワークフロー YAML。                                       |
| `.github/**/*.{yaml,yml}`                       | `github_config.md`: その他の `.github` 設定 YAML。                                              |
| `**/*.{yaml,yml}`                               | `yaml.md`                                                                                       |
| `**/*.java`                                     | `java.md`                                                                                       |
| `**/*.go`                                       | `go.md`: Go ソースコード。                                                                      |
| `**/*.{ftl,ftlh,ftlx}`                          | `freemarker.md`: FreeMarker テンプレート（SSTI / XSS / null 処理）。                            |
| `**/*.{hbs,mustache}`                           | `handlebars_mustache.md`: Handlebars / Mustache テンプレート。                                  |
| `**/*.{jinja2,j2}`                              | `jinja.md`: Jinja テンプレート                                                                  |
| `**/*.tera`                                     | `tera.md`: Tera テンプレート                                                                    |
| `**/*.pug`                          | `pug.md`: Pug テンプレート。                                                                    |
| `**/*.{ejs,liquid,njk}`                         | `ejs_liquid_njk.md`: EJS / Liquid / Nunjucks テンプレート（SSTI / XSS / エスケープ）。 |
| `**/*.{haml,slim}`                              | `haml_slim.md`: HAML / Slim テンプレート（SSTI / XSS / エスケープ / インデント意味論）。 |
| `**/*.erb`                                      | `erb.md`: ERB テンプレート（SSTI / XSS / エスケープ / 空白と出力構造）。 |
| `**/*.ets`                                      | `arkts.md`: ArkTS / HarmonyOS。                                                                 |
| `**/*.astro`                                    | `astro.md`: Astro コンポーネントと islands。                                                    |
| `**/*.{ts,js,tsx,jsx,mjs,cjs,mts,cts}`          | `ts_js_tsx_jsx.md`                                                                              |
| `**/*.{kt,kts}`                                 | `kotlin.md`                                                                                     |
| `**/*.scala`                                    | `scala.md` |
| `**/*.{fs,fsi,fsx}`                             | `fsharp.md`: F# の実装、シグネチャ、スクリプトファイル。                                        |
| `**/*.cs`                                       | `csharp.md`: C# のソースファイル。 |
| `**/*.rs`                                       | `rust.md`                                                                                       |
| `**/*.{cpp,cc,cxx,hpp,hxx}`                     | `cpp.md`                                                                                        |
| `**/*.c`                                        | `c.md`                                                                                          |
| `**/*.{cu,cuh}`                                 | `cuda_hip.md`：CUDA カーネルとヘッダー。                                                        |
| `**/*.hip`                                      | `cuda_hip.md`：HIP（AMD ROCm）カーネル。                                                        |
| `**/*.{py,pyi,ipynb}`                           | `python.md`: Python ソースコード。                                                              |
| `**/*.{rb,rake}`, `**/*.gemspec`, `**/{Gemfile,Rakefile}` | `ruby.md`: Ruby のソース、Rake タスク、gemspec、Gemfile、Rakefile。 |
| `**/*.{php,phtml}`                              | `php.md`: PHP ソースと PHP テンプレート。                                                       |
| `**/*.proto`                                    | `protobuf.md`: Protocol Buffers のワイヤ互換性。                                                |
| `**/*.po`                                       | `po.md`: gettext 翻訳ソースカタログ。                                                           |
| `**/*.pot`                                      | `pot.md`: gettext テンプレートファイル。                                                        |
| `**/*.{graphql,gql}`                            | `graphql.md`: GraphQL スキーマと操作。                                                          |
| `**/*.prisma`                                   | `prisma.md`: Prisma スキーマ。                                                                  |
| `**/*.jl`                                       | `julia.md`: Julia ソースコード。                                                                |
| `**/*.R`                                        | `r.md`                                                                                          |
| `**/*.{tf,tofu,hcl,tfvars}`                     | `terraform.md`: Terraform / HCL。                                                               |
| `**/*.bicep`                                    | `bicep.md`: Bicep（Azure）テンプレート。                                                        |
| `**/*.dhall` | `dhall.md`: Dhall 設定言語。 |
| `**/*.nix`                          | `nix.md`: Nix 式と flake。                                                                  |
| `**/*.{hs,lhs}`                     | `haskell.md`: Haskell ソースコード。                                                            |
| `**/*.{nim,nims,nimble}`            | `nim.md`: Nim ソースコードとパッケージマニフェスト。                                                        |
| `**/*.swift`                        | `swift.md`: Swift ソースコード。                                                                |
| `**/*.nu`                                       | `nushell.md`: Nushell スクリプト。                                                              |
| `**/*.elm`                                      | `elm.md` - Elm ソースコード。                                                                   |
| `**/*.{jsonnet,libsonnet}`                      | `jsonnet.md`: Jsonnet の設定テンプレートとライブラリ。                                          |
| `**/*.zig`                          | `zig.md`: Zig ソースコード。                                                                    |
| `**/*.thrift`                                   | `thrift.md`: Apache Thrift IDL のワイヤ互換性。                                                 |
| `**/*.{bzl,bazel,star}`, `**/{BUILD,WORKSPACE}` | `starlark.md`: Starlark と Bazel のビルド、マクロ、ルールの設計。                               |
| `**/*.capnp`                                    | `capnp.md`: Cap'n Proto スキーマのワイヤ互換性。                                                |
| `**/*.{ml,mli}`                     | `ocaml.md`: OCaml ソースコード。                                                                |
| `**/*.{re,rei}`                     | `ocaml.md`: ReasonML ソースコード。                                                             |
| `**/*.{v,sv,vh}`                                | `verilog.md`: Verilog および SystemVerilog の RTL。                                             |
| `**/*.{vhd,vhdl}`                               | `vhdl.md`: VHDL の RTL。                                                                        |
| `**/*.m`                                        | `matlab.md`（または[コンテンツスニッフィング](#content-sniffing-for-m-files)により `objc.md`）  |
| `**/*.mm`                                       | `objc.md`: Objective-C++ ソースコード。                                                         |
| `**/*.sol`                                      | `solidity.md`: Solidity スマートコントラクト。                                                  |
| `**/*.vy`                                       | `vyper.md`: Vyper スマートコントラクト。                                                        |
| `**/*.rego`                                     | `rego.md`: Rego ポリシー（OPA）。                                                               |
| `**/*.{glsl,hlsl,wgsl,metal}`                   | `shader.md` - GLSL、HLSL、WGSL、Metal シェーダー。                                              |
| `**/*.{ps1,psm1,psd1}`                          | `powershell.md`: PowerShell スクリプト、モジュール、データ／マニフェストファイル。              |
| `**/*.{clj,cljs,cljc,edn}`                      | `clojure.md`: Clojure / ClojureScript ソースコードと EDN データ。 |
| `**/*.sql`                                      | `sql.md`: SQL マイグレーションとクエリ。 |
| _(fallback)_                                    | `default.md`                                                                                    |

### `.m` ファイルのコンテンツスニッフィング {#content-sniffing-for-m-files}

`.m` は MATLAB と Objective-C で共有されています。OCR はファイルの先頭の空でない
行を覗き見して区別します: Objective-C らしい内容（例: `#import`、
`@implementation`、C スタイルコメント）であれば `matlab.md` の代わりに `objc.md`
を使用します。コンテンツを読み取れない場合は `matlab.md` にフォールバックします。

> **安定性に関する注意。** スニッフィングのヒューリスティックは OCR のバージョン間
> で変更される可能性があります。確定的な `.m` ルーティングが必要な場合は、`.m`
> パスに明示的なプロジェクトレベルのルールを設定してください——プロジェクトルールは
> 常にシステム層より優先されます。

</details>

[コードレビュー](../review/) · [要件に基づくレビュー](../reviewing-requirements/) · [FAQ](../faq/)
