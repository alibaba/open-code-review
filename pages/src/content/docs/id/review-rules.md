---
title: Aturan Peninjauan
---

Buat `.opencodereview/rule.json` di akar repositori. Contoh ini melewati kode yang dihasilkan otomatis dan menambahkan pemeriksaan API ke aturan bawaan Go.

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

`rules[].path` pertama yang cocok berlaku dan menggantikan aturan bawaan. Gunakan `merge_system_rule: true` untuk mempertahankan keduanya. Aturan jalur menentukan apa yang diperiksa, bukan pemilihan berkas.

## Memeriksa aturan yang terpilih dengan `ocr rules check` {#inspecting-which-rule-wins-ocr-rules-check}

```bash
ocr rules check src/api/user.go
```

Lihat berkas yang dipilih dan alasan pengecualian tanpa memanggil model:

```bash
ocr review --preview
```

## Cara berkas disaring {#how-files-are-filtered}

Gunakan `exclude` untuk melewati berkas. `include` bukan daftar izin: dapat menambah berkas yang dilewati karena ekstensi atau jalur bawaan, tetapi tidak menghapus berkas lain atau mengabaikan `exclude` maupun perlindungan jalur rahasia.

```json
{ "include": ["**/*.test.ts"] }
```

| Alasan | Tindakan |
|---|---|
| **`binary`** | Tidak perlu tindakan. Berkas biner tidak berisi teks yang bisa ditinjau. |
| **`secret_exclude`** | Tidak perlu tindakan. Path kredensial seperti `.env`, `id_rsa`, dan `.netrc` selalu dikecualikan, sekalipun disertakan secara eksplisit. |
| **`user_exclude`** | Hapus pola dari daftar `exclude` Anda. |
| **`unsupported_ext`** | Tambahkan ekstensi ke daftar `include` agar berkas lolos pemeriksaan daftar izin. |
| **`default_path`** | Tambahkan berkas ke `include` untuk mengesampingkan pola bawaan yang mengecualikan berkas tes. |
| **`provider_directory`** | Tidak perlu tindakan. Direktori dependensi seperti `vendor/` dan `node_modules/` selalu dikecualikan, sekalipun disertakan secara eksplisit. |
| **`gitignore`** | Berkas cocok dengan pola di `.gitignore` repositori. Aturan `include` tidak bisa mengesampingkannya. Hapus atau persempit pola jika berkas perlu ditinjau. Peninjauan commit dan rentang juga mencocokkan berkas yang dilacak Git, sehingga berkas yang sudah di-commit sebelum aturan dibuat tetap dikecualikan. Peninjauan ruang kerja tidak menerapkan `.gitignore` untuk perubahan pada berkas yang dilacak. |
| **`deleted`** | Tidak perlu tindakan. Tidak ada konten baru yang bisa ditinjau. |
| **`unchanged`** | Jika hanya nama atau mode berkas yang berubah, atau berkas baru kosong, tidak ada baris yang perlu ditinjau. |
| **`too_large`** | Diff saja sudah melebihi 80% dari `max_tokens`. Tingkatkan `--max-tokens` (atau nilai `max_tokens` yang tersimpan), atau pecah perubahan menjadi commit yang lebih kecil. |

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

### Fitur glob {#glob-features}

OCR mencocokkan pola menggunakan [`bmatcuk/doublestar/v4`](https://pkg.go.dev/github.com/bmatcuk/doublestar/v4):

- `*` — cocok dengan karakter apa pun kecuali `/`.
- `**` — dapat melintasi batas direktori (`src/**/*.go` mencakup semua kedalaman).
- `{a,b,c}` — ekspansi kurung kurawal. `*.{ts,tsx,js,jsx}` dipecah menjadi empat pola yang diperiksa secara bergiliran.
- `?` — cocok dengan satu karakter.
- `[abc]` — kelas karakter.

> Pencocokan pola **tidak membedakan huruf besar dan kecil**. Path berkas diubah menjadi huruf kecil sebelum dibandingkan. Jika ragu, periksa dengan `ocr rules check <path>`.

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

<details>
<summary>default_exclude_patterns.json</summary>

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

</details>

## Penentuan aturan per berkas {#rule-resolution-per-file}

<details>
<summary>Aturan bawaan berdasarkan pola berkas</summary>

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

### Mengenali bahasa dari isi berkas `.m` {#content-sniffing-for-m-files}

Ekstensi `.m` dipakai oleh MATLAB dan Objective-C. OCR memeriksa baris pertama yang tidak kosong untuk membedakan keduanya. Jika baris itu tampak seperti Objective-C, misalnya memuat `#import`, `@implementation`, atau komentar bergaya C, OCR menggunakan `objc.md` sebagai pengganti `matlab.md`. Jika isi berkas tidak dapat dibaca, OCR menggunakan `matlab.md` sebagai cadangan.

> **Catatan stabilitas.** Heuristik untuk mengenali isi berkas dapat berubah antarversi OCR. Jika path `.m` harus selalu diarahkan ke aturan yang sama, tetapkan aturan khusus untuk path `.m` di tingkat proyek, yang selalu lebih tinggi prioritasnya daripada lapisan sistem.

</details>

[Tinjauan Kode](../review/) · [Peninjauan Berdasarkan Kebutuhan](../reviewing-requirements/) · [FAQ](../faq/)
