---
title: Aturan Peninjauan
sidebar:
  order: 7
---

Aturan menentukan **hal yang perlu diperhatikan** OCR saat meninjau setiap berkas. Anda dapat menyimpannya di berkas JSON pada tiga lapisan. OCR juga menyertakan aturan default sistem yang tertanam dalam binari.

## Urutan prioritas {#priority-chain}

OCR menentukan aturan menurut **empat lapisan prioritas**. Untuk setiap path berkas, OCR memeriksa lapisan sesuai urutan ini dan menggunakan pola pertama yang cocok.

| Prioritas | Sumber | Path | Keterangan |
| ----------- | -------------- | ------------------------------------- | ----------------------------------------- |
| 1 (tertinggi) | Flag `--rule` | ditentukan pengguna | Mengganti aturan dari lapisan lain jika disertakan pada CLI. |
| 2 | Konfigurasi proyek | `<repoDir>/.opencodereview/rule.json` | Aturan per proyek yang aman disertakan dalam commit. |
| 3 | Konfigurasi global | `~/.opencodereview/rule.json` | Preferensi pengguna yang berlaku untuk semua proyek. |
| 4 (terendah) | Default sistem | `system_rules.json` yang tertanam | Aturan bawaan untuk bahasa yang umum digunakan. |

Jika berkas pada lapisan yang lebih tinggi tidak ada, OCR melewatinya tanpa melaporkan kesalahan. Proyek tanpa `.opencodereview/rule.json` akan menggunakan lapisan global atau sistem.

Lapisan sistem **selalu** tersedia karena tertanam dalam binari, sehingga OCR selalu mendapatkan _suatu_ aturan.

## Format berkas aturan (lapisan 1–3) {#rule-file-format-layers-1-3}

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

Ada tiga bidang yang berdiri sendiri:

- `include` — opsional. Pola glob yang _melewati_ pola pengecualian bawaan (misalnya pengecualian berkas pengujian, lihat di bawah) **serta daftar izin ekstensi**. Berkas yang tidak cocok dengan pola `include` tetap diperiksa oleh `unsupported_ext` dan `default_path`, sehingga berkas itu bisa saja ikut ditinjau.
- `exclude` — opsional. Pola glob untuk berkas yang _tidak boleh_ ditinjau OCR. Ini filter dengan prioritas tertinggi di antara filter yang dikonfigurasi pengguna.
- `rules` — array entri `{path, rule}` yang diperiksa **sesuai urutan deklarasi**. Entri pertama dengan glob `path` yang cocok menentukan prompt yang dikirim OCR ke model untuk berkas itu.

Anda juga dapat menggunakan `include` untuk meninjau berkas dengan ekstensi di luar daftar izin bawaan, misalnya kontrak dalam Markdown yang berubah bersama kodenya:

```json
{
  "include": ["**/*.md"]
}
```

Berkas yang cocok melewati pemeriksaan `unsupported_ext`. Berkas lainnya tetap menjalani pemeriksaan seperti biasa. Entri `rules[].path` hanya menentukan teks aturan bagi berkas yang cocok. Entri itu tidak memengaruhi pemilihan berkas.

Setiap entri `rules` juga menerima bidang ketiga yang opsional:

- `merge_system_rule` — opsional, dengan nilai default `false`. Jika bernilai `false`, entri yang cocok **mengganti** aturan bawaan sistem untuk berkas tersebut. Jika bernilai `true`, aturan sistem yang cocok tetap dipakai dan **digabungkan** dengan aturan pengguna.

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

Dengan entri tersebut, `ocr rules check src/main/java/com/example/UserService.java` melaporkan kedua bagian aturan:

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

Penggabungan aturan mengikuti ketentuan berikut:

- **Bagian sistem ditentukan per berkas**, setiap kali berkas diperiksa. Entri di atas cocok dengan semua berkas, tetapi berkas `.java` mendapat `java.md`, berkas `.py` mendapat `python.md`, dan ekstensi tak dikenal menggunakan `default.md`. Dengan satu entri, aturan pengguna dapat ditambahkan ke aturan yang sesuai untuk setiap bahasa tanpa perlu mengulangi aturan per ekstensi.
- Salah satu bagian mungkin kosong. Jika lapisan sistem tidak menghasilkan aturan untuk sebuah berkas, OCR hanya memakai aturan pengguna. Jika teks aturan pengguna kosong, OCR hanya memakai aturan sistem. Bagian yang kosong tidak diisi dengan teks pengganti.

Bidang ini dibaca dari ketiga lapisan pengguna, yaitu `--rule`, berkas `.opencodereview/rule.json` milik proyek, dan `~/.opencodereview/rule.json`. Urutan prioritas tetap berlaku. Entri pertama yang cocok dipilih, dan jika ada kecocokan pada sebuah lapisan, lapisan di bawahnya tidak diperiksa.

`merge_system_rule` menggabungkan aturan pengguna pertama yang cocok dengan aturan sistem yang berlaku untuk berkas tersebut. Jika dua entri pengguna sama-sama cocok dengan satu berkas, OCR tetap menggunakan entri pertama. `merge_system_rule` tidak menggabungkan kedua entri pengguna tersebut.

### Fitur glob {#glob-features}

OCR mencocokkan pola menggunakan [`bmatcuk/doublestar/v4`](https://pkg.go.dev/github.com/bmatcuk/doublestar/v4):

- `*` — cocok dengan karakter apa pun kecuali `/`.
- `**` — dapat melintasi batas direktori (`src/**/*.go` mencakup semua kedalaman).
- `{a,b,c}` — ekspansi kurung kurawal. `*.{ts,tsx,js,jsx}` dipecah menjadi empat pola yang diperiksa secara bergiliran.
- `?` — cocok dengan satu karakter.
- `[abc]` — kelas karakter.

> Pencocokan pola **tidak membedakan huruf besar dan kecil**. Path berkas diubah menjadi huruf kecil sebelum dibandingkan. Jika ragu, periksa dengan `ocr rules check <path>`.

## Cara berkas disaring {#how-files-are-filtered}

Algoritme penyaringan di [`internal/agent/selection.go`](https://github.com/alibaba/open-code-review/blob/main/internal/agent/selection.go) terdiri dari enam pemeriksaan. Untuk setiap diff, OCR menggunakan urutan berikut:

1. **`binary`** — Jika berkas berupa binari, berkas dikecualikan.
2. **`secret_exclude`** — Jika salah satu path cocok dengan perlindungan bawaan terhadap path yang memuat rahasia, berkas dikecualikan. Pemeriksaan ini dilakukan sebelum aturan pengguna dan tidak bisa dilewati dengan pola `include`. Daftar polanya ada di [Path rahasia bawaan](#built-in-secret-paths).

3. **`user_exclude`** — Jika path cocok dengan salah satu pola `exclude` pengguna, berkas dikecualikan.
4. **`user_include`** — Jika pengguna menetapkan `include` dan path cocok, berkas **langsung disertakan**. Pemeriksaan `unsupported_ext` dan `default_path` di bawah ini dilewati.
5. **`unsupported_ext`** — Jika ekstensi tidak ada di [daftar izin](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/supported_file_types.json), berkas dikecualikan.
6. **`default_path`** — Jika path cocok dengan pola pengecualian bawaan, berkas dikecualikan. Pengecualian ini mencakup berkas pengujian (`**/*_test.go`, `**/*.test.{js,jsx,ts,tsx,mts,cts}`, `**/*_spec.rb`, dan sebagainya) serta direktori dependensi atau keluaran build (`**/node_modules/**`, `**/vendor/**`, `**/target/**`, dan sebagainya).

OCR mengirim berkas yang lolos keenam pemeriksaan ke LLM, kecuali jika diff berkas saja sudah melebihi 80% dari `max_tokens`. `selectFiles` menerapkan batas ini setelah semua pemeriksaan tadi dan mengecualikan berkas dengan alasan `too_large`. Berkas dengan path baru `/dev/null` ditandai `deleted` karena tidak ada konten baru untuk ditinjau. Jalankan `ocr review --preview` untuk melihat hasil penyaringan ini tanpa menggunakan token.

### Path rahasia bawaan {#built-in-secret-paths}

OCR tidak meninjau path rahasia bawaan berikut (lihat [`internal/config/allowlist/default_secret_patterns.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/default_secret_patterns.json)):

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

`.env` dan semua varian `.env.*` juga dianggap sebagai path rahasia, kecuali templat `.env.example`, `.env.sample`, dan `.env.template`.

### Pengecualian path default {#default-path-exclusions}

Daftar pengecualian bawaan (lihat [`internal/config/allowlist/default_exclude_patterns.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/allowlist/default_exclude_patterns.json)) mencakup berkas pengujian, data uji, snapshot, kode hasil generasi, dependensi, cache, dan keluaran build:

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

`**/build/**` dan `**/bin/**` sengaja tidak dimasukkan karena proyek dapat menyimpan kode yang ditulis langsung di kedua direktori itu.

Direktori yang sama juga disaring lebih awal pada tingkat diff di [`internal/diff/git.go`](https://github.com/alibaba/open-code-review/blob/main/internal/diff/git.go). Daftar di sana mencocokkan prefiks path, sehingga hanya mencakup direktori di **root repositori**. `vendor/pkg/x.go` tidak sampai ke penyaringan per berkas dan dilaporkan sebagai `provider_directory`. `api/vendor/pkg/x.go` sampai ke penyaringan per berkas dan dilaporkan sebagai `default_path`. Hanya berkas kedua yang dapat disertakan kembali melalui aturan `include`.

Untuk **meninjau** berkas yang cocok dengan salah satu pola tadi, tambahkan berkas itu ke daftar `include` pengguna. Pengaturan itu melewati pemeriksaan path default dan, jika ekstensi berkas di luar daftar izin bawaan, juga pemeriksaan `unsupported_ext`.

## Penentuan aturan per berkas {#rule-resolution-per-file}

Setelah penyaringan menetapkan bahwa berkas _akan_ ditinjau, OCR memilih teks aturan yang harus diikuti agen:

1. Periksa lapisan kustom `--rule` sesuai urutan deklarasi.
2. Periksa `<repo>/.opencodereview/rule.json` sesuai urutan deklarasi.
3. Periksa `~/.opencodereview/rule.json` sesuai urutan deklarasi.
4. Gunakan lapisan aturan sistem yang tertanam sebagai cadangan.

Semua pola dalam `system_rules.json` yang tertanam tercantum di bawah ini sesuai urutan pencocokan:

| Pola | Dokumen aturan |
| --- | --- |
| `**/*.properties` | `properties.md` — berkas i18n atau konfigurasi. |
| `**/*{mapper,dao}*.xml` | `mapper_dao_xml.md` — SQL mapper bergaya MyBatis. |
| `**/pom.xml` | `pom_xml.md` — dependensi Maven. |
| `**/build.gradle` | `build_gradle.md` — dependensi Gradle. |
| `**/package.json` | `package_json.md` — dependensi dan skrip NPM. |
| `**/Cargo.toml` | `cargo_toml.md` — manifes Rust. |
| `**/Move.toml` | `move_toml.md` — manifes paket Move. |
| `**/*.move` | `move.md` — kode sumber Move. |
| `**/composer.json` | `composer_json.md` — dependensi, autoloading, skrip, plugin, dan konfigurasi paket Composer. |
| `**/*.{json,json5,jsonc}` | `json.md` — JSON umum (juga cocok dengan `.json5` dan `.jsonc`). |
| `.github/workflows/**/*.{yaml,yml}` | `github_workflows.md` — YAML alur kerja GitHub Actions. |
| `.github/**/*.{yaml,yml}` | `github_config.md` — YAML konfigurasi `.github` lainnya. |
| `**/*.{yaml,yml}` | `yaml.md` |
| `**/*.java` | `java.md` |
| `**/*.go` | `go.md` — kode sumber Go. |
| `**/*.{ftl,ftlh,ftlx}` | `freemarker.md` — templat FreeMarker (SSTI / XSS / penanganan nilai null). |
| `**/*.{hbs,mustache}` | `handlebars_mustache.md` — templat Handlebars dan Mustache. |
| `**/*.{jinja2,j2}` | `jinja.md` — templat Jinja. |
| `**/*.tera` | `tera.md` — templat Tera. |
| `**/*.pug` | `pug.md` — templat Pug. |
| `**/*.{ejs,liquid,njk}` | `ejs_liquid_njk.md` — templat EJS, Liquid, dan Nunjucks (SSTI / XSS / escaping). |
| `**/*.{haml,slim}` | `haml_slim.md` — templat Haml dan Slim (SSTI / XSS / semantik indentasi). |
| `**/*.erb` | `erb.md` — templat ERB (SSTI / XSS / spasi dan struktur keluaran). |
| `**/*.ets` | `arkts.md` — ArkTS / HarmonyOS. |
| `**/*.astro` | `astro.md` — komponen dan berkas Astro. |
| `**/*.{ts,js,tsx,jsx,mjs,cjs,mts,cts}` | `ts_js_tsx_jsx.md` |
| `**/*.{kt,kts}` | `kotlin.md` |
| `**/*.scala` | `scala.md` |
| `**/*.{fs,fsi,fsx}` | `fsharp.md` — implementasi, signature, dan berkas skrip F#. |
| `**/*.cs` | `csharp.md` — kode sumber C#. |
| `**/*.rs` | `rust.md` |
| `**/*.{cpp,cc,cxx,hpp,hxx}` | `cpp.md` |
| `**/*.c` | `c.md` |
| `**/*.{cu,cuh}` | `cuda_hip.md` — kernel dan header CUDA. |
| `**/*.hip` | `cuda_hip.md` — kernel AMD ROCm HIP. |
| `**/*.{py,pyi,ipynb}` | `python.md` — kode sumber Python. |
| `**/*.{rb,rake}`, `**/*.gemspec`, `**/{Gemfile,Rakefile}` | `ruby.md` — kode sumber, Rake task, gemspec, Gemfile, dan Rakefile Ruby. |
| `**/*.{php,phtml}` | `php.md` — kode sumber dan templat PHP. |
| `**/*.proto` | `protobuf.md` — kompatibilitas wire Protocol Buffers. |
| `**/*.po` | `po.md` — katalog terjemahan gettext. |
| `**/*.pot` | `pot.md` — templat gettext. |
| `**/*.{graphql,gql}` | `graphql.md` — skema dan operasi GraphQL. |
| `**/*.prisma` | `prisma.md` — skema Prisma. |
| `**/*.jl` | `julia.md` — kode sumber Julia. |
| `**/*.R` | `r.md` |
| `**/*.{tf,tofu,hcl,tfvars}` | `terraform.md` — Terraform / HCL. |
| `**/*.bicep` | `bicep.md` — Azure Bicep. |
| `**/*.dhall` | `dhall.md` — bahasa konfigurasi Dhall. |
| `**/*.nix` | `nix.md` — ekspresi dan flake Nix. |
| `**/*.{hs,lhs}` | `haskell.md` — kode sumber Haskell. |
| `**/*.{nim,nims,nimble}` | `nim.md` — kode sumber dan manifes paket Nim. |
| `**/*.swift` | `swift.md` — kode sumber Swift. |
| `**/*.dart` | `dart.md` — kode sumber Dart dan Flutter. |
| `**/*.nu` | `nushell.md` — skrip Nushell. |
| `**/*.elm` | `elm.md` — kode sumber Elm. |
| `**/*.{jsonnet,libsonnet}` | `jsonnet.md` — templat konfigurasi dan pustaka Jsonnet. |
| `**/*.zig` | `zig.md` — kode sumber Zig. |
| `**/*.thrift` | `thrift.md` — kompatibilitas wire Thrift IDL. |
| `**/*.{bzl,bazel,star}`, `**/{BUILD,WORKSPACE}` | `starlark.md` — definisi dan aturan build Starlark dan Bazel. |
| `**/*.capnp` | `capnp.md` — kompatibilitas wire skema Cap'n Proto. |
| `**/*.{ml,mli}` | `ocaml.md` — kode sumber OCaml. |
| `**/*.{re,rei}` | `ocaml.md` — kode sumber ReasonML. |
| `**/*.{v,sv,vh}` | `verilog.md` — RTL Verilog dan SystemVerilog. |
| `**/*.{vhd,vhdl}` | `vhdl.md` — RTL VHDL. |
| `**/*.m` | `matlab.md` (atau `objc.md` melalui [pengenalan isi berkas](#content-sniffing-for-m-files)) |
| `**/*.mm` | `objc.md` — kode sumber Objective-C++. |
| `**/*.sol` | `solidity.md` — kontrak pintar Solidity. |
| `**/*.vy` | `vyper.md` — kontrak pintar Vyper. |
| `**/*.rego` | `rego.md` — kebijakan Rego (OPA). |
| `**/*.{glsl,hlsl,wgsl,metal}` | `shader.md` — templat shader GLSL, HLSL, WGSL, dan Metal. |
| `**/*.{ps1,psm1,psd1}` | `powershell.md` — skrip PowerShell serta berkas data dan manifes. |
| `**/*.{clj,cljs,cljc,edn}` | `clojure.md` — kode sumber Clojure / ClojureScript dan data EDN. |
| `**/*.sql` | `sql.md` — migrasi dan kueri SQL. |
| _(cadangan)_ | `default.md` |

Isi aturan yang terpilih mengisi placeholder `{{system_rule}}` dalam prompt perencanaan dan tugas utama.

### Mengenali bahasa dari isi berkas `.m` {#content-sniffing-for-m-files}

Ekstensi `.m` dipakai oleh MATLAB dan Objective-C. OCR memeriksa baris pertama yang tidak kosong untuk membedakan keduanya. Jika baris itu tampak seperti Objective-C, misalnya memuat `#import`, `@implementation`, atau komentar bergaya C, OCR menggunakan `objc.md` sebagai pengganti `matlab.md`. Jika isi berkas tidak dapat dibaca, OCR menggunakan `matlab.md` sebagai cadangan.

> **Catatan stabilitas.** Heuristik untuk mengenali isi berkas dapat berubah antarversi OCR. Jika path `.m` harus selalu diarahkan ke aturan yang sama, tetapkan aturan khusus untuk path `.m` di tingkat proyek, yang selalu lebih tinggi prioritasnya daripada lapisan sistem.

## Memeriksa aturan yang terpilih dengan `ocr rules check` {#inspecting-which-rule-wins-ocr-rules-check}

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

Gunakan perintah ini jika aturan tidak berfungsi sesuai harapan. Keluaran perintah menunjukkan **lapisan** dan **pola** yang terpilih.

## Contoh penggunaan {#recipes}

### Tingkat proyek — menerapkan standar penulisan kode {#project-level-enforce-a-coding-standard}

Simpan sebagai `<repo>/.opencodereview/rule.json` dan sertakan dalam commit:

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

### Tingkat proyek — mengecualikan kode hasil generasi dan berfokus pada src {#project-level-skip-generated-code-focus-on-src}

```json
{
  "include": ["src/**/*.{ts,tsx,js,jsx}"],
  "exclude": ["**/*.gen.ts", "**/generated/**"]
}
```

Dengan `include`, berkas dalam `src/` disertakan meskipun biasanya dikecualikan oleh pola bawaan, misalnya berkas pengujian. Berkas di luar `src/` tetap menjalani pemeriksaan ekstensi dan path default. `include` hanya memungkinkan berkas yang cocok melewati pemeriksaan tersebut.

### Mengganti aturan untuk satu pull request {#per-pr-override}

```bash
ocr review --rule ./.review-rules-only-for-this-pr.json
```

Opsi ini melewati lapisan proyek dan global. Contohnya, gunakan ketika sebuah pull request membutuhkan daftar pemeriksaan yang sama sekali berbeda, seperti peninjauan yang berfokus pada keamanan.

### Preferensi pribadi yang berlaku global {#global-personal-preferences}

Simpan di `~/.opencodereview/rule.json` agar semua repositori di perangkat Anda menggunakan preferensi ini:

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

### Menambahkan aturan keamanan global di atas aturan bawaan per bahasa {#global-security-rules-on-top-of-the-built-in-language-rules}

Secara default, aturan pengguna yang berlaku untuk semua berkas **mengganti** aturan bawaan per bahasa. Jika Anda menambahkan satu entri untuk `**/*`, aturan seperti `java.md` dan `python.md` tidak lagi digunakan di mana pun tanpa pemberitahuan. Tetapkan `merge_system_rule` agar keduanya tetap berlaku:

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

Simpan di `~/.opencodereview/rule.json` agar berlaku di semua repositori, atau di `<repo>/.opencodereview/rule.json` untuk satu repositori saja. Karena bagian sistem ditentukan per berkas, setiap bahasa tetap mendapat aturan bawaannya sendiri selain aturan Anda. Anda tidak perlu mencantumkan semua ekstensi.

Berkas global memiliki prioritas **terendah** dari tiga lapisan pengguna. Jika `--rule` atau `.opencodereview/rule.json` proyek memiliki entri yang cocok dengan berkas yang sama, entri tersebut digunakan dan berkas global tidak diperiksa. Simpan aturan yang berlaku untuk semua berkas di satu tempat saja.

## Lihat juga {#see-also}

- [Referensi CLI](../cli-reference/) — `ocr review --rule`, `--preview`, dan `ocr rules check`.
- [Konfigurasi](../configuration/) — lokasi berkas konfigurasi dan urutan prioritas lapisan.
- [Arsitektur](../architecture/) — cara aturan yang terpilih digunakan dalam prompt agen.
