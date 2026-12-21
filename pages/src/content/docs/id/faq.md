---
title: FAQ
sidebar:
  order: 14
---

Halaman ini membahas kesalahan umum, perilaku yang mungkin mengejutkan, dan
pertanyaan tentang cara kerja OCR. Jika masalah Anda belum dibahas, buka
[issue di GitHub](https://github.com/alibaba/open-code-review/issues) dan
sertakan langkah yang Anda jalankan serta keluaran lengkapnya.

## Konfigurasi dan proses mulai {#configuration-startup}

### `no valid LLM endpoint configured`

```
no valid LLM endpoint configured; one of OCR_LLM_URL/OCR_LLM_TOKEN/OCR_LLM_MODEL,
~/.opencodereview/config.json, or ANTHROPIC_BASE_URL/ANTHROPIC_AUTH_TOKEN/
ANTHROPIC_MODEL must be set
```

OCR sudah memeriksa semua sumber pengaturan endpoint (lihat
[Konfigurasi](../configuration/#reuse-existing-environment-variables)), tetapi
tidak menemukan satu set lengkap `(URL, token, model)`. Pilih salah satu cara
berikut.

- Jalankan `ocr config set llm.url …` / `llm.auth_token …` / `llm.model …`
  untuk mengisi `~/.opencodereview/config.json`, **atau**
- Ekspor `OCR_LLM_URL` / `OCR_LLM_TOKEN` / `OCR_LLM_MODEL`, **atau**
- Ekspor `ANTHROPIC_BASE_URL` / `ANTHROPIC_AUTH_TOKEN` /
  `ANTHROPIC_MODEL` jika Anda sudah menggunakan Claude Code.

Setelah itu, jalankan `ocr llm test` untuk memeriksa koneksi sebelum mengulangi
peninjauan.

### `ocr llm test` menampilkan sumber yang salah {#ocr-llm-test-shows-the-wrong-source}

OCR menggunakan set lengkap yang **pertama** ditemukan. Jika berkas konfigurasi
memuat ketiga kunci llm.*, variabel lingkungan akan diabaikan. Untuk memakai
variabel lingkungan, hapus kunci konfigurasi (hapus berkasnya dengan `rm` atau
hapus tiap kunci secara manual) atau jalankan `ocr config set` dengan nilai baru.

### `ocr llm test` mengembalikan 401 / 403 {#401-403-from-ocr-llm-test}

Token tidak memiliki cakupan izin yang diperlukan, sudah kedaluwarsa, atau
berasal dari penyedia yang salah. Anthropic dan OpenAI memakai header autentikasi
serta pola URL yang berbeda. Pastikan `llm.use_anthropic` sesuai dengan URL yang
Anda gunakan.

- Anthropic: URL berakhiran `/v1/messages`, `use_anthropic=true`.
- OpenAI atau layanan yang kompatibel: URL berakhiran `/v1/chat/completions`,
  `use_anthropic=false`.

### `not a git repository`

`ocr review` menjalankan `git diff` (dan `git ls-files` untuk berkas untracked)
di direktori saat ini. OCR langsung berhenti jika direktori tersebut berada
di luar pohon kerja Git. Gunakan `cd` untuk masuk ke repositori atau jalankan
perintah dengan `--repo /path/to/repo`.

### “No tool calls parsed” (model lokal / Ollama) {#no-tool-calls-parsed-local-models-ollama}

```
[ocr] No tool calls parsed for src/foo.go, retrying...
[ocr] Max tool requests reached for src/foo.go.
```

Jika setiap peninjauan berulang kali menampilkan `No tool calls parsed` lalu
berakhir dengan pesan “Max tool requests reached” tanpa komentar, penyebabnya
ada pada model. OCR sepenuhnya mengandalkan pemanggilan alat untuk menjalankan
peninjauan. Karena itu, **model harus mendukung pemanggilan alat atau fungsi
secara native**. Model yang hanya *mendeskripsikan* pemanggilan alat dalam
keluaran teks (atau di dalam blok `<think>`) tidak bisa bekerja dengan OCR
meski prompt disesuaikan. Salah satu contohnya adalah `deepseek-r1`. Model
dengan dukungan pemanggilan alat native seperti `qwen3` dapat digunakan.
Untuk Ollama, pilih model yang ditandai mendukung alat.
<https://ollama.com/search?c=tools>.

Uji model lokal secara langsung tanpa OCR.

```bash
curl http://127.0.0.1:11434/v1/chat/completions -H "Content-Type: application/json" -d '{
  "model": "qwen3:32b",
  "messages": [{"role": "user", "content": "The code below has a bug, use the report_bug tool to report it.\n\nfunc add(a, b int) int {\n  return a - b\n}"}],
  "tools": [{"type": "function", "function": {"name": "report_bug", "description": "Report a bug in the code",
    "parameters": {"type": "object", "properties": {"line": {"type": "integer"}, "description": {"type": "string"}}, "required": ["description"]}}}]
}'
```

Pengujian berhasil jika respons memuat array `tool_calls` terstruktur yang
menyebut `report_bug`. Jika panggilan hanya muncul sebagai teks di dalam
`content`, pengujian gagal.

Jika model *memang mendukung* alat tetapi lambat merespons di perangkat lokal Anda,
tingkatkan batas waktu LLM. Lihat [Batas waktu](../configuration/#timeouts).

## Penyaringan dan aturan {#filtering-rules}

### Berkas saya tidak ditinjau {#my-file-isn-t-being-reviewed}

Jalankan `ocr review --preview` (tanpa biaya LLM). Keluaran menjelaskan **alasan**
setiap berkas kandidat disertakan atau dikecualikan. Berkas dalam direktori
dependensi seperti `vendor/` dan `node_modules/` diringkas menjadi satu baris
di terminal. `ocr review --preview --format json` tetap mencantumkan tiap entri.

```
src/foo.go              modified
src/foo_test.go         modified  (excluded: user_exclude)
imgs/logo.png           binary    (excluded: unsupported_ext)
3 file(s) in provider directories (node_modules/) — not reviewable
```

Alasan pengecualian mengikuti pemeriksaan di
[penyaring berkas](../review-rules/#how-files-are-filtered).

| Alasan | Tindakan |
|---|---|
| `binary` | Tidak perlu tindakan. Berkas biner tidak berisi teks yang bisa ditinjau. |
| `secret_exclude` | Tidak perlu tindakan. Path kredensial seperti `.env`, `id_rsa`, dan `.netrc` selalu dikecualikan, sekalipun disertakan secara eksplisit. |
| `user_exclude` | Hapus pola dari daftar `exclude` Anda. |
| `unsupported_ext` | Tambahkan ekstensi ke daftar `include` agar berkas lolos pemeriksaan daftar izin. |
| `default_path` | Tambahkan berkas ke `include` untuk mengesampingkan pola bawaan yang mengecualikan berkas tes. |
| `provider_directory` | Tidak perlu tindakan. Direktori dependensi seperti `vendor/` dan `node_modules/` selalu dikecualikan, sekalipun disertakan secara eksplisit. |
| `gitignore` | Berkas cocok dengan pola di `.gitignore` repositori. Aturan `include` tidak bisa mengesampingkannya. Hapus atau persempit pola jika berkas perlu ditinjau. Peninjauan commit dan rentang juga mencocokkan berkas yang dilacak Git, sehingga berkas yang sudah di-commit sebelum aturan dibuat tetap dikecualikan. Peninjauan ruang kerja tidak menerapkan `.gitignore` untuk perubahan pada berkas yang dilacak. |
| `deleted` | Tidak perlu tindakan. Tidak ada konten baru yang bisa ditinjau. |
| `too_large` | Diff saja sudah melebihi 80% dari `max_tokens`. Tingkatkan `--max-tokens` (atau nilai `max_tokens` yang tersimpan), atau pecah perubahan menjadi commit yang lebih kecil. |

### Aturan kustom saya tidak diterapkan {#my-custom-rule-isn-t-firing}

Jalankan `ocr rules check <file-path>`. Hasilnya memperlihatkan **lapisan**
dan **pola glob** yang cocok untuk path tersebut.

```
File: src/api/UserHandler.go
Source: Project (.opencodereview/rule.json)
Pattern: src/api/**/*.go
Rule: …
```

Jika lapisan yang tampil keliru (misalnya “System built-in” padahal Anda
mengharapkan aturan proyek), periksa **urutan deklarasinya**. Pola pertama yang
cocok akan digunakan. Pindahkan aturan yang lebih spesifik ke posisi yang lebih
awal di array `rules` atau perbaiki pola glob.

### Ekspansi kurung kurawal tidak berfungsi {#brace-expansion-isn-t-working}

`bmatcuk/doublestar/v4` mendukung kurung kurawal seperti `{ts,tsx}`. Jika
tidak cocok, periksa spasi yang tidak disengaja. Spasi pada `{ts, tsx}`
membuat pola tidak cocok dengan `tsx` tanpa pesan kesalahan.

## Peninjauan {#reviews}

### Berkas tidak mendapat komentar. Apakah berkas itu sudah ditinjau? {#a-file-shows-zero-comments-was-it-actually-reviewed}

Buka [Penampil Sesi](../viewer/) (`ocr viewer`), cari sesi yang sesuai, lalu
lihat jalur `main_task` pada grup yang memuat berkas tersebut. Grup
diidentifikasi berdasarkan path berkasnya, sehingga berkas yang ditinjau
sendirian tampil dengan path-nya sendiri.

- Ada pemanggilan alat dan alur berakhir dengan `task_done` → peninjauan berkas selesai tanpa temuan.
- Ada pemanggilan alat, tetapi alur berhenti di tengah → cari kartu kesalahan.
- Tidak ada kartu `main_task` → berkas tersaring sebelum peninjauan. Lihat
  [Penyaringan dan aturan](#filtering-rules) di atas.

### Komentar memiliki `start_line: 0` dan `end_line: 0` {#comments-have-startline-0-and-endline-0}

OCR tidak dapat menentukan baris yang tepat untuk komentar tersebut dalam
diff. Dua penyebab umumnya adalah:

- Model memparafrasekan `existing_code` alih-alih menyalinnya persis dari
  diff. Instruksi untuk menyalinnya persis kadang tidak diikuti model.
- Format diff tidak biasa (misalnya CRLF atau campuran tab dan spasi),
  sehingga pencocokan dengan jendela geser gagal.

Komentar tetap dihasilkan, tetapi tidak ditempatkan secara otomatis.
Sebagian besar integrasi agen (SKILL dan plugin Claude Code) membaca kolom
`existing_code` dan mencari sendiri lokasi yang dimaksud di dalam berkas.

### Ambang token terlampaui {#token-threshold-exceeded}

```
[ocr] WARNING: prompt tokens (240000) exceed 80% of max_tokens(200000) [round 1] for group "src/big.sql"
```

Prompt awal untuk grup tersebut (aturan, diff, dan daftar berkas yang berubah)
sudah melebihi 80% dari `MAX_TOKENS = 200000` bahkan sebelum model merespons.
OCR melewati grup itu dan melanjutkan peninjauan. Dalam mode JSON, peringatan
ini juga muncul di `warnings`.

`MAX_TOKENS` hanya membatasi **prompt**. Keluaran model dibatasi secara
terpisah oleh `MAX_COMPLETION_TOKENS` (`16384`), sehingga peringatan ini
selalu berkaitan dengan ukuran masukan.

Cara mengatasinya.

- Tambahkan berkas ke daftar `exclude` jika berkas dihasilkan secara otomatis.
- Pecah refaktor besar menjadi commit yang lebih kecil.
- Gunakan mode `--commit` untuk meninjau rangkaian commit kecil satu per satu, alih-alih meninjaunya sekaligus dalam mode ruang kerja.

### Tahap perencanaan lama sekali meski berkasnya kecil {#plan-phase-took-forever-and-the-file-is-small}

Jalankan `ocr review --preview` terlebih dahulu. Tahap perencanaan berjalan
ketika **salah satu** ambang berikut tercapai.

- Berkas terbesar di dalam grup mengalami perubahan sedikitnya
  `PLAN_MODE_LINE_THRESHOLD` baris (default **50**), **atau**
- Grup terdiri dari setidaknya dua berkas dan total `lines.changed` mencapai
  `PLAN_MODE_GROUP_LINE_THRESHOLD` (default **100**).

Berkas kecil tetap dapat menjalani tahap perencanaan jika tergabung dengan perubahan lain yang totalnya mencapai ambang. Ini disengaja karena perencanaan membantu
untuk diff yang besar atau tersebar di banyak berkas. Diff kecil bisa saja
berada di bawah kedua ambang. Perencanaan dikendalikan oleh template yang
tertanam di OCR. Untuk mengubah perilaku dasarnya, ubah kode sumber lalu
build ulang.

### “Max tool requests reached”

```
[ocr] Max tool requests reached for src/foo.go.
```

Model menghabiskan seluruh 100 putaran penggunaan alat
(`MAX_TOOL_REQUEST_TIMES`) tanpa memanggil `task_done`. Komentar yang
sudah dikeluarkan tetap dikumpulkan dan ditampilkan. Jika ini terjadi pada
sebagian besar grup, penyebabnya biasanya salah satu dari berikut.

- Model kurang mampu mematuhi instruksi untuk memanggil `task_done` saat
  selesai. Beralihlah ke model yang lebih andal, misalnya Claude Opus.
- Suatu alat terus menghasilkan kesalahan, lalu model terus mencoba lagi.
  Periksa JSONL sesi. Keluaran alat yang sama berulang kali menandakan masalah ini.
- Grup memang besar atau membutuhkan banyak konteks, sehingga 100 putaran
  tidak cukup. Naikkan batas dengan `--max-tools <n>` (misalnya `--max-tools
  150`). Nilai positif yang digunakan menjadi batas persisnya. Nilai 1–49
  dinaikkan ke `50`, sedangkan `0` memakai nilai default template, yaitu
  `100`.
- Model sama sekali tidak mendukung pemanggilan alat native (umum pada
  model lokal). Lihat
  [“No tool calls parsed” (model lokal / Ollama)](#no-tool-calls-parsed-local-models-ollama).

### Beberapa subagen gagal. Mengapa kode keluarnya bukan nol? {#some-sub-agents-fail-why-is-the-exit-code-non-zero}

OCR menangani kegagalan tiap grup secara terpisah dan tetap memublikasikan
temuan dari grup yang sudah selesai. Kegagalan operasional seperti batas waktu,
kesalahan penyedia, dan konfigurasi yang salah membuat kode keluar perintah
bukan nol meski grup lain berhasil. Dengan begitu, CI dapat mendeteksi cakupan
yang belum lengkap. Peninjauan parsial yang hanya disebabkan oleh batas anggaran
yang dikonfigurasi tetap keluar dengan status berhasil. Periksa
`manifest.coverage.failed` dan `warnings` dalam mode JSON, atau ringkasan
teks, untuk mengetahui grup yang gagal dan apakah proses bisa dilanjutkan.

### Proses di CI jauh lebih lambat daripada di lingkungan lokal {#ci-run-is-much-slower-than-local}

Dua penyebab yang umum adalah:

- **Batas laju model** — Saat laju dibatasi, klien LLM menunggu sebelum
  mencoba lagi. Turunkan `--concurrency` (misalnya ke `4`) agar tidak
  mencapai batas sejak awal.
- **Cache belum terisi** — Jika penyedia mendukung cache prompt, proses
  pertama setelah deployment belum bisa memanfaatkannya. Proses berikutnya
  dalam rentang waktu yang sama berjalan lebih cepat.

## Keluaran dan integrasi {#output-integration}

### `--audience agent` masih menampilkan baris progres {#audience-agent-still-has-progress-lines}

Periksa apakah keluaran itu berasal dari **stderr**. Beberapa pesan progres,
misalnya peringatan atau kesalahan, dikirim ke stderr. Keluaran stdout yang
bersih dari `--audience agent` tetap *mudah diurai*. Untuk menyembunyikan
seluruh keluaran stderr, gunakan pengalihan `ocr review --audience agent 2>/dev/null`.

### Keluaran JSON berupa `{ "files_reviewed": 0, "comments": [] }` {#json-output-is-filesreviewed-0-comments}

Tidak ada berkas yang memenuhi syarat untuk ditinjau. `files_reviewed`
berada di dalam `summary` dengan nilai `0` untuk kasus ini, sementara
`comments` berada di tingkat teratas dan berisi `[]`. Objek yang sama juga
memuat `"status": "skipped"`, `"message": "Review skipped: no items were
selected."`, dan `manifest` dengan `terminal_state` bernilai `"skipped"`
serta `coverage.selected` kosong. Berkas yang tidak lolos seleksi tercantum
di `coverage.excluded` berikut `exclude_reason` masing-masing.

Peninjauan yang memeriksa berkas dan tidak menemukan masalah juga menghasilkan
**objek JSON dengan `comments: []`**. `summary.files_reviewed` menghitung
jumlah berkas yang benar-benar ditinjau, `status` bernilai `"complete"`,
dan `message` berisi `"Review complete: 0 finding(s) across N selected item(s)."`.
Kolom opsional di tingkat teratas bisa berbeda antar proses, jadi bedakan
kedua keadaan ini dengan melihat `summary.files_reviewed` atau
`manifest.terminal_state` jika keluaran peninjauan memuat manifes.
Pemanggil juga harus menangani keadaan ketika `summary` dan `manifest`
sama-sama tidak tersedia, seperti dijelaskan di bawah. `review --format json`
selalu menulis tepat satu objek JSON ke stdout. Keluaran ini tidak berupa
array langsung.

`terminal_state: "complete"` berarti peninjauan selesai untuk kumpulan
berkas yang dipilih. Berkas yang dikecualikan pada tahap seleksi (karena
ekstensi tidak didukung, aturan path, path rahasia bawaan, berkas biner atau
terhapus, atau ukuran per berkas melebihi batas) dicatat di
`manifest.coverage.excluded` dengan `exclude_reason` yang sama seperti
keluaran `--preview`. Pengecualian tersebut tidak membuat status proses
menjadi `partial`. Daftar hanya mencakup berkas yang sempat masuk tahap
seleksi. Perubahan yang dibuang lebih awal oleh penyedia diff tidak muncul
di sana, seperti perubahan di direktori yang selalu dilewati (`vendor/`
atau `node_modules/`), berkas untracked yang cocok dengan `.gitignore`,
dan setiap perubahan yang cocok dengan `.gitignore` saat meninjau commit
atau rentang.

Jika tidak ada berkas pada alur tanpa manifes, keluaran tidak memuat
`summary` maupun `manifest`, tetapi tetap mencantumkan
`"status": "skipped"`, `"message": "No supported files changed."`, dan
`"comments": []`. `tool_calls` selalu ada. `ocr scan` tidak pernah
menghasilkan manifes. Saat pemeriksaan awalnya mendeteksi bahwa tidak ada
berkas, pemindaian memakai alur ini. `ocr review` juga dapat memakai alur
yang sama jika pembuatan manifes gagal dan pemeriksaan awal mendeteksi tidak
ada berkas. Metadata opsional seperti `llm` atau `trace_id` mungkin tersedia.

### Di mana JSONL sesi disimpan? {#where-do-session-jsonls-live}

```
~/.opencodereview/sessions/<path-encoded-repo-path>/<session-id>.jsonl
```

Path repositori dikodekan dengan mengganti `/` dan `\` menjadi `-`, serta
`:` menjadi `_` (misalnya `/Users/foo/my-repo` → `Users-foo-my-repo`).
Telusuri sesi dengan `ocr viewer`. Untuk menghapus riwayat, hapus direktorinya.
OCR akan membuat ulang path yang sudah dikodekan saat dijalankan lagi.

## Kinerja dan biaya {#performance-cost}

### Bagaimana cara melihat biaya penggunaan token? {#how-can-i-tell-what-tokens-cost-what}

Aktifkan telemetri.

```bash
ocr config set telemetry.enabled true
ocr config set telemetry.exporter console
ocr review
```

Di putaran utama peninjauan, panggilan LLM menghasilkan span `llm.request`
dan dicatat sebagai metrik. Pantau `ocr.llm.tokens_used` (pencacah berlabel
`model` dan `type`), `ocr.llm.requests_total` (pencacah berlabel `model`
dan `status`), serta `ocr.llm.request_duration_seconds` (histogram berlabel
`model`). Eksportir konsol mencetak nilai agregat ini langsung di keluaran.
Untuk dashboard, beralihlah ke eksportir OTLP dan kirim datanya ke sistem
metrik Anda. Lihat [Telemetri](../telemetry/).

### Mengapa peninjauan saya mahal? {#why-are-my-reviews-so-expensive}

Beberapa pengaturan yang paling berpengaruh adalah:

- Preset kedalaman peninjauan menentukan jumlah putaran setiap grup.
  `low` = 1, `medium` (default) = 2, dan `high` = 3. Biaya kurang lebih
  sebanding dengan jumlah putaran. Opsi `--effort low` paling efektif
  menurunkan biaya, sedangkan `--effort high` paling mahal.
- Tahap perencanaan aktif jika sedikitnya 50 baris berubah pada berkas terbesar di dalam grup, atau jika jumlah baris yang berubah pada grup berisi setidaknya dua berkas mencapai 100 atau lebih.
  Tahap ini membutuhkan satu panggilan LLM tambahan per grup. **Menaikkan**
  ambang tersebut menurunkan biaya, sedangkan menurunkannya membuat lebih
  banyak grup melewati tahap perencanaan dan menaikkan biaya. Nilai nol
  berperilaku berbeda untuk kedua pengaturan. `PLAN_MODE_LINE_THRESHOLD`
  bernilai `0` atau kurang berarti *selalu jalankan perencanaan*. Ini
  pengaturan termahal. Sebaliknya, `PLAN_MODE_GROUP_LINE_THRESHOLD` bernilai
  `0` menonaktifkan pemeriksaan ambang grup. Dengan begitu, panggilan
  perencanaan dapat dihemat jika ambang grup semula menjadi satu-satunya
  pemicu. Lihat “Tahap perencanaan lama sekali meski berkasnya kecil” di
  atas untuk aturan pemicu.
- `MAX_TOOL_REQUEST_TIMES = 100` menyediakan banyak putaran. Model yang
  memakai semua putaran akan menghasilkan percakapan yang lebih panjang
  (lebih banyak token) dibandingkan model yang selesai dalam tiga putaran.
  Model yang lebih andal biasanya selesai lebih cepat. Jika Anda menaikkan
  batas melalui `--max-tools` untuk menangani “max tool requests reached”,
  biaya per grup akan meningkat kira-kira sebanding dengan batasnya.
- Kompresi memori juga membutuhkan panggilan LLM. Subtugas yang panjang harus
  membayar putaran kompresi di samping putaran peninjauan.
- Secara default, jika ada setidaknya empat berkas dan pengelompokannya belum
  jelas, OCR dapat mengirim satu permintaan tambahan ke LLM sebelum peninjauan
  paralel dimulai. Meski panggilan `submit_review_groups` singkat, model bisa
  menghabiskan banyak token untuk penalaran. Periksa durasi dan jumlah token
  keluaran di penampil sesi.

### Bagaimana cara mengurangi panggilan LLM? {#how-do-i-reduce-llm-calls}

- Tambahkan daftar `include` agar OCR hanya meninjau berkas yang Anda
  perlukan.
- Turunkan `--concurrency` jika akun Anda menerapkan tarif untuk lonjakan
  penggunaan.
- Berikan `--background`. Konteks yang lebih jelas di awal terkadang
  memungkinkan model selesai tanpa bolak-balik memanggil `file_read` atau
  `code_search`.

## Privasi dan keamanan {#privacy-security}

### Apakah OCR mengirim kode saya ke layanan lain? {#does-ocr-send-my-code-anywhere}

OCR mengirim **diff** dan cuplikan opsional dari alat pembaca ke endpoint
LLM yang Anda konfigurasi. JSONL sesi dan berkas aturan tetap tersimpan
secara lokal.

Jika telemetri aktif, flag `content_logging` diteruskan melalui lapisan
konfigurasi. Namun, saat ini flag tersebut **tidak** mengendalikan jalur kode
apa pun. Isi prompt dan respons tidak diekspor ke kolektor terlepas dari
nilai flag. Anggap pengaturan ini dicadangkan untuk penggunaan mendatang dan biarkan nilainya `false` di produksi. Lihat
[Telemetri](../telemetry/#content-logging).

### Bisakah saya menyamarkan rahasia sebelum dikirim ke LLM? {#can-i-redact-secrets-before-they-re-sent-to-the-llm}

Belum ada fitur bawaan. Alur kerja yang disarankan adalah:

1. Jangan commit rahasia ke repositori Anda.
2. Sertakan berkas yang diketahui berisi data hash ke dalam `exclude`.
3. Gunakan filter `git diff --no-textconv` atau penyamaran sebelum commit
   untuk menjaga agar rahasia tidak masuk ke diff.

Fitur aturan penyamaran direncanakan. Ikuti perkembangannya di
[pelacak issue](https://github.com/alibaba/open-code-review/issues).

## Lain-lain {#misc}

### Di mana catatan perubahannya? {#where-s-the-changelog}

[GitHub Releases](https://github.com/alibaba/open-code-review/releases)
memuat catatan tiap rilis yang dihasilkan dari Conventional Commits.

### Apakah OCR mendukung sistem kontrol versi selain Git? {#does-ocr-support-non-git-vcs}

Belum. Penyedia diff menjalankan perintah `git`. SVN, Mercurial, dan
sistem lain membutuhkan penyedia baru. Issue untuk dukungan Hg masih terbuka dan dapat dilihat [di sini](https://github.com/alibaba/open-code-review/issues).

### Mengapa nama binernya `opencodereview`, tetapi perintah CLI-nya `ocr`? {#why-is-the-binary-called-opencodereview-but-the-cli-is-ocr}

Biner statis yang dipublikasikan di rilis memakai nama proyek
(`opencodereview`). Pembungkus NPM memasangnya dengan nama pendek `ocr`
agar mudah diketik. Jika mem-build dari kode sumber, hasilnya berupa
`dist/opencodereview` (`dist/opencodereview.exe` di Windows). Salin biner
itu dengan nama `ocr` ke direktori dalam `$PATH` Anda.

### Bagaimana cara menghapus OCR? {#how-do-i-uninstall}

```bash
npm uninstall -g @alibaba-group/open-code-review        # NPM install
sudo rm /usr/local/bin/ocr                              # binary install
rm -rf ~/.opencodereview                                # all state
```

OCR hanya menulis di `~/.opencodereview`, dengan pengecualian unduhan
biner melalui NPM. Menghapus direktori ini akan menghapus riwayat,
konfigurasi, dan aturan per pengguna.

## Lihat juga {#see-also}

- [Konfigurasi](../configuration/) — Penentuan endpoint LLM dan kunci konfigurasi.
- [Aturan Peninjauan](../review-rules/) — Penyaring berkas dan penentuan aturan.
- [Penampil Sesi](../viewer/) — Pemeriksaan sesi peninjauan terdahulu.
- [Telemetri](../telemetry/) — Penggunaan token dan metrik LLM.
