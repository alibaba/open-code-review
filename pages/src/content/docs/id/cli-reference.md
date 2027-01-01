---
title: Referensi CLI
---

## Ringkasan perintah {#command-summary}

[Opsi bersama](#shared-options) · [JSON](#json) · [Kode keluar](#exit-codes)

| Perintah | Kegunaan |
| --- | --- |
| [`ocr review`](#ocr-review) | Tinjau perubahan Git |
| [`ocr scan`](#ocr-scan) | Pindai berkas lengkap |
| [`ocr session`](#ocr-session) | Lihat, bandingkan, ekspor, atau hapus sesi |
| [`ocr viewer`](#ocr-viewer) | Penampil Sesi |
| [`ocr rules`](#ocr-rules) | Aturan Peninjauan |
| [`ocr config`](#ocr-config) | Konfigurasi Model |
| [`ocr auth`](#ocr-auth) | Masuk dengan ChatGPT (Pratinjau) |
| [`ocr llm`](#ocr-llm) | Daftar penyedia dan uji koneksi |
| [`ocr delegate`](#ocr-delegate) | Mode Delegasi |
| [`ocr completion`](#ocr-completion) | Bash, Zsh, Fish, PowerShell |
| [`ocr version`](#ocr-version) | Mencetak versi, commit, platform, tanggal build, dan URL GitHub. |

## Flag global {#global-flags}

Gunakan `ocr <perintah> --help` untuk melihat opsi. `--color`: `auto` (bawaan), `always`, atau `never`. Mode otomatis menonaktifkan warna untuk berkas dan pipa.

## `ocr review`

`ocr review [flags]` · `ocr r` · [Tinjauan Kode](../review/) · [Opsi bersama](#shared-options)

Tanpa revisi, OCR memeriksa perubahan di dalam dan di luar staging serta berkas baru yang tidak diabaikan saat mulai. Suntingan berikutnya tidak disertakan. Pilih commit atau rentang, bukan keduanya.

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--commit <sha>` `-c` | — | Commit tunggal yang akan ditinjau dengan membandingkannya dengan induknya. |
| `--from <ref>` | — | Cabang atau revisi dasar. |
| `--to <ref>` | `HEAD` | Perlu `--from`. Hanya commit sejak titik percabangan. |
| `--background-file <path>` `-B` | — | Relatif terhadap akar repositori. Menggantikan `--background`. |
| `--effort <level>` | `medium` | `low`, `medium`, `high`: maksimal 1, 2, atau 3 putaran. |
| `--plan` | `false` | Izinkan perencanaan pada peninjauan kali ini hanya untuk grup yang memerlukannya. |
| `--no-filter` | `false` | Lewati penyaringan komentar tiap subtugas. |
| `--analysis` | nonaktif | [Laporan perilaku dan dampak](../review/#analysis) (`text`, `json`) |
| `--analysis-max-tokens-budget <n>` | `0` (tanpa batas) | Batas lunak token khusus analisis. |

**Tidak dapat digabungkan:** `--analysis` + (`--preview`, `--resume`, `--format sarif`)

<details>
<summary>Mode ruang kerja (default) · .gitignore · MCP</summary>

MCP tidak dimulai di ruang kerja. Periksa `snapshot_size_limit` pada pratinjau untuk berkas baru di atas 8 MiB. Selesaikan konflik sebelum mencoba lagi. Pada commit dan rentang, `.gitignore` tujuan menyaring daftar perubahan. Gunakan `--exclude` untuk mencegah analisis membaca jalur.

</details>

## `ocr scan`

`ocr scan [flags]` · `ocr s` · [Pemindaian Berkas](../scan/) · [Opsi bersama](#shared-options)

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--path <list>` | seluruh repositori | Jalur relatif dari akar, pisahkan dengan koma. Jalur yang tidak ada memicu galat. |
| `--batch <strategy>` | `by-language` | `none`, `by-language`, `by-directory` |
| `--no-plan` | `false` | Lewati perencanaan per berkas. |
| `--no-dedup` | `false` | Pertahankan temuan duplikat per kelompok. |
| `--no-summary` | `false` | Lewati ringkasan proyek. |

```bash
ocr scan --path src,lib --preview
```

## Opsi bersama (`review`, `scan`) {#shared-options}

### Cakupan dan aturan {#modes}

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--repo <path>` | direktori saat ini | Root repositori Git. |
| `--rule <path>` | — | Path ke berkas aturan peninjauan JSON kustom. Mengesampingkan `rule.json` di tingkat proyek dan global. |
| `--exclude <patterns>` | — | Pola dipisahkan koma, ditambahkan ke pengecualian `rule.json`. |
| `--background <text>` `-b` | — | Konteks untuk proses ini. |
| `--preview` `-p` | `false` | Lihat berkas dan pengecualian tanpa memanggil model. Tanpa SARIF. |
| `--resume <session-id>` | — | Lanjutkan sesi yang kompatibel. Tidak bersama `--preview`. |

### Model dan batas sumber daya {#per-run-llm-selection}

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--provider <name>` | — | Memilih penyedia yang sudah dikonfigurasi untuk proses ini. Nama di bawah `providers` dan `custom_providers` dapat digunakan. |
| `--model <name>` | — | Model untuk proses ini saja. |
| `--concurrency <n>` | `8` | Jumlah maksimum subtugas yang dapat ditinjau secara paralel. |
| `--max-git-procs <n>` | `16` | Batas proses Git bersamaan untuk tinjauan dan analisis. |
| `--timeout <minutes>` | `15` | Menit per subtugas. Untuk tinjauan kalikan dengan jumlah putaran. `0` tanpa batas. |
| `--max-tools <n>` | `review` 100 / `scan` 60 | Putaran alat per subtugas. `0` bawaan; `1`–`49` menjadi `50`. |
| `--max-tokens <n>` | `review` 200000 / `scan` 58888 | Token masukan per subtugas. `0` memakai konfigurasi atau bawaan. |
| `--max-tokens-budget <n>` | `0` (tanpa batas) | Batas lunak total masukan dan keluaran. Hasil bisa parsial. |

[Konfigurasi Lanjutan](../advanced-configuration/)

### Melanjutkan peninjauan yang terputus {#resuming-interrupted-reviews}

Gunakan cakupan dan masukan semula (termasuk `--path` untuk pemindaian). Jika perubahan berbeda, mulai ulang. Untuk berganti penyedia atau model saat melanjutkan, gunakan `--provider` atau `--model` secara eksplisit.

```bash
ocr session list
ocr review --from main --resume <session-id>
```

## Keluaran {#output}

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--format <fmt>` `-f` | `text` | `text`, `json`, `sarif` (SARIF 2.1.0) |
| `--audience <who>` | `human` | `human` menampilkan progres (stderr untuk JSON/SARIF); `agent` menyembunyikannya tanpa mengubah format. |
| `--output <path>` `-o` | stdout | Berkas UTF-8 tanpa warna. `-` untuk stdout. |

### JSON {#json}

```bash
ocr review --format json --audience agent -o review.json
```

Laporan akhir berupa satu objek JSON. `comments` kosong tidak menjamin cakupan. Periksa `status` dan `summary.files_reviewed`. `summary` atau `manifest` bisa tidak tersedia, terutama jika dilewati. Format pratinjau berbeda.

| Kolom | Keterangan |
| --- | --- |
| `status` | `complete`, `partial`, `failed`, `skipped`. Tanpa `manifest`, juga `success`, `completed_with_warnings`, `completed_with_errors`. |
| `comments[]` | `path`, `start_line`, `end_line`, `content` · opsional: `severity`, `category`, `existing_code`, `suggestion_code` |
| `summary` | `files_reviewed`, `comments`, `input_tokens`, `output_tokens`, `total_tokens`, `cache_read_tokens`, `cache_write_tokens`, `elapsed`, `budget_exceeded` |
| `manifest.coverage` | `selected`, `completed`, `reused`, `failed`, `excluded`, `waived` |
| `tool_calls` | `total`, `by_tool`, `failure`, `failure_by_tool`, `failure_details` |
| `session_id`, `resume` | `--resume <session-id>` · `resumed_from`, `reused_files`, `rerun_files`, `previous_model`, `current_model` |
| `llm`, `trace_id` | `llm.model`, `llm.provider` · OpenTelemetry |
| `groups`, `project_summary` | Kelompok tinjauan dan ringkasan pemindaian opsional. |
| `message`, `warnings`, `retry_report` | Ringkasan, pekerjaan tertunda, dan percobaan ulang. |
| `analysis`, `analysis_meta` | `--analysis` → `schema_version`, `review_status`, `analysis` (Markdown), `analysis_raw`, `analysis_meta.execution_status`, `analysis_meta.usage`, `analysis_meta.elapsed` |

### Kode keluar (`ocr review`) {#exit-codes}

| Kode | Arti |
| --- | --- |
| `0` | Selesai meski ada temuan, dilewati, atau selesai sebagian hanya karena anggaran. |
| `1` | Gagal atau tidak lengkap karena batas waktu, penyedia, atau konfigurasi. Hasil parsial mungkin tersedia. |

Untuk CI ketat, pastikan `status: complete` dan `tool_calls.failure_by_tool.code_comment` nol atau tidak ada. Periksa tingkat keparahan secara terpisah. Kegagalan analisis tidak mengubah kode keluar tinjauan.

## `ocr session`

| Perintah | Alias | Kegunaan |
| --- | --- | --- |
| [`ocr session list`](#ocr-session-list) | `ocr sessions list`, `ocr session ls` | Mencantumkan sesi peninjauan yang tersimpan. |
| [`ocr session show <id>`](#ocr-session-show) | `ocr sessions show <id>` | Memeriksa sebuah sesi dan checkpoint tiap berkas. |
| [`ocr session comments <id>`](#ocr-session-comments) | `ocr sessions comments <id>` | Mencetak komentar tinjauan yang tercatat dalam sebuah sesi. |
| [`ocr session compare <before> <after>`](#ocr-session-compare) | `ocr session diff <before> <after>` | Membandingkan temuan dua sesi: baru, masih ada, sudah ditangani, dan belum ditinjau. |
| [`ocr session export [id]`](#ocr-session-export) | — | Mengekspor satu sesi sebagai berkas HTML mandiri. |
| [`ocr session rm <id>`](#ocr-session-rm) | `ocr session delete <id>`, `ocr session remove <id>` | Menghapus satu sesi peninjauan yang tersimpan. |

### `ocr session list`

```bash
ocr session list --branch main --limit 5
```

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--repo <path>` | direktori saat ini | Repositori yang sesinya ingin dicantumkan. |
| `--json` | `false` | Mengeluarkan ringkasan sesi sebagai JSON. |
| `--limit <n>` | `20` | Membatasi jumlah sesi yang dicantumkan. Gunakan `0` agar tidak dibatasi. |
| `--branch <name>` | — | Nama cabang persis, peka huruf besar. Sebelum `--limit`. |

### `ocr session show`

```bash
ocr session show <id> --json
```

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--repo <path>` | semua repositori | Membatasi pencarian sesi ke direktori repositori yang masih ada ini. |
| `--json` | `false` | Mengeluarkan metadata sesi dan entri tiap berkas sebagai JSON. |

### `ocr session comments`

```bash
ocr session comments <id> --severity critical,high
```

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--repo <path>` | direktori saat ini | Repositori yang sesinya ingin diperiksa. |
| `--json` | `false` | Mengeluarkan komentar sebagai array JSON. |
| `--severity <list>` | semua | Tingkat keparahan yang disertakan, dipisahkan dengan koma (`critical`, `high`, `medium`, `low`). |
| `--category <list>` | semua | Kategori yang disertakan, dipisahkan dengan koma (misalnya `bug`, `security`). |

### `ocr session compare`

```bash
ocr session compare <before> <after> --json
```

Bandingkan sesi di repositori yang sama. Temuan pada berkas yang tidak diperiksa lagi masuk `not_reviewed`, bukan `resolved`.

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--repo <path>` | direktori saat ini | Repositori yang sesinya ingin dibandingkan. |
| `--json` | `false` | Mengeluarkan hasil perbandingan sebagai JSON (`new`, `persisting`, `resolved`, `not_reviewed`). |

### `ocr session export`

```bash
ocr session export -o review.html
```

Tanpa ID, sesi terbaru diekspor. Periksa HTML sebelum dibagikan karena dapat memuat kode sumber.

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--repo <path>` | direktori saat ini | Repositori yang sesinya ingin diekspor. |
| `--output <path>`, `-o` | stdout | Menulis HTML ke berkas alih-alih stdout. |

### `ocr session rm`

Menghapus sesi beserta data analisis. Gunakan `--repo` jika ID tidak unik. Jika stdin noninteraktif, penghapusan memerlukan `--yes` (`-y`).

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--repo <path>` | semua repositori | Hanya mencari sesi di bawah repositori ini. |
| `--yes`, `-y` | `false` | Melewati prompt konfirmasi. |

`ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --yes`

## `ocr rules`

Menampilkan aturan yang berlaku untuk path berkas tertentu dan sumber aturan tersebut. [Aturan Peninjauan](../review-rules/)

```text
ocr rules check [--repo <path>] [--rule <path>] <file>
```

## `ocr config`

[Konfigurasi Model](../configuration/) · [Konfigurasi Lanjutan](../advanced-configuration/) · [Pencocokan nama penyedia](../advanced-configuration/#provider-name-matching)

| Perintah | Kegunaan |
| --- | --- |
| `ocr config set <key> <value>` | Menyimpan nilai konfigurasi ke `~/.opencodereview/config.json`. |
| [`ocr config unset <key>`](../advanced-configuration/#reset-settings) | Menghapus nilai pengaturan yang tersimpan, penyedia kustom, atau server MCP. |
| `ocr config provider` | Menampilkan TUI interaktif untuk menyiapkan penyedia. |
| `ocr config model` | Menampilkan TUI interaktif untuk memilih model. |

## `ocr auth`

[Masuk dengan ChatGPT (Pratinjau)](../chatgpt-preview/)

```text
ocr auth login [--no-browser] [--new-account | --enable-plan] [--account <id>]
ocr auth status [--account <id>]
ocr auth select <saved-client-id>
ocr auth logout [--account <id>]
```

Bawaan: `--provider chatgpt`. `--no-browser` mencetak URL lokal. `--enable-plan` meminta persetujuan akun tersimpan. Kode perangkat tidak didukung.

## `ocr llm`

| Perintah | Kegunaan |
| --- | --- |
| `ocr llm test` | Mengirim permintaan chat singkat untuk memeriksa endpoint yang dikonfigurasi. |
| `ocr llm providers [--json]` | Mencantumkan semua penyedia LLM bawaan. |
| `ocr llm models` | Model akun ChatGPT aktif. |

## `ocr delegate` {#ocr-delegate}

[Mode Delegasi](../integrations/delegate/) · `ocr d` · `--format text` / `--format json`

```bash
ocr delegate preview --from main
ocr delegate rule --from main src/app.ts
```

## `ocr viewer`

[Penampil Sesi](../viewer/)

`ocr v` · `--addr localhost:5483` · `--open auto`

```text
ocr viewer [--addr <host:port>] [--open auto|always|never]
```

## `ocr version`

`ocr version` · `ocr --version` · `ocr -V`

## `ocr completion` {#ocr-completion}

Aktifkan pelengkapan di shell saat ini:

**Bash**

```bash
source <(ocr completion bash)
```

**Zsh**

```zsh
autoload -Uz compinit && compinit
source <(ocr completion zsh)
```

**Fish**

```fish
ocr completion fish | source
```

**PowerShell**

```powershell
ocr completion powershell | Out-String | Invoke-Expression
```

## Tips dan catatan penting {#tips-gotchas}

Gunakan `--background` untuk persyaratan singkat atau `--background-file` untuk yang panjang. Di CI baca JSON dari stdout dan simpan stderr untuk diagnosis.

[Peninjauan Berdasarkan Kebutuhan](../reviewing-requirements/) · [CI/CD](../integrations/ci/) · [FAQ](../faq/)
