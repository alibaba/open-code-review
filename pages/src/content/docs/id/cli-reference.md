---
title: Referensi CLI
sidebar:
  order: 6
---

Referensi lengkap untuk setiap subperintah dan flag `ocr`, serta perilaku
kode keluarnya.

## Penggunaan umum {#global-usage}

```text
OpenCodeReview - AI-Powered Code Review CLI

Usage:
  ocr [command]

Commands:
  review, r    Start a code review
  rules        Inspect and debug review rules
  config       Manage configuration settings
  llm          LLM utility commands
  viewer       Start the WebUI session viewer
  session, sessions  List and inspect saved review sessions
  version      Show version information

Examples:
  ocr review --from master --to dev        Review diff range
  ocr review --commit abc123               Review a single commit
  ocr review --background "Focus on auth"                                           Review with inline context
  ocr review -B ./docs/requirements.md                                              Review with context file
  ocr config provider                      Interactive provider setup
  ocr config model                         Interactive model selection
  ocr config set llm.model opus-4-6        Set a config value
  ocr llm test                             Test LLM connectivity
  ocr llm providers                        List built-in providers
  ocr session list                         List saved review sessions
  ocr version                              Show version info

Use "ocr review -h" for more information about review.
Use "ocr rules -h" for more information about rules.
Use "ocr config" for more information about config.
Use "ocr llm" for more information about LLM utilities.
Use "ocr session -h" for more information about session inspection.

GitHub: https://github.com/alibaba/open-code-review
```

## Flag global {#global-flags}

Flag ini tersedia di setiap perintah dan dapat diletakkan sebelum atau
sesudah subperintah (`ocr --color=never review` setara dengan
`ocr review --color=never`).

| Flag | Default | Kegunaan |
| --- | --- | --- |
| `--color <auto\|always\|never>` | `auto` | Menentukan kapan warna ANSI disertakan. `auto` hanya memberi warna jika stdout berupa terminal, sehingga piping atau pengalihan menghasilkan teks biasa. `always` mempertahankan warna saat melewati pipe, misalnya untuk `\| less -R`. |

Keluaran teks berupa teks biasa jika stdout bukan terminal, sehingga aman
untuk diteruskan lewat pipe.

```bash
ocr review --commit HEAD | gh issue comment 123 --body-file -
```

`TERM=dumb` juga menonaktifkan warna.

## Ringkasan perintah {#command-summary}

| Perintah | Alias | Kegunaan |
| --- | --- | --- |
| `ocr review` | `ocr r` | Menjalankan peninjauan kode dan menghasilkan komentar. |
| `ocr scan` | `ocr s` | Memindai isi berkas secara utuh tanpa memerlukan diff Git. |
| `ocr rules check <file>` | — | Menampilkan aturan yang berlaku untuk path berkas tertentu dan sumber aturan tersebut. |
| `ocr config set <key> <value>` | — | Menyimpan nilai konfigurasi ke `~/.opencodereview/config.json`. |
| `ocr config unset custom_providers.<name>` | — | Menghapus penyedia kustom. Jika penyedia sedang aktif, `provider` dan `model` aktif juga dikosongkan. |
| `ocr config provider` | — | Menampilkan TUI interaktif untuk menyiapkan penyedia. |
| `ocr config model` | — | Menampilkan TUI interaktif untuk memilih model. |
| `ocr llm test` | — | Mengirim permintaan chat singkat untuk memeriksa endpoint yang dikonfigurasi. |
| `ocr llm providers` | — | Mencantumkan semua penyedia LLM bawaan. |
| `ocr session list` | `ocr sessions list`, `ocr session ls` | Mencantumkan sesi peninjauan yang tersimpan. |
| `ocr session show <id>` | `ocr sessions show <id>` | Memeriksa sebuah sesi dan checkpoint tiap berkas. |
| `ocr session comments <id>` | `ocr sessions comments <id>` | Mencetak komentar tinjauan yang tercatat dalam sebuah sesi. |
| `ocr session compare <before> <after>` | `ocr session diff <before> <after>` | Membandingkan temuan dua sesi: baru, masih ada, sudah ditangani, dan belum ditinjau. |
| `ocr session export [id]` | — | Mengekspor satu sesi sebagai berkas HTML mandiri. |
| `ocr session rm <id>` | `ocr session delete <id>`, `ocr session remove <id>` | Menghapus satu sesi peninjauan yang tersimpan. |
| `ocr viewer` | — | Menjalankan antarmuka web lokal untuk menelusuri sesi peninjauan terdahulu (`localhost:5483`). |
| `ocr version` | — | Mencetak versi, commit, platform, tanggal build, dan URL GitHub. |

`ocr` dan `ocr -h` mencetak petunjuk penggunaan umum. Setiap subperintah
juga menerima `-h` / `--help`.

## `ocr review`

Perintah utama ini menentukan diff Git, mengelompokkan berkas yang berubah
berdasarkan keterkaitannya, menjalankan satu subagen per grup, lalu mengumpulkan
dan mencetak komentar tinjauan. Laporan akhir `review` dan `scan`
mengurutkan temuan dari tingkat keparahan terendah hingga tertinggi dalam
format teks, JSON, dan SARIF: `low`, `medium`, `high`, lalu `critical`.
Temuan tanpa tingkat keparahan atau dengan nilai yang tak dikenali muncul
sebelum `low`. Temuan dengan tingkat yang sama mengikuti urutan
pengumpulannya, yang bisa berbeda antar proses paralel.

### Sintaks {#synopsis}

```text
ocr review [flags]
ocr r      [flags]   (alias)
```

Tanpa flag, OCR berjalan dalam **mode ruang kerja** dan meninjau semua
perubahan staged, unstaged, dan untracked di repositori direktori saat ini.

### Flag {#flags}

| Flag | Singkatan | Default | Keterangan |
| --- | --- | --- | --- |
| `--repo <path>` | — | direktori saat ini | Root repositori Git. |
| `--from <ref>` | — | — | Ref sumber sebagai titik awal diff (misalnya `main`). |
| `--to <ref>` | — | — | Ref tujuan sebagai titik akhir diff (misalnya `feature-branch`). Jika disetel, OCR menghitung `merge-base(from, to)..to`. Jika `--from` disetel tanpa `--to`, tujuan default adalah `HEAD` (hanya perubahan yang sudah di-commit, seperti `git diff <from>...HEAD`). |
| `--commit <sha>` | `-c` | — | Commit tunggal yang akan ditinjau dengan membandingkannya dengan induknya. |
| `--preview` | `-p` | `false` | Menjalankan rangkaian penyaringan tanpa memanggil LLM. Mencetak daftar berkas dan alasan pengecualian. Mendukung `--format json`. `--format sarif` tidak didukung karena pratinjau tidak memiliki temuan akhir untuk dikeluarkan. |
| `--no-filter` | — | `false` | Mempertahankan semua komentar dari setiap subtugas dengan melewati verifikasi global dan penghapusan duplikat. |
| `--resume <session-id>` | — | — | Melanjutkan sesi peninjauan rentang, commit, atau ruang kerja sebelumnya yang kompatibel. |
| `--format <fmt>` | `-f` | `text` | `text` (mudah dibaca manusia), `json` (array komentar yang bisa diurai mesin), atau `sarif` (laporan SARIF 2.1.0 untuk GitHub Code Scanning). |
| `--output <path>` | `-o` | stdout | Menulis hasil peninjauan ke berkas UTF-8 (`-` berarti stdout). Berkas baru dibuat saat pertama kali ditulis sehingga proses yang gagal tidak mengubah berkas yang sudah ada. Format teks otomatis menghapus kode warna ANSI. |
| `--audience <who>` | — | `human` | `human` mengalirkan baris progres (ke stderr jika `--format` bernilai `json` atau `sarif`, sehingga stdout tetap berisi satu dokumen yang bisa diurai). `agent` menyembunyikan progres sepenuhnya dan hanya mencetak ringkasan akhir atau JSON. |
| `--background <text>` | `-b` | — | Konteks kebutuhan atau bisnis opsional yang disisipkan ke prompt perencanaan dan prompt utama. |
| `--background-file <path>` | `-B` | — | Path ke berkas Markdown untuk konteks peninjauan. Jika kedua opsi disetel, opsi ini lebih diutamakan daripada `--background`. |
| `--exclude <patterns>` | — | — | Pola bergaya gitignore yang dipisahkan koma untuk mengecualikan berkas. Digabungkan dengan bagian `excludes` di `rule.json`. |
| `--concurrency <n>` | — | `8` | Jumlah maksimum subtugas yang dapat ditinjau secara paralel. |
| `--timeout <minutes>` | — | `15` | Batas waktu per subtugas, termasuk panggilan LLM, alat, dan jeda sebelum mencoba lagi. Nilai `0` menonaktifkan batas waktu subtugas saja. Batas waktu masing-masing permintaan diatur oleh `OCR_LLM_TIMEOUT` atau `timeout_sec` milik penyedia, dalam detik (default `300`). Batas subtugas bertambah sebanding dengan jumlah putaran peninjauan, misalnya 15/30/45 menit untuk low/medium/high. |
| `--effort <level>` | — | `medium` | Preset kedalaman peninjauan: `low` (1 putaran), `medium` (2 putaran), dan `high` (3 putaran). Putaran tambahan membantu menjaring lebih banyak temuan dengan kenaikan biaya yang sebanding. Mengesampingkan pengaturan `effort` yang tersimpan untuk proses ini. |
| `--rule <path>` | — | — | Path ke berkas aturan peninjauan JSON kustom. Mengesampingkan `rule.json` di tingkat proyek dan global. |
| `--max-tools <n>` | — | default template | Jumlah maksimum putaran pemanggilan alat per subtugas. Nilai `0` memakai default template (`100`), dan nilai 1–49 dinaikkan ke `50`. Nilai positif hasil penentuan menjadi batas persisnya. |
| `--max-tokens <n>` | — | konfigurasi atau default template | Batas atas token prompt (masukan) per subtugas untuk Peninjauan dan Analisis. Nilai default template adalah `200000`. Mengesampingkan pengaturan `max_tokens` yang tersimpan untuk proses ini. Batas keluaran diatur terpisah. Lihat `MAX_COMPLETION_TOKENS`. |
| `--analysis` | — | nonaktif | Menjalankan analisis Perilaku/Dampak bersama peninjauan baru dalam mode ruang kerja, commit, atau rentang (hanya teks atau JSON). Dalam mode ruang kerja, kedua tugas menggunakan satu snapshot privat. Penyuntingan setelah snapshot diambil tidak ikut ditinjau. Alat MCP eksternal tidak dijalankan untuk snapshot karena sumber bacaannya tidak bisa dikunci. Jika pengambilan snapshot gagal, kedua tugas tidak dimulai. Tidak kompatibel dengan pratinjau atau melanjutkan sesi. Analisis mendapat 300 putaran penyelidikan yang terpisah dari `--max-tools`, ditambah paling banyak satu putaran khusus untuk menyerahkan hasil jika anggaran habis. Analisis yang gagal atau dilewati tidak mengubah status keluar Peninjauan. |
| `--analysis-max-tokens-budget <n>` | — | `0` (tanpa batas) | Menyetel batas lunak total token masukan dan keluaran khusus Analisis. Satu permintaan tambahan ke model dapat berjalan bersamaan dengan Peninjauan. Lihat `analysis_meta.usage` dan `analysis_meta.execution_status` di JSON. |
| `--max-tokens-budget <n>` | — | `0` (tanpa batas) | Membatasi total penggunaan token masukan dan keluaran untuk peninjauan. Diperiksa sebelum tiap putaran LLM. Subtugas yang sudah melampaui anggaran mendapat satu putaran terakhir untuk menyerahkan temuan dan dilaporkan sebagai `failed(budget)`. Subtugas berikutnya tidak dikirim dan CLI mengeluarkan hasil yang tersedia. |
| `--provider <name>` | — | — | Memilih penyedia yang sudah dikonfigurasi untuk proses ini. Nama di bawah `providers` dan `custom_providers` dapat digunakan. |
| `--model <name>` | — | — | Mengesampingkan model LLM yang sudah ditentukan untuk proses ini (misalnya `claude-opus-5-5`). |
| `--max-git-procs <n>` | — | `16` | Jumlah maksimum subproses Git yang dapat berjalan bersamaan untuk Peninjauan dan Analisis. |

> Flag mode saling eksklusif. Gunakan pasangan `--from`/`--to`, gunakan
> `--commit`, atau lewati keduanya untuk mode ruang kerja. Menggabungkan kedua
> mode itu langsung menghasilkan kesalahan.
> Setiap peninjauan ruang kerja mengambil snapshot satu kali atas berkas
> yang dilacak dan berkas untracked yang tidak diabaikan, tanpa mengubah
> indeks, ref, atau penyimpanan objek Anda. Patch, alat pembaca kode sumber,
> dan nomor baris komentar memakai snapshot yang sama. Penyuntingan
> selanjutnya baru masuk ke peninjauan berikutnya. Tidak ada server MCP
> eksternal atau perintah persiapan yang dijalankan.
> Berkas untracked yang lebih besar dari 8 MiB dilewati hanya jika path-nya
> baru dibandingkan dengan basis. Pratinjau dan Peninjauan mencantumkan
> path tersebut (`snapshot_size_limit` dalam JSON). Jika path sudah ada di
> basis atau berupa berkas `.gitattributes` pada tingkat mana pun, pengambilan
> snapshot dihentikan karena atribut itu bisa memengaruhi cara peninjauan
> berkas lain. Penggabungan yang belum diselesaikan, submodul, indeks
> skip-worktree atau split index, dan penggantian tampilan Git yang tidak
> didukung tetap mencegah pengambilan snapshot. Pembacaan langsung tidak
> tersedia sebagai cadangan.

Peninjauan ruang kerja, termasuk `--preview` dan `--resume`, melewati
repositori Git bersarang yang untracked. Berkas di dalamnya tidak tersedia
bagi alat pembaca kode sumber. Pengambilan snapshot dihentikan jika
repositori bersarang menggantikan berkas atau direktori dari revisi basis.
Submodul yang dilacak tetap tidak didukung.

`--preview` dalam mode ruang kerja memakai seleksi yang sama pada snapshot
sementara, tanpa menyalin berkas baru biasa di direktori dependensi yang
dikecualikan seperti `node_modules/`. Pratinjau tidak membuat sesi atau
menghubungi model.

Peninjauan ruang kerja memuat aturan proyek dan memvalidasi referensinya
saat proses dimulai, secara terpisah dari snapshot kode. Masukan aturan yang
diabaikan Git tetap berlaku, tetapi tidak diekspos sebagai kode. Referensi
yang tidak valid menghentikan peninjauan. Teks dan filter aturan yang telah
ditentukan dipertahankan selama proses berlangsung dan disertakan dalam
hash konfigurasi aturan. Aturan global dan masukan `--rule` yang ditentukan
secara eksplisit juga dimuat satu kali saat proses dimulai.

> `--resume` berlaku untuk peninjauan rentang, commit, dan ruang kerja.
> Opsi ini tidak dapat digunakan bersamaan dengan `--preview`.

### Pemilihan LLM untuk satu proses {#per-run-llm-selection}

`review` dan `scan` menerima `--provider` dan `--model`. Penggantian ini
hanya berlaku saat perintah dijalankan dan tidak mengubah konfigurasi tersimpan.

```bash
ocr review --provider anthropic --model claude-opus-5-5 --format json
ocr scan --provider openai-responses --model gpt-6.2-sol --format json
```

`--provider` yang diberikan secara eksplisit memilih entri dari
`providers` atau `custom_providers` sebelum proses pencarian sumber biasa.
Tanpa `--provider`, OCR memakai urutan sumber yang sudah ada: konfigurasi
tersimpan, konfigurasi lingkungan `OCR_LLM_*` yang lengkap, konfigurasi
lingkungan Claude Code yang lengkap, lalu berkas rc shell. `--model`
mengganti model dalam sumber yang terpilih tanpa mengubah urutan sumber
tersebut. Konfigurasi yang tidak lengkap dilewati tanpa digabung dengan
sumber lain. Kredensial penyedia bawaan yang dipilih masih dapat berasal
dari variabel lingkungan yang didukungnya.

Untuk penyedia bawaan, `--model` menerima ID di luar daftar saran model
pada `ocr config model`. Jika ID tidak tercantum dalam daftar bawaan maupun
`providers.<name>.models`, OCR mengirim peringatan ke stderr dan
menyerahkan validasi ke penyedia. Penyedia kustom tetap mengikuti aturan
validasi `--model` yang sudah ada.

### Mode {#modes}

#### Mode ruang kerja (default) {#workspace-mode-default}

```bash
ocr review
```

OCR membandingkan snapshot ruang kerja dengan `HEAD` (atau pohon kosong
sebelum commit pertama). Snapshot mencakup perubahan staged dan unstaged
serta berkas untracked yang tidak diabaikan. Jika suatu berkas dimasukkan
ke staging lalu disunting, yang ditinjau adalah isinya saat snapshot diambil.
Diff kosong tidak membuat OCR beralih ke indeks. Gunakan `--preview` untuk
melihat berkas yang akan dipilih.

#### Mode rentang {#range-mode}

```bash
ocr review --from main --to feature-branch
```

OCR menghitung `merge-base(main, feature-branch)..feature-branch`, sehingga
Anda hanya melihat diff yang _dibuat oleh_ branch fitur. Perubahan lain yang
masuk ke `main` setelah branch tersebut dibuat tidak disertakan.

#### Mode commit {#commit-mode}

```bash
ocr review --commit abc123
ocr review -c abc123
```

Meninjau diff yang dihasilkan oleh `git show abc123`, yaitu perubahan yang
diperkenalkan oleh satu commit tersebut.

Peninjauan commit dan rentang melewati path perubahan yang cocok dengan
`.gitignore` di root commit sasaran (`--commit` atau hasil penentuan
`--to`), dan menggunakan commit tersebut sebagai acuan alih-alih pohon
kerja. Verify dan Analisis memakai aturan yang sama untuk daftar perubahan.
Berkas yang diabaikan tetap dapat dibaca sebagai konteks. Di semua mode,
`--exclude` dan pengecualian dalam `rule.json` mencegah alat Verify dan
Analisis membaca berkas atau patch yang cocok, menelusuri isinya, atau
mencarinya berdasarkan nama di kedua sisi perbandingan. Daftar perubahan
masih dapat menampilkan path dan alasan pengecualian. Jika nama berkas
berubah, kecocokan pada salah satu path menyembunyikan seluruh patch.
Path yang tidak cocok tetap dapat dibaca sebagai konteks di sisinya sendiri.

Dalam klon parsial, Analisis membaca objek lokal terlebih dahulu. Jika blob
yang dibutuhkan tidak tersedia, Git mengambilnya dari promisor remote yang
dikonfigurasi, sesuai pembatasan pengambilan sesuai kebutuhan dan
pembatasan transport Git. Hal ini juga berlaku ketika Analisis membaca
berkas yang tidak berubah sebagai konteks. Analisis menonaktifkan prompt
kredensial Git. Jika memakai perintah SSH atau helper kredensial kustom,
konfigurasikan agar berjalan tanpa prompt. Analisis tidak melakukan checkout
berkas atau mengambil seluruh riwayat. Tidak perlu menambahkan opsi OCR.

Dengan `--analysis`, satu ID sesi membuka satu laporan dengan tab
Peninjauan dan Analisis di `ocr viewer`. Tab Analisis menampilkan status
penyelidikan, berkas yang berubah dan termasuk dalam cakupan (bukan daftar
berkas yang dibaca), penilaian model, dan bukti yang dikutip. Pilih referensi
bernomor dalam teks untuk membaca buktinya, atau perluas bagian **Evidence**
untuk melihat pengamatan yang dikutip maupun yang tidak dikutip.
Perluas **Conversations** untuk memeriksa tiap permintaan Analisis yang
tercatat, respons model, serta panggilan dan hasil alat. Jejak ini tidak ikut
dalam ekspor HTML. Markdown, metadata hasil, bukti, dan jejak eksekusi
tersimpan di `~/.opencodereview/sessions/<encoded-repo>/<session-id>/analysis/`.
Bukti dan log dapat memuat teks kode sumber. Proses yang belum selesai
mungkin belum memiliki status akhir.

Versi build OCR dicatat sebagai `ocr_version` di `analysis/result.json`
dan `manifest.execution.ocr_version` dalam JSON peninjauan gabungan.
Untuk `--background`, `content_hash` berisi hash SHA-256 dari teks lengkap.

Dengan `OCR_RAW_LOGGING=1`, percobaan HTTP untuk Peninjauan dan Analisis
berbagi satu [rekaman mentah](../telemetry/) di
`raw/<encoded-repo>/<session-id>.jsonl` di bawah direktori penyimpanan
OCR, terpisah dari jejak eksekusi Analisis.

### Verifikasi komentar {#comment-verification}

Setelah semua kelompok dan putaran peninjauan selesai, OCR menentukan apakah komentar perlu diverifikasi bersama. `--no-filter` menonaktifkan verifikasi. Jika tidak ada kandidat, OCR tidak mengirim permintaan verifikasi.

OCR selalu mempertahankan satu kandidat tanpa verifikasi. Jika ada beberapa kandidat, OCR melewati verifikasi dan mempertahankan semuanya hanya jika **ketiga syarat** berikut terpenuhi:

- Ada 2 hingga 5 kandidat.
- Jumlah baris yang ditambahkan dan dihapus dalam berkas yang dipilih untuk ditinjau mencapai sedikitnya 100. Berkas yang dihapus seluruhnya atau tersaring tidak dihitung.
- Path kandidat cocok dengan paling banyak satu kelompok peninjauan saat ini. Path yang tidak cocok tidak dihitung sebagai kelompok. Kecocokan dengan dua kelompok memicu verifikasi meskipun ada path lain yang tidak cocok.

Verify memeriksa kemungkinan kesalahan dan duplikat terlebih dahulu. Alat ini hanya membaca kode tambahan jika perlu memastikan suatu temuan atau membandingkan kemungkinan duplikat. Verify menghapus klaim yang bertentangan dengan bukti dalam kode dan mempertahankan satu komentar asli untuk setiap kelompok duplikat, termasuk duplikat lintas berkas. Klaim yang belum diperiksa atau belum dapat dipastikan tetap ada dalam laporan sebagai `uncertain`. Verify tidak mengubah teks atau posisi komentar.

Verify menggunakan perbandingan yang sama dengan Peninjauan: commit yang telah ditetapkan untuk mode rentang atau commit (dengan basis kosong untuk commit pertama), atau snapshot ruang kerja saat peninjauan dimulai. Perubahan setelah itu tidak memengaruhi snapshot. Permintaan awal memuat semua kandidat, latar belakang jika diberikan, dan daftar berkas yang berubah. Untuk berkas yang dikecualikan, daftar hanya dapat menampilkan path dan alasan pengecualian, bukan isinya. Jika daftar perlu dipangkas, path kandidat diprioritaskan.

Verify dan Analisis perilaku membandingkan versi yang sama dan mengikuti aturan akses berkas yang sama, tetapi daftar berkas yang berubah bisa berbeda. Untuk satu commit atau rentang commit, Verify menggunakan hasil deteksi perubahan nama oleh Git saat Peninjauan. Jika ada path yang ditambahkan atau dihapus di luar cakupan yang diizinkan, Analisis hanya mendeteksi perubahan nama berkas yang isinya tetap sama agar tidak membaca berkas yang dikecualikan. Akibatnya, perubahan nama yang disertai penyuntingan bisa tercatat sebagai penghapusan dan penambahan, meskipun path yang dikecualikan tidak terkait dengan perubahan nama itu.

Verify membaca kode dan patch sesuai kebutuhan. Jika Verify berhenti lebih awal, OCR menerapkan keputusan valid yang sudah diterima dan mempertahankan kandidat lainnya. Duplikat hanya dihapus jika komentar yang mewakilinya berstatus `supported` dan dipertahankan.

Ekspor komentar sesi menampilkan hasil akhir. Saat sesi dilanjutkan, OCR menerapkan aturan yang sama pada gabungan kandidat dari checkpoint berkas yang belum disaring dan berkas yang baru ditinjau. Perubahan pada berkas yang digunakan kembali tetap dihitung, tetapi berkas itu tidak dikelompokkan ulang. Kandidat yang sebelumnya ditolak bisa muncul kembali jika verifikasi dilewati.

Dalam laporan JSON Peninjauan, `comments` hanya memuat temuan akhir. Objek `verification` di tingkat teratas mencatat `status`, `elapsed` (dibulatkan ke detik seperti `summary.elapsed`), penggunaan token (`tokens`), serta jumlah `input`, `kept`, `rejected`, dan `duplicates`. `decisions` hanya mencantumkan keputusan yang diterapkan, sesuai urutan kandidat. `kept` juga menghitung kandidat yang belum mendapat keputusan.

Setiap keputusan memuat `id` kandidat yang berlaku dalam proses itu dan `comment` asli (path, teks, dan rentang baris jika diketahui). `fact` adalah penilaian model (`supported`, `refuted`, `uncertain`), sedangkan `action` adalah tindakan yang diterapkan (`keep`, `reject`, `duplicate`). Keputusan tidak memuat alasan tertulis. `duplicate_of` menunjuk langsung ke ID kandidat yang dipertahankan, bukan indeks dalam `comments`.

`complete` berarti setiap kandidat mendapat keputusan valid. `partial` menyertakan peringatan dan `reason`, baik ada keputusan yang diterapkan maupun tidak. `skipped` berarti verifikasi dilewati (`disabled`, `no_candidates`, `review_incomplete`, atau `sparse_findings`), dengan `elapsed: "0s"` dan tanpa keputusan. `sparse_findings` berlaku untuk satu kandidat atau beberapa kandidat yang memenuhi ketiga syarat di atas.

Verify mengompresi riwayat pemeriksaan saat jendela konteks penuh. Jika putaran pemeriksaan habis tetapi anggaran token masih tersisa, Verify dapat mengirim satu permintaan terakhir khusus untuk keputusan. Jika anggaran token kumulatif habis, Verify tidak mengirim permintaan baru, termasuk untuk kompresi. Keputusan dari permintaan yang sudah dikirim tetap berlaku.

### Melanjutkan peninjauan yang terputus {#resuming-interrupted-reviews}

Setiap kali `ocr review` berjalan, log sesi lokal disimpan di
`~/.opencodereview/sessions/`. Keluaran teks yang berhasil hanya memuat
hasil peninjauan tanpa mencetak ID sesi. Gunakan `ocr session list/show`
untuk menemukan sesi tersimpan, atau gunakan `--format json` agar
`session_id` disertakan dalam keluaran yang dapat diurai mesin. Jika
peninjauan terputus, lihat daftar sesi tersimpan dan lanjutkan dari satu
sesi dengan sasaran peninjauan yang sama.

```bash
ocr session list
ocr session show <session-id>
ocr session comments <session-id>
ocr review --from main --to feature-branch --resume <session-id>
ocr review --commit abc123 --resume <session-id>
ocr review --resume <session-id>   # workspace (no mode flags)
```

Aturan untuk melanjutkan sesi sengaja dibuat ketat. Checkpoint hanya
digunakan kembali jika proses lanjutan akan meninjau masukan yang sama
dengan sesi induknya.

- Peninjauan ruang kerja hanya dapat dilanjutkan jika pohon kerja yang
  ditinjau belum berubah. Commit basis dan perubahan yang belum di-commit
  harus sama. Mode ini tidak memiliki commit pengguna yang dapat dikunci
  seperti pada mode rentang atau commit. `--resume` mengambil snapshot satu
  kali, memverifikasi patch terpilih, dan menggunakan snapshot yang sama
  untuk sisa tugas Peninjauan. Tidak perlu snapshot sebelumnya atau SHA
  commit sementara. Sesi lama yang membaca berkas secara langsung dapat
  dilanjutkan jika masukannya yang tercatat dapat diverifikasi. Jika
  penyedia lama mungkin memilih suatu berkas yang dilewati, proses
  lanjutan ditolak. Jika atribut Git mengubah baris tambahan dibandingkan
  checkpoint pembacaan langsung yang terverifikasi, berkas itu ditinjau
  lagi. Proses lanjutan tidak memulai Analisis atau membaca berkas sumber
  secara langsung. Identitas dihitung dari diff yang dipilih dan diurai,
  sehingga memasukkan berkas teks reguler baru ke staging atau mengubah
  baris baru terakhir tidak mengubah identitasnya. Baris baru dalam
  target symlink tetap berpengaruh. Perubahan akhiran baris LF/CRLF saja
  pada teks menghasilkan diff ternormalisasi yang sama sehingga proses
  masih bisa dilanjutkan. Perubahan isi mengubah diff dan ditolak.
- Mode peninjauan harus sama. Sesi rentang tidak bisa dilanjutkan dalam
  mode commit.
- Masukan hasil penentuan harus sama. _Penulisan_ ref tidak dibandingkan.
  `abc1234` dan `abc1234def` menunjuk ke commit yang sama. Namun, jika ref
  itu kini menghasilkan diff yang berbeda atau aturan maupun filter
  mengubah kumpulan berkas terpilih, seluruh proses lanjutan ditolak.
- Perubahan penyedia atau model harus diminta secara eksplisit dengan
  `--provider` / `--model`. Perubahan lewat konfigurasi atau variabel
  lingkungan ditolak.
- Sesi induk harus memiliki manifes proses, karena masukan akan
  diverifikasi terhadap manifes itu. Setelah pengiriman tugas berkas
  dimulai, Ctrl-C membatalkan peninjauan dengan tertib dan merekam
  manifes, sehingga checkpoint yang lengkap masih dapat dilanjutkan.
  Proses yang dihentikan paksa sebelum penutupan tertib dan sesi yang
  lebih lama dari fitur manifes tidak memilikinya.
- Jika suatu kelompok berhenti sebelum putaran pertama selesai, semua berkasnya ditinjau
  ulang meskipun kelompok itu sudah melaporkan kandidat. Jika putaran berikutnya
  terhenti karena batas panggilan alat, batas token, atau kesalahan penyedia,
  checkpoint hanya menyimpan kandidat dari putaran yang sudah selesai.
  Kandidat dari putaran yang terhenti masih bisa muncul dalam laporan saat ini. Berkas kelompok
  yang selesai dapat digunakan kembali meskipun Verify menolak semua
  kandidatnya. Jika checkpoint hilang atau tidak terbaca, hanya berkas
  tersebut yang perlu ditinjau ulang.
- Jika masukan masih sama tetapi sesi induk memakai format checkpoint lama
  yang sudah disaring atau format yang tidak dikenal, OCR memberi peringatan
  dan meninjau ulang berkas tanpa mengimpor komentar lama. Perubahan format
  bukan perubahan kode sumber.
- `--preview` dan `--resume` tidak dapat digunakan bersamaan.

Jika proses lanjutan ditolak, OCR tidak membuat sesi atau manifes dan tidak
memanggil LLM.

### Keluaran {#output}

#### Teks (default, `--audience human`) {#text-default-audience-human}

Baris progres ditampilkan selama peninjauan berjalan. Setelah itu, tiap
komentar ditampilkan dalam satu blok dengan garis Unicode redup sebagai
header dan `path:start-end`, isi komentar yang dibungkus pada 100 kolom,
serta diff sebaris berwarna untuk saran penggantian jika ada. Ringkasan
proses dicetak ke stdout di bagian akhir.

```
[ocr] 17 file(s) changed, reviewing 9 in /path/to/repo
[ocr] Skipping image.png — filtered by path/extension rules
[ocr]   ▶ file_read "src/foo.go"
[ocr]   ✔ file_read (12ms)
[ocr] Plan completed for src/foo.go
…

─── src/foo.go:42-47 ───
Concurrent map access without a lock — wrap with sync.RWMutex.

- m[k] = v
+ mu.Lock(); defer mu.Unlock(); m[k] = v

…
[ocr] Summary: 9 file(s) reviewed, 14 comment(s), ~21344 token(s) used (input: ~18012, output: ~3332), 1m12s elapsed
```

#### Teks (agen, `--audience agent`) {#text-agent-audience-agent}

Keluaran komentar sama. Baris progres disembunyikan oleh penulis stdout
internal yang dapat dinonaktifkan
([`internal/stdout`](https://github.com/alibaba/open-code-review/blob/main/internal/stdout/stdout.go)).
Gunakan mode ini di CI atau saat meneruskan keluaran ke agen lain lewat pipe.

#### JSON

```bash
ocr review --format json --audience agent
```

Dokumen selalu ditulis sendiri ke stdout. Dengan `--audience human` sebagai
default, baris progres `[ocr]` dikirim ke **stderr** selama proses berjalan.
Anda dapat memantau proses yang lama dan tetap meneruskan stdout langsung
ke pengurai.

```bash
ocr review --format json > result.json   # progress still visible on the terminal
ocr review --format json | jq .summary   # stdout is a single JSON document
```

Untuk menghilangkan baris progres seluruhnya, gunakan `--audience agent`
atau buang keluaran stderr dari shell dengan `2>/dev/null`.

```json
{
  "status": "success",
  "llm": {
    "provider": "anthropic",
    "model": "claude-opus-5-5"
  },
  "summary": {
    "files_reviewed": 9,
    "comments": 1,
    "total_tokens": 21344,
    "input_tokens": 18012,
    "output_tokens": 3332,
    "elapsed": "1m12s"
  },
  "comments": [
    {
      "path": "src/foo.go",
      "content": "Concurrent map access without a lock — wrap with sync.RWMutex.",
      "start_line": 42,
      "end_line": 47,
      "existing_code": "m[k] = v",
      "suggestion_code": "mu.Lock(); defer mu.Unlock(); m[k] = v",
      "thinking": "Looking at line 42, the map …"
    }
  ]
}
```

Kolom tingkat teratas:

| Kolom | Keterangan |
| --- | --- |
| `status` | Jika keluaran berisi `manifest`, nilainya adalah status akhir manifes, yaitu `complete`, `partial`, `failed`, atau `skipped`. Jika tidak ada manifes, nilainya `success`, `completed_with_warnings`, atau `completed_with_errors`. `skipped` juga berlaku jika tidak ada berkas yang didukung. |
| `llm` | Identitas LLM hasil penentuan. `model` yang sudah dinormalisasi selalu tersedia. `provider` hanya ada untuk penyedia bernama yang sudah dikonfigurasi. |
| `message` | Opsional. Ringkasan yang mudah dibaca manusia, misalnya `"No comments generated. Looks good to me."`. |
| `summary` | Opsional. Agregat proses: `files_reviewed`, `comments`, `total_tokens`, `input_tokens`, `output_tokens`, `cache_read_tokens` (omitempty), `cache_write_tokens` (omitempty), dan `elapsed`. Dihilangkan jika proses berstatus `skipped`. |
| `comments` | Selalu ada dan bisa kosong. Kolom setiap komentar mengikuti contoh di atas. |
| `verification` | Khusus Peninjauan. Status [verifikasi komentar](#comment-verification), durasi, jumlah kandidat menurut hasil, dan keputusan yang diterapkan beserta komentar aslinya. |
| `tool_calls` | Jumlah panggilan alat dari kelompok peninjauan dan verifikasi global, termasuk `submit_verdicts`. Percobaan yang gagal tetap dihitung meskipun percobaan ulang berhasil. Rincian kegagalan menggunakan urutan panggilan bersama dan kunci tugas `__verify__` untuk verifikasi. |
| `warnings` | Opsional. Ada jika satu atau beberapa subagen gagal. Setiap entri menjelaskan berkas yang terdampak dan kesalahannya. |
| `session_id` | Opsional. Ada pada proses peninjauan yang disimpan. Berikan nilai ini ke `ocr review --resume <session-id>` untuk melanjutkan peninjauan yang kompatibel. |
| `resume` | Opsional. Ada pada proses lanjutan dan berisi `resumed_from`, `reused_files`, `rerun_files`, `previous_model`, dan `current_model`. |

Jika tidak ada berkas yang memenuhi syarat untuk ditinjau, mode JSON
mengeluarkan objek berstatus `skipped` agar pemanggil bisa membedakan
keadaan “tidak ada perubahan” dan “tidak ada temuan”.

```json
{
  "status": "skipped",
  "message": "No supported files changed.",
  "llm": {
    "provider": "anthropic",
    "model": "claude-opus-5-5"
  },
  "comments": []
}
```

### Kode keluar {#exit-codes}

| Kode | Arti |
| --- | --- |
| `0` | Peninjauan selesai atau dilewati, mungkin tanpa komentar atau dengan peringatan yang tidak fatal. Peninjauan parsial yang hanya disebabkan oleh batas anggaran yang dikonfigurasi juga keluar dengan kode `0`. |
| `1` | Kesalahan fatal atau kegagalan operasional per grup, misalnya batas waktu terlampaui, kesalahan penyedia, atau konfigurasi yang salah. CLI mengeluarkan hasil yang tersedia sebelum mengembalikan kesalahan. |

Peringatan dicetak bersama keluaran. Dalam mode JSON, peringatan
ditambahkan ke array `warnings`. Periksa `manifest.coverage.failed`
untuk mengetahui berkas terdampak dan klasifikasi kegagalannya.

**Pemeriksaan otomatis.** `complete` menunjukkan cakupan berkas. Meskipun
panggilan `code_comment` ditolak, peninjauan tetap bisa berakhir dengan kode
keluar `0` dan `status: complete`. Panggilan berikutnya yang berhasil bisa
mengirim temuan lain, bahkan dalam tugas yang sama. Keberhasilan itu tidak
membuktikan bahwa temuan yang ditolak sudah dikirim ulang.

Jika CI mensyaratkan cakupan penuh dan tidak boleh ada pengiriman komentar
yang ditolak, pastikan `status` bernilai `complete` dan nilai
`tool_calls.failure_by_tool.code_comment` nol atau kunci tersebut tidak ada.
Lihat `tool_calls.failure_details` untuk rincian setiap kegagalan. Dengan
kebijakan ini, kegagalan `code_search` saja tidak menghalangi peninjauan lolos.

## `ocr scan`

Meninjau isi berkas secara utuh tanpa diff Git. Isi terkini setiap berkas
dibaca dari pohon kerja dan dikirim ke LLM. Mode ini cocok untuk mengaudit
basis kode yang belum Anda kenal atau direktori tanpa diff yang relevan.

```text
ocr scan [flags]
ocr s      [flags]   (alias)
```

Tanpa `--path`, seluruh repositori dipindai.

### Flag {#flags-2}

| Flag | Singkatan | Default | Keterangan |
| --- | --- | --- | --- |
| `--path <list>` | - | seluruh repositori | Direktori atau berkas yang akan dipindai, ditulis relatif terhadap repositori dan dipisahkan dengan koma (misalnya `internal/agent`, `internal/llm/client.go`). Path yang dipilih ditentukan dari pohon kerja. Ejaan yang persis diprioritaskan jika ada path lain di direktori yang sama dengan kapitalisasi berbeda. Ejaan dengan kapitalisasi berbeda tetap memilih berkas yang dilacak jika sistem berkas mengenalinya (Windows dan macOS dengan pengaturan default). Path yang tidak ada dianggap sebagai kesalahan. |
| `--exclude <patterns>` | - | - | Pola bergaya gitignore yang dipisahkan dengan koma untuk mengecualikan berkas (misalnya `**/generated/*,*.pb.go`). Digabungkan dengan pengecualian di `rule.json`. |
| `--output <path>` | `-o` | stdout | Menulis hasil pemindaian ke berkas UTF-8 (`-` berarti stdout). Berkas baru dibuat saat pertama kali ditulis, sehingga proses yang gagal tidak mengubah berkas yang sudah ada. Format teks otomatis menghapus kode warna ANSI. |
| `--preview` | `-p` | `false` | Mendaftar dan menyaring berkas tanpa memanggil LLM. Mencetak daftar berkas, jumlah yang bisa ditinjau dan dikecualikan, jumlah baris, serta alasan pengecualian tiap berkas. Mendukung `--format json`. `--format sarif` tidak didukung. |
| `--resume <session-id>` | - | - | Melanjutkan pemindaian sebelumnya. Gunakan `ocr session list` untuk mencari ID sesi dan gunakan kembali cakupan `--path` awal. |

```bash
ocr scan --preview                              # see what would be scanned
ocr scan --path internal/agent                  # scan one directory
ocr scan --path internal/agent,internal/llm/client.go
ocr scan --exclude '**/generated/*,*.pb.go'
```

Jalankan `ocr scan -h` untuk melihat daftar flag lengkap.

## `ocr session`

Mencantumkan dan memeriksa log sesi peninjauan lokal yang tersimpan di
`~/.opencodereview/sessions/`. Gunakan perintah ini untuk mencari ID
sesi, memeriksa status checkpoint tiap berkas, dan melanjutkan peninjauan
yang terputus.

```text
ocr session <sub-command>
ocr sessions <sub-command>   (alias)

Sub-commands:
  list, ls        List recent review sessions for the current repo
  show <id>       Show one session's metadata and per-file items
  comments <id>   Show the review comments recorded in one session
```

### `ocr session list`

```bash
ocr session list
ocr session list --limit 50
ocr session list --json
ocr session list --branch feat/my-feature --limit 5
ocr sessions ls --repo /path/to/repo --branch main --json
```

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--repo <path>` | direktori saat ini | Repositori yang sesinya ingin dicantumkan. |
| `--json` | `false` | Mengeluarkan ringkasan sesi sebagai JSON. |
| `--limit <n>` | `20` | Membatasi jumlah sesi yang dicantumkan. Gunakan `0` agar tidak dibatasi. |
| `--branch <name>` | kosong | Hanya mencantumkan sesi dengan nama branch tersimpan yang sama persis, termasuk kapitalisasi. |

Penyaringan branch berjalan sebelum `--limit` dan mempertahankan urutan
dari sesi terbaru. Jika `--branch` tidak diberikan atau bernilai kosong,
daftar tidak disaring. Saat penyaringan aktif, sesi tanpa nama branch
tercatat dikecualikan. Jika tidak ada yang cocok, mode teks menampilkan
pesan untuk branch tersebut dan mode JSON menghasilkan `[]`.

Filter menggunakan metadata sesi yang tersimpan, sehingga branch yang
sudah dihapus tetap bisa dicari tanpa melakukan checkout. Direktori
repositori yang dipilih melalui `--repo` harus masih ada, tetapi tidak
harus masih berupa checkout Git. Penyaringan tidak mengubah pemeriksaan
yang diperlukan untuk melanjutkan sesi.

### `ocr session show`

Secara default, perintah mencari sesi berdasarkan ID di seluruh repositori
yang tersimpan. Gunakan `--repo .` untuk cara pencarian sebelumnya, yang
hanya mencakup direktori saat ini.

Dengan pencarian global default, ID yang unik tetap bisa diperiksa setelah
beralih worktree atau menghapus checkout asalnya. Jika ID ditemukan di
beberapa repositori, perintah menampilkan daftar repositori tersebut dan
memerlukan `--repo` untuk memilih salah satunya. Saat ini, `--repo`
memerlukan direktori repositori yang masih ada sehingga tidak bisa
memilih sesi dengan ID ambigu jika checkout asalnya sudah dihapus.

Untuk proses lanjutan, perintah juga mencetak proses yang dilanjutkan
beserta pergantian penyedia atau model jika terjadi pergantian.

```bash
ocr session show <session-id>
ocr session show --json <session-id>
ocr session show --repo . <session-id>
ocr session show --repo /path/to/repo <session-id>
```

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--repo <path>` | semua repositori | Membatasi pencarian sesi ke direktori repositori yang masih ada ini. |
| `--json` | `false` | Mengeluarkan metadata sesi dan entri tiap berkas sebagai JSON. |

### `ocr session comments`

Mencetak semua komentar tinjauan yang tersimpan dalam sesi dengan
tampilan seperti pada keluaran terminal `ocr review`, meliputi path,
rentang baris, label tingkat keparahan, dan diff saran perbaikan.

```bash
ocr session comments <session-id>
ocr session comments --json <session-id>
ocr session comments --severity high <session-id>
ocr session comments --severity critical,high --category bug,security <session-id>
```

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--repo <path>` | direktori saat ini | Repositori yang sesinya ingin diperiksa. |
| `--json` | `false` | Mengeluarkan komentar sebagai array JSON. |
| `--severity <list>` | semua | Tingkat keparahan yang disertakan, dipisahkan dengan koma (`critical`, `high`, `medium`, `low`). |
| `--category <list>` | semua | Kategori yang disertakan, dipisahkan dengan koma (misalnya `bug`, `security`). |

### `ocr session compare`

Mengelompokkan temuan kedua sesi ke dalam empat kategori: **baru** (hanya
di sesi sesudahnya), **masih ada** (di kedua sesi), **sudah ditangani**
(hanya di sesi sebelumnya), dan **belum ditinjau** (temuan sesi sebelumnya
berada dalam berkas yang tidak diperiksa oleh sesi sesudahnya, sehingga
belum dihitung sebagai temuan yang sudah ditangani).

Temuan dicocokkan berdasarkan path, kategori, dan cuplikan bermasalah,
sehingga temuan yang hanya bergeser ke baris lain tetap dihitung sebagai
temuan yang masih ada. Jika manifes sesi sesudahnya mencatat perubahan
nama berkas, path lama dipetakan ke path baru sebelum pencocokan.

```bash
ocr session compare <before-session-id> <after-session-id>
ocr session diff <before-session-id> <after-session-id>
ocr session compare --json <before-session-id> <after-session-id>
```

Kedua sesi harus berasal dari repositori yang sama agar perintah dapat
berjalan. Jika mode peninjauannya berbeda, hanya peringatan yang dicetak
ke stderr sehingga keluaran `--json` tetap dapat diteruskan lewat pipe.

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--repo <path>` | direktori saat ini | Repositori yang sesinya ingin dibandingkan. |
| `--json` | `false` | Mengeluarkan hasil perbandingan sebagai JSON (`new`, `persisting`, `resolved`, `not_reviewed`). |

### `ocr session export`

Menampilkan satu sesi sebagai satu berkas HTML mandiri. Stylesheet dan
skrip penampil disisipkan langsung di berkas. Artefak dapat dibuka lewat
`file://` tanpa akses jaringan dan CI dapat mengarsipkan peninjauan sebagai
artefak build.

```bash
ocr session export -o review.html
ocr session export 20250601-100000-abc123 -o review.html
```

Jika ID sesi tidak diberikan, sesi terbaru untuk repositori tersebut
diekspor. Ini menjadi perilaku default karena `ocr review` yang _berhasil_
tidak pernah mencetak ID sesinya. Tanpa `-o`, HTML ditulis ke stdout.

Halaman yang diekspor memuat cuplikan kode sumber yang dicatat selama
peninjauan. Perlakukan berkas itu dengan kehati-hatian yang sama seperti
repositori sebelum memublikasikannya.

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--repo <path>` | direktori saat ini | Repositori yang sesinya ingin diekspor. |
| `--output <path>`, `-o` | stdout | Menulis HTML ke berkas alih-alih stdout. |

### `ocr session rm`

Menghapus satu sesi yang tersimpan di `~/.opencodereview/sessions/`,
termasuk laporan Analisis, bukti, dan log yang terlampir jika ada.

```bash
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --yes
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --repo ~/work/my-project
```

Cukup berikan ID agar perintah bisa dijalankan dari direktori mana pun.
Jika ID yang sama tersimpan untuk lebih dari satu repositori, perintah
mencantumkan kandidat tanpa menghapus apa pun. Gunakan `--repo` untuk
memilih satu repositori.

Perintah mencetak repositori, branch, waktu mulai, jumlah berkas, dan
jumlah komentar dalam sesi, lalu meminta konfirmasi. **Stdin noninteraktif
menjawab tidak**, jadi pipeline atau job CI harus memakai `--yes` (`-y`)
untuk melewati prompt.

Sesi dengan metadata yang tidak dapat diurai tetap bisa dihapus. Jika
sesi sama sekali tidak bisa dibaca, perintah melaporkan masalah tersebut.
Dengan `--repo`, sesi yang tercatat untuk repositori lain atau tidak
mencatat repositori akan ditolak. Hapus sesi tersebut hanya dengan ID-nya.

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--repo <path>` | semua repositori | Hanya mencari sesi di bawah repositori ini. |
| `--yes`, `-y` | `false` | Melewati prompt konfirmasi. |

## `ocr rules`

Memeriksa aturan yang diterapkan. Hanya ada satu subperintah.

```text
ocr rules check [flags] <file-path>

Flags:
  --repo <path>    Project directory to inspect (default: current directory).
                   Inside a Git worktree, rules are loaded from the worktree root.
  --rule <path>    Path to a custom rule JSON file
```

Untuk path berkas yang diberikan, OCR:

1. Menelusuri empat lapisan aturan (kustom → proyek → global → sistem).
2. Memilih kecocokan pertama.
3. Mencetak **lapisan asal**, **pola glob** yang cocok, serta
   **teks aturan** yang digunakan.

```bash
$ ocr rules check src/main/java/com/example/Foo.java
File: src/main/java/com/example/Foo.java
Source: System built-in
Pattern: **/*.java
Rule:
────────────────────────────────────────
<contents of internal/config/rules/rule_docs/java.md>
────────────────────────────────────────
```

Gunakan perintah ini untuk mencari tahu mengapa aturan kustom Anda tidak
diterapkan. Lihat [Aturan Peninjauan](../review-rules/) untuk urutan
prioritas selengkapnya.

## `ocr config`

Menyimpan kunci ke `~/.opencodereview/config.json` dan menyediakan TUI
interaktif untuk konfigurasi. Ada empat subperintah.

```text
ocr config set <key> <value>
ocr config unset <key>                     Clear a saved key
ocr config provider                        Interactive provider setup
ocr config model                           Interactive model selection
```

- **`set`** — Menulis satu nilai konfigurasi secara noninteraktif. `effort`
  menerima `low` / `medium` / `high` dan mengatur kedalaman peninjauan
  default untuk setiap proses. `--effort` dapat menggantinya saat perintah
  dijalankan.
- **`unset`** — Menghapus kunci yang tersimpan. Kunci yang didukung adalah
  `provider`, `max_tokens`, `effort`, `custom_providers.<name>`, dan
  `mcp_servers.<name>`. Menghapus `effort` memulihkan preset default
  `medium`. Jika penyedia yang dihapus sedang aktif, `provider` dan
  `model` dikosongkan (jalankan `ocr config provider` untuk memilih
  penggantinya).
- **`provider`** — Menampilkan TUI interaktif untuk menyiapkan penyedia
  (tanpa argumen tambahan. Gunakan `ocr config set provider <name>`
  untuk penyiapan noninteraktif).
- **`model`** — Menampilkan TUI interaktif untuk memilih model
  (tanpa argumen tambahan. Gunakan `ocr config set model <name>`
  untuk penyiapan noninteraktif).

Lihat [Konfigurasi](../configuration/) untuk referensi kunci, skema, dan
contoh selengkapnya.

## `ocr auth`

Masuk dengan ChatGPT merupakan metode default untuk `ocr auth login`,
`status`, dan `logout`. Opsi eksplisit `--provider chatgpt` tetap
didukung.

Gunakan alur Masuk dengan ChatGPT yang terdokumentasi dengan penyedia
`chatgpt`. Lihat [panduan pratinjau ChatGPT](../chatgpt-preview/).

```bash
ocr auth login --provider chatgpt
ocr auth login --provider chatgpt --no-browser
ocr auth login --provider chatgpt --enable-plan
ocr auth login --provider chatgpt --new-account
ocr auth status --provider chatgpt
ocr auth select <saved-client-id> --provider chatgpt
ocr auth logout --provider chatgpt --account <saved-client-id>
ocr llm models
```

`ocr auth` menerima `--provider chatgpt` dan `--account <client-id>`.
`login` juga menerima `--no-browser`, `--new-account`, dan
`--enable-plan`. ChatGPT tidak mendukung `--device`. `--enable-plan`
meminta persetujuan untuk pendaftaran yang tersimpan dan tidak dapat
digabung dengan `--new-account`. Daftar model berbeda untuk setiap akun.
Model yang dipilih secara eksplisit tetap diterima meski tidak ada di
daftar. Penyedia ini hanya menerima `extra_body` untuk `reasoning`,
`text`, dan `prompt_cache_key`. Lihat
[panduan pratinjau ChatGPT](../chatgpt-preview/) untuk penanganan akun,
izin, dan batasan.

## `ocr llm`

Perintah utilitas untuk LLM. Ada tiga subperintah.

```text
ocr llm <sub-command>

Sub-commands:
  test         Send a test conversation to the configured LLM model
  providers    List all built-in LLM providers
  models       List current account-specific ChatGPT models
```

### `ocr llm test`

```text
ocr llm test
```

Menentukan endpoint LLM dengan cara yang sama seperti `ocr review`, lalu
mengirim satu permintaan chat yang sudah disiapkan dari
[`internal/config/testconnection/task.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/testconnection/task.json)
dan mencetak hasil berikut.

```
Source: <which strategy was used>
URL:    <endpoint URL>
Model:  <effective model>
<the model's reply>
✓ Connection test successful
```

Kode keluar selain nol berarti konfigurasi endpoint belum lengkap atau
permintaan gagal, misalnya karena jaringan, autentikasi, atau model.
Pesan kesalahan menunjukkan penyebabnya.

### `ocr llm providers`

```text
ocr llm providers [--json]
```

Mencantumkan setiap penyedia LLM bawaan dalam tabel tiga kolom.

```
Built-in providers:
  NAME        PROTOCOL    BASE URL
  ----        --------    --------
  anthropic   anthropic   https://api.anthropic.com
  …
```

Setelah tabel, perintah menampilkan petunjuk untuk mengonfigurasi penyedia
secara interaktif melalui `ocr config
provider` atau secara noninteraktif melalui `ocr config set provider <name>`.

| Flag | Default | Keterangan |
| --- | --- | --- |
| `--json` | `false` | Mengeluarkan metadata penyedia dan katalog model sebagai array JSON, bukan tabel. |

## `ocr viewer`

```text
ocr viewer [flags]

Flags:
  --addr <address>   listen address (default: localhost:5483)
  --open <mode>      when to open the browser: auto, always, never (default: auto)

Examples:
  ocr viewer                     # start and open the browser
  ocr viewer --addr :3000        # bind to all interfaces on port 3000
  ocr viewer --open=never        # just print the URL
  ocr viewer --open=always       # force it when auto declines (piped output, WSL)
```

Menjalankan server HTTP tertanam yang membaca
`~/.opencodereview/sessions/...` dan menampilkan sesi peninjauan terdahulu
dalam antarmuka browser. Lihat [Penampil Sesi](../viewer/).

`--open=auto` tidak membuka browser jika stdout bukan terminal, jika
`SSH_CONNECTION` disetel tanpa display yang diteruskan, atau jika Linux
tidak memiliki `DISPLAY` maupun `WAYLAND_DISPLAY`. Alasannya dicetak
bersama URL. Gunakan `--open=always` jika mode otomatis tidak membuka
browser yang sebenarnya dapat diakses.

## `ocr version`

```text
ocr version
ocr --version
ocr -V
```

Mencetak versi yang dicatat saat build, commit Git singkat (jika ada),
platform (`<GOOS>/<GOARCH>`), tanggal build (jika ada), dan URL GitHub
(`https://github.com/alibaba/open-code-review`).

## ocr completion

Membuat skrip pelengkapan otomatis shell untuk `ocr`. Nama perintah,
flag, dan argumen dapat dilengkapi dengan tombol Tab di shell.

### Bash

Sekali pakai untuk sesi saat ini.

```bash
source <(ocr completion bash)
```

Pemasangan permanen (Linux).

```bash
ocr completion bash > /etc/bash_completion.d/ocr
```

Pemasangan permanen (macOS).

```bash
ocr completion bash > $(brew --prefix)/etc/bash_completion.d/ocr
```

### Zsh

Jika pelengkapan otomatis shell belum aktif di lingkungan Anda, aktifkan
satu kali.

```bash
echo "autoload -U compinit; compinit" >> ~/.zshrc
```

Setelah itu, muat skrip pelengkapan agar tersedia setiap kali shell dimulai.

```bash
ocr completion zsh > "${fpath[1]}/_ocr"
```

Buka sesi shell baru agar perubahan berlaku.

### Fish

Sekali pakai untuk sesi saat ini.

```bash
ocr completion fish | source
```

Pemasangan permanen.

```bash
ocr completion fish > ~/.config/fish/completions/ocr.fish
```

### PowerShell

Sekali pakai untuk sesi saat ini.

```powershell
ocr completion powershell | Out-String | Invoke-Expression
```

Untuk pemasangan permanen, buat skrip satu kali lalu muat dari profil Anda.

```powershell
ocr completion powershell > ocr.ps1
```

Tambahkan satu baris ke profil PowerShell untuk memuat `ocr.ps1` dengan
teknik dot-sourcing.

## Tips dan catatan penting {#tips-gotchas}

- `--audience agent` **tidak** membuat keluaran otomatis menjadi
  `--format json`, dan `--format json` tidak otomatis membuat terminal
  senyap. Keduanya mengatur hal yang berbeda, yaitu tampilan progres dan
  format data terstruktur. `--format json` saja tetap menampilkan progres
  di stderr. Tambahkan `--audience agent` untuk menyembunyikannya.
- `--background` termasuk flag yang paling berpengaruh terhadap kualitas
  peninjauan. Selalu sertakan kebutuhan atau deskripsi PR jika perintah ini
  dipanggil dari agen lain.
- Berkas dengan diff yang sendiri sudah melebihi 80% dari `MAX_TOKENS`
  (`200000` secara default) dilewati sebelum LLM dipanggil. OCR mencatatnya
  dalam log dan tetap melanjutkan proses.
- `MAX_TOKENS` hanya membatasi **prompt**. Keluaran model dibatasi secara
  terpisah oleh `MAX_COMPLETION_TOKENS` (`16384`), jadi menaikkan
  `--max-tokens` untuk model berkonteks besar tidak menaikkan biaya keluaran.
- Tahap perencanaan **otomatis dilewati** jika jumlah baris yang berubah
  berada di bawah kedua ambang, yaitu `PLAN_MODE_LINE_THRESHOLD` (`50`,
  diterapkan pada satu berkas terbesar di grup) dan
  `PLAN_MODE_GROUP_LINE_THRESHOLD` (`100`, diterapkan pada total perubahan
  di grup yang terdiri dari setidaknya dua berkas).
- Sebelum peninjauan, berkas dimasukkan ke dalam grup semantik dengan satu
  panggilan LLM berbiaya rendah yang hanya memakai metadata. Dengan begitu,
  perubahan terkait (handler, layanan, serta tes) ditinjau dalam satu
  percakapan. Jika pengelompokan gagal, OCR otomatis kembali ke satu berkas
  per grup tanpa pemberitahuan.
- `--effort high` adalah cara paling hemat untuk meningkatkan kualitas jika
  peninjauan terasa kurang mendalam. `--effort low` mengurangi biaya kira-kira
  separuh dari default jika hanya perlu pemeriksaan singkat.

## Lihat juga {#see-also}

- [Mulai Cepat](../quickstart/) — Pemasangan dan peninjauan pertama.
- [Konfigurasi](../configuration/) — Variabel lingkungan dan kunci konfigurasi di balik flag.
- [Aturan Peninjauan](../review-rules/) — Flag `--rule` dan penentuan aturan.
- [Integrasi](../integrations/agent-skill/) — Memanggil `ocr review` dari agen dan CI.
