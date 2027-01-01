---
title: İnceleme kuralları
---

Depo kökünde `.opencodereview/rule.json` oluşturun. Bu örnek üretilen kodu atlar ve yerleşik Go kurallarına API denetimi ekler.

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

İlk eşleşen `rules[].path` geçerlidir. Varsayılan olarak yerleşik kuralın yerini alır. İkisini de korumak için `merge_system_rule: true` kullanın. Yol kuralı dosya seçimini değil neyin denetleneceğini belirler.

## Hangi kuralın seçildiğini görme: `ocr rules check` {#inspecting-which-rule-wins-ocr-rules-check}

```bash
ocr rules check src/api/user.go
```

Modeli çağırmadan seçilen dosyaları ve hariç tutma nedenlerini görün:

```bash
ocr review --preview
```

## Dosyalar nasıl filtrelenir? {#how-files-are-filtered}

Dosya atlamak için `exclude` kullanın. `include` bir izin listesi değildir. Uzantı veya varsayılan yol nedeniyle atlanan dosyaları ekler, diğerlerini çıkarmaz ve `exclude` ya da gizli yol korumasını geçersiz kılmaz.

```json
{ "include": ["**/*.test.ts"] }
```

| Neden | Çözüm |
|---|---|
| **`binary`** | İşlem gerekmez; ikili dosyada incelenebilir metin yoktur. |
| **`secret_exclude`** | İşlem gerekmez; `.env`, `id_rsa` ve `.netrc` gibi kimlik bilgisi dosyaları bir `include` kalıbıyla eşleşse bile incelemeye alınmaz. |
| **`user_exclude`** | Deseni `exclude` listesinden kaldırın. |
| **`unsupported_ext`** | İzin listesi kontrolünü aşmak için uzantıyı `include` listesine ekleyin. |
| **`default_path`** | Test veya üretilmiş kod gibi bir varsayılan dışlama kalıbı eşleşti. İncelemek için yolu `include` listesine ekleyin. |
| **`provider_directory`** | Depo kökündeki `vendor/` ve `node_modules/` gibi dizinler diff alınırken atlanır. `include` bunu değiştiremez. |
| **`gitignore`** | Deponun `.gitignore` dosyası bu dosyayla eşleşiyor ve bir `include` kuralı bunu geçersiz kılamaz. Dosyanın incelenmesi gerekiyorsa kalıbı kaldırın veya daraltın. Commit ve aralık incelemelerinde izlenen dosyalar da eşleşir, bu yüzden kural eklenmeden önce commit edilmiş bir dosya yine dışlanır. Çalışma alanı modunda izlenen dosyalardaki değişikliklere `.gitignore` uygulanmaz. |
| **`deleted`** | İncelenecek yeni içerik yoktur. |
| **`unchanged`** | Yalnızca dosyanın adı veya modu değiştiyse ya da eklenen dosya boşsa incelenecek satır yoktur. |
| **`too_large`** | Fark tek başına `max_tokens` değerinin %80'ini aşar. `--max-tokens` veya kayıtlı `max_tokens` değerini artırın ya da değişikliği küçük commit'lere bölün. |
| **`snapshot_size_limit`** | 8 MiB'tan büyük izlenmeyen dosya çalışma alanı anlık görüntüsüne alınmadı. Dosyayı bölün veya dosyayı içeren commit'i inceleyin. |
| **`empty`** | İşlem gerekmez; `ocr scan`, boş bir `__init__.py` gibi içeriği olmayan dosyaları atlar. |

## Öncelik sırası {#priority-chain}

OCR, kuralları **dört katmanlı bir öncelik sırasına** göre çözümler. Her dosya yolu için katmanlar sırayla denenir; ilk eşleşen kalıp kullanılır.

| Öncelik | Kaynak | Yol | Açıklama |
| --- | --- | --- | --- |
| 1 (en yüksek) | `--rule` seçeneği | Kullanıcının belirttiği yol | Komut satırından verilen kurallar önceliklidir. |
| 2 | Proje yapılandırması | `<repoDir>/.opencodereview/rule.json` | Projeye özgü kurallar; depoya eklenebilir. |
| 3 | Genel yapılandırma | `~/.opencodereview/rule.json` | Kullanıcının tüm projeleri için tercihleri. |
| 4 (en düşük) | Sistem varsayılanı | Gömülü `system_rules.json` | Yaygın diller için yerleşik kurallar. |

Daha yüksek öncelikli katmanın dosyası yoksa hata verilmeden atlanır. `.opencodereview/rule.json` eklenmemiş bir projede genel ve sistem katmanları kullanılır. Sistem katmanı çalıştırılabilir dosyaya gömülü olduğundan **her zaman** vardır; dolayısıyla her zaman bir kural çözümlenir.

### Glob özellikleri {#glob-features}

OCR, eşleştirme için [`bmatcuk/doublestar/v4`](https://pkg.go.dev/github.com/bmatcuk/doublestar/v4) kullanır:

- `*` — `/` dışındaki karakterlerle eşleşir.
- `**` — Dizin sınırlarını aşar; `src/**/*.go` her derinliği kapsar.
- `{a,b,c}` — Süslü parantez açılımı. `*.{ts,tsx,js,jsx}` dört kalıba açılır ve sırayla denenir.
- `?` — Tek karakterle eşleşir.
- `[abc]` — Karakter sınıfıdır.

> Eşleştirme **büyük/küçük harfe duyarsızdır**; dosya yolu önce küçük harfe dönüştürülür. Emin değilseniz `ocr rules check <path>` ile doğrulayın.

### PR'a özel kural kullanma {#per-pr-override}

```bash
ocr review --rule ./.review-rules-only-for-this-pr.json
```

Proje ve genel katmanları atlar. Tek bir PR için farklı bir kontrol listesi gerektiğinde (ör. yalnızca güvenlik incelemesi) kullanışlıdır.

### Genel kişisel tercihler {#global-personal-preferences}

Makinenizdeki tüm depoların kullanması için `~/.opencodereview/rule.json` dosyasına yazın:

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

### Yerleşik gizli dosya yolları {#built-in-secret-paths}

Yerleşik gizli dosya yolları incelenmez ([`internal/config/allowlist/default_secret_patterns.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/default_secret_patterns.json)):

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

`.env` ve tüm `.env.*` çeşitleri de gizli dosya yolu sayılır. `.env.example`, `.env.sample` ve `.env.template` şablonları bunun dışındadır.

### Varsayılan yol dışlamaları {#default-path-exclusions}

<details>
<summary>default_exclude_patterns.json</summary>

[Yerleşik dışlama listesi](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/default_exclude_patterns.json) test dosyalarını, test verilerini, anlık görüntüleri, üretilmiş kodu, bağımlılıkları, önbellekleri ve derleme çıktılarını kapsar:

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

Bu desenler büyük/küçük harf ayrımı gözetmeden eşleşir, tek bir farkla: desenin dosya adı kısmı `*` ve ardından büyük harfle başlayan bir sözcükten oluşuyorsa (`**/*Test.java`, `**/*Tests.swift`, `**/*Spec.hs`), o sözcüğün dosya adında yeni bir sözcük olarak başlaması gerekir. `FooTest.java`, `FooTEST.java`, `foo_test.java` dışlanır; `Contest.java`, `Latest.swift`, `Aspec.hs` incelemede kalır.

`**/build/**` ve `**/bin/**` özellikle dışlanmaz; projeler bu dizinlerde elle yazılmış kaynak dosyalar da bulundurur.

Örneğin `vendor/pkg/x.go` için `provider_directory`, `api/vendor/pkg/x.go` için `default_path` geçerlidir. Yalnızca ikinci dosya `include` ile incelemeye alınabilir.

</details>

## Dosya bazında kural çözümleme {#rule-resolution-per-file}

<details>
<summary>Dosya desenine göre yerleşik kurallar</summary>

| Kalıp                                         | Kural belgesi                                                                                              |
| ----------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `**/*.properties`                               | `properties.md` — i18n / yapılandırma dosyaları.                                                         |
| `**/*{mapper,dao}*.xml`                         | `mapper_dao_xml.md` — MyBatis biçiminde eşleyici SQL.                                                       |
| `**/pom.xml`                                    | `pom_xml.md` — Maven bağımlılıkları.                                                                    |
| `**/build.gradle`                               | `build_gradle.md` — Gradle bağımlılıkları.                                                              |
| `**/package.json`                               | `package_json.md` — NPM bağımlılıkları / betikleri.                                                       |
| `**/Cargo.toml`                                 | `cargo_toml.md` — Rust bildirimi.                                                                      |
| `**/Move.toml` | `move_toml.md` — Move paket bildirimi. |
| `**/*.move` | `move.md` — Move kaynak kodu. |
| `**/composer.json`                              | `composer_json.md` — Composer bağımlılıkları, otomatik yükleme, betikler, eklentiler ve paket yapılandırması. |
| `**/*.{json,json5,jsonc}`                       | `json.md` — genel JSON (`.json5` ve `.jsonc` ile de eşleşir). |
| `.github/workflows/**/*.{yaml,yml}`             | `github_workflows.md` — GitHub Actions iş akışı YAML dosyaları.                                                 |
| `.github/**/*.{yaml,yml}`                       | `github_config.md` — diğer `.github` yapılandırma YAML dosyaları.                                                     |
| `**/*.{yaml,yml}`                               | `yaml.md`                                                                                             |
| `**/*.java`                                     | `java.md`                                                                                             |
| `**/*.go`                                       | `go.md` — Go kaynak kodu.                                                                                  |
| `**/*.{ftl,ftlh,ftlx}`                          | `freemarker.md` — FreeMarker şablonları (SSTI / XSS / null işleme).                                  |
| `**/*.{hbs,mustache}`                           | `handlebars_mustache.md` — Handlebars ve Mustache şablonları.                                         |
| `**/*.{jinja2,j2}`                              | `jinja.md` — Jinja şablonları                                                                          |
| `**/*.tera`                                     | `tera.md` — Tera şablonları                                                                            |
| `**/*.pug`                          | `pug.md` — Pug şablonları.                                                                             |
| `**/*.{ejs,liquid,njk}`                         | `ejs_liquid_njk.md` — EJS, Liquid ve Nunjucks şablonları (SSTI / XSS / kaçışlama). |
| `**/*.{haml,slim}`                              | `haml_slim.md` — HAML ve Slim şablonları (SSTI / XSS / kaçışlama / girinti anlamı). |
| `**/*.erb`                                      | `erb.md` — ERB şablonları (SSTI / XSS / kaçışlama / boşluk ve çıktı yapısı). |
| `**/*.ets`                                      | `arkts.md` — ArkTS / HarmonyOS.                                                                       |
| `**/*.astro`                                    | `astro.md` — Astro bileşenleri ve adaları.                                                            |
| `**/*.{ts,js,tsx,jsx,mjs,cjs,mts,cts}`          | `ts_js_tsx_jsx.md`                                                                                    |
| `**/*.{kt,kts}`                                 | `kotlin.md`                                                                                           |
| `**/*.scala`                                    | `scala.md` |
| `**/*.{fs,fsi,fsx}`                             | `fsharp.md` — F# uygulama, imza ve betik dosyaları.                                         |
| `**/*.cs`                                       | `csharp.md` — C# kaynak dosyaları. |
| `**/*.rs`                                       | `rust.md`                                                                                             |
| `**/*.{cpp,cc,cxx,hpp,hxx}`                     | `cpp.md`                                                                                              |
| `**/*.c`                                        | `c.md`                                                                                                |
| `**/*.{cu,cuh}`                                 | `cuda_hip.md` — CUDA çekirdekleri ve başlık dosyaları. |
| `**/*.hip`                                      | `cuda_hip.md` — HIP (AMD ROCm) çekirdekleri. |
| `**/*.{py,pyi,ipynb}`                           | `python.md` — Python kaynak kodu.                                                                          |
| `**/*.{rb,rake}`, `**/*.gemspec`, `**/{Gemfile,Rakefile}` | `ruby.md` — Ruby kaynak kodu, Rake görevleri, gemspec, Gemfile ve Rakefile dosyaları. |
| `**/*.{php,phtml}`                              | `php.md` — PHP kaynak kodu ve şablonları.                                                              |
| `**/*.proto`                                    | `protobuf.md` — Protocol Buffers aktarım biçimi uyumluluğu.                                                  |
| `**/*.po`                                       | `po.md` — gettext çeviri kaynak katalogları.                                                        |
| `**/*.pot`                                      | `pot.md` — gettext şablon dosyaları.                                                                    |
| `**/*.{graphql,gql}`                            | `graphql.md` — GraphQL şeması ve işlemleri.                                                         |
| `**/*.prisma`                                   | `prisma.md` — Prisma şeması.                                                                          |
| `**/*.jl`                                       | `julia.md` — Julia kaynak kodu.                                                                            |
| `**/*.R`                                        | `r.md`                                                                                                |
| `**/*.{tf,tofu,hcl,tfvars}`                     | `terraform.md` — Terraform / HCL.                                                                     |
| `**/*.bicep`                                    | `bicep.md` — Bicep (Azure) şablonları.                                                                 |
| `**/*.dhall`                                    | `dhall.md` — Dhall yapılandırma dili. |
| `**/*.nix`                          | `nix.md` — Nix ifadeleri ve flake dosyaları.                                                                |
| `**/*.{hs,lhs}`                     | `haskell.md` — Haskell kaynak kodu.                                                                        |
| `**/*.{nim,nims,nimble}`            | `nim.md` — Nim kaynak kodu ve paket bildirimleri.                                                          |
| `**/*.swift`                        | `swift.md` — Swift kaynak kodu.                                                                            |
| `**/*.nu`                                       | `nushell.md` — Nushell betikleri.                                                                       |
| `**/*.elm`                                      | `elm.md` - Elm kaynak kodu.                                                                                |
| `**/*.{jsonnet,libsonnet}`                      | `jsonnet.md` — Jsonnet yapılandırma şablonları ve kitaplıkları.                                         |
| `**/*.zig`                          | `zig.md` — Zig kaynak kodu.                                                                                |
| `**/*.thrift`                                   | `thrift.md` — Apache Thrift IDL aktarım biçimi uyumluluğu.                                                   |
| `**/*.{bzl,bazel,star}`, `**/{BUILD,WORKSPACE}` | `starlark.md` — Starlark ve Bazel derleme, makro ve kural tasarımı.                                     |
| `**/*.capnp`                                    | `capnp.md` — Cap'n Proto şeması aktarım biçimi uyumluluğu.                                                   |
| `**/*.{ml,mli}`                     | `ocaml.md` — OCaml kaynak kodu.                                                                            |
| `**/*.{re,rei}`                     | `ocaml.md` — ReasonML kaynak kodu.                                                                         |
| `**/*.{v,sv,vh}`                                | `verilog.md` — Verilog ve SystemVerilog RTL.                                                         |
| `**/*.{vhd,vhdl}`                               | `vhdl.md` — VHDL RTL.                                                                                 |
| `**/*.m`                                        | `matlab.md` (veya [içerikten dil belirleme](#content-sniffing-for-m-files) ile `objc.md`)                      |
| `**/*.mm`                                       | `objc.md` — Objective-C++ kaynak kodu.                                                                     |
| `**/*.sol`                                      | `solidity.md` — Solidity akıllı sözleşmeleri.                                                             |
| `**/*.vy`                                       | `vyper.md` — Vyper akıllı sözleşmeleri.                                                                   |
| `**/*.rego`                                     | `rego.md` — Rego ilkeleri (OPA).                                                                        |
| `**/*.{glsl,hlsl,wgsl,metal}`                   | `shader.md` — GLSL, HLSL, WGSL ve Metal gölgelendiricileri.                                                    |
| `**/*.{ps1,psm1,psd1}`                          | `powershell.md` — PowerShell betikleri, modülleri ve veri/bildirim dosyaları.                               |
| `**/*.{clj,cljs,cljc,edn}`                      | `clojure.md` — Clojure / ClojureScript kaynak kodu ve EDN verileri. |
| `**/*.sql`                                      | `sql.md` — SQL geçiş betikleri ve sorguları. |
| _(varsayılan)_                                    | `default.md`                                                                                          |

### `.m` dosyalarında içerikten dil belirleme {#content-sniffing-for-m-files}

`.m` uzantısı MATLAB ve Objective-C tarafından paylaşılır. OCR, dosyanın boş olmayan ilk satırına bakar. Objective-C'ye benziyorsa (ör. `#import`, `@implementation` veya C biçiminde yorum) `matlab.md` yerine `objc.md` kullanılır. İçerik okunamazsa `matlab.md` kullanılır.

İçerikten bağımsız olarak `.m` dosyalarına aynı kuralı uygulamak için `**/*.m` için bir proje kuralı tanımlayın.

</details>

[Kod incelemesi](../review/) · [Gereksinimlere göre inceleme](../reviewing-requirements/) · [Sık sorulan sorular](../faq/)
