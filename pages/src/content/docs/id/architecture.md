---
title: Arsitektur
sidebar:
  order: 8
---

Panduan ini menjelaskan cara kerja `ocr review` dari saat Anda menekan Enter hingga keluaran JSON muncul di terminal. Dengan memahami alurnya, Anda dapat menelusuri masalah, menyesuaikan flag, dan membaca kode sumber dengan lebih mudah.

## Gambaran alur pemrosesan {#high-level-pipeline}

```mermaid
flowchart TD
    A["<b>ocr review</b>"]
    B["<b>bootstrap</b><br/><span style='font-size:0.85em'>Resolve LLM endpoint (config → env → rc files)<br/>Load template, tool registry, system rules</span>"]
    C["<b>diff provider</b><br/><span style='font-size:0.85em'>git diff / ls-files / show — produce []model.Diff<br/>Modes: Workspace · Commit · Range</span>"]
    D["<b>filter & rules</b><br/><span style='font-size:0.85em'>6-gate filter (selection.go) — drop binaries, secret paths,<br/>excluded paths, unsupported extensions. Pick rule per file.</span>"]
    D2["<b>Pengelompokan berkas</b><br/><span style='font-size:0.85em'>Pengelompokan lokal dengan saran LLM bila perlu<br/>Maksimal 10 berkas per kelompok</span>"]
    E["<b>subtask dispatch</b><br/><span style='font-size:0.85em'>For every group in parallel (concurrency=N):<br/>Plan phase (optional) → Main loop × rounds → Comments</span>"]
    F["<b>output writer</b><br/><span style='font-size:0.85em'>Synchronous line-resolution & review-filter; renders text<br/>or JSON depending on --format / --audience.</span>"]

    A --> B --> C --> D --> D2 --> E --> F
```

Alur kerja diatur dalam paket [`internal/agent/`](https://github.com/alibaba/open-code-review/tree/main/internal/agent/). Berkas utamanya adalah `agent.go` (pengiriman tugas dan koordinasi per kelompok), `grouping.go` (pengelompokan berkas secara semantik), `selection.go` (penyaringan berkas), `preview.go` (laporan `--preview`), dan `util.go` (fungsi pembantu). Loop pemanggilan alat dan kompresi memori berada di [`internal/llmloop/`](https://github.com/alibaba/open-code-review/tree/main/internal/llmloop/). Titik masuk utamanya adalah `Agent.Run` (awal alur pemrosesan) dan `Agent.dispatchSubtasks` (pembagian tugas per kelompok).

## Penyedia diff {#the-diff-provider}

`internal/diff/git.go` mendefinisikan struct `Provider` dengan bidang internal `mode` (bertipe `Mode`, sebuah enum `int`). Bidang ini memilih salah satu dari tiga mode sesuai flag CLI:

| Mode | Dipicu oleh | Hasil |
|---|---|---|
| `Workspace` | tanpa flag | perubahan staged, unstaged, dan pada berkas yang belum dilacak |
| `Commit` | `--commit <sha>` / `-c <sha>` | perubahan yang diperkenalkan oleh `<sha>` (melalui `git show <sha>`, setara dengan diff `<sha>^..<sha>`) |
| `Range` | `--from <a> --to <b>` | `merge-base(a, b)..b` |

Setiap diff memuat path lama dan baru, kelompok baris perubahan (hunk) lama dan baru, jumlah baris yang ditambah dan dihapus, penanda berkas binari, dan hasil deteksi perubahan nama. `DiffContextLines` ditetapkan ke **3**, sama dengan nilai default Git.

Berkas yang belum dilacak dibaca langsung dari disk dan dianggap sebagai penambahan satu berkas penuh agar dapat ditinjau sebelum commit.

## Enam tahap penyaringan berkas {#the-six-gate-file-filter}

Setelah diff dimuat, setiap berkas diperiksa oleh [`whyExcluded`](https://github.com/alibaba/open-code-review/blob/main/internal/agent/selection.go). Fungsi tersebut mengembalikan salah satu nilai berikut:

```
binary          — file is binary
secret_exclude  — path matches a built-in secret pattern (.env, id_rsa, …)
user_exclude    — matched a pattern in your `exclude` list
unsupported_ext — extension is not in supported_file_types.json
default_path    — matched a built-in exclude pattern
```

Jika berkas lolos, nilai yang dikembalikan kosong. `whyExcluded` **tidak** mengembalikan `deleted` atau `too_large`. `selectFiles` menetapkan kedua alasan itu setelah penyaringan selesai. Alasan `deleted` digunakan jika diff berkas yang lolos melaporkan `IsDeleted`, dan `too_large` jika diff mentahnya saja melebihi 80% dari `max_tokens`. Tahap penyaringannya berurutan sebagai berikut:

1. `binary` — berkas binari langsung dikecualikan.
2. `secret_exclude` — salah satu path cocok dengan perlindungan bawaan terhadap path rahasia (`.env`, `id_rsa`, `.netrc`, dan sebagainya). Sama seperti `provider_directory`, aturan `include` tidak bisa menyertakan kembali berkas tersebut.
3. `user_exclude` — aturan `exclude` proyek selalu didahulukan.
4. `user_include` — jika ada pola include **dan** berkas cocok dengan salah satunya, berkas langsung disertakan (fungsi mengembalikan nilai kosong) tanpa melalui pemeriksaan `unsupported_ext` dan `default_path`.
5. `unsupported_ext` — ekstensi diperiksa berdasarkan daftar izin.
6. `default_path` — pemeriksaan terakhir mencocokkan pola pengecualian bawaan untuk berkas pengujian (`**/*_test.go`, `**/__tests__/**`, `**/*_spec.rb`, dan sebagainya) serta direktori dependensi atau keluaran build (`**/node_modules/**`, `**/vendor/**`, `**/target/**`, `**/__pycache__/**`, dan sebagainya). Semua pola diawali prefiks `**/`.

Setelah penyaringan, `selectFiles` menandai diff Git tanpa hunk sebagai `unchanged`. Berkas tetap tercantum dalam daftar perubahan di prompt sebagai konteks. OCR mencatatnya sebagai berkas yang dikecualikan dan melewati estimasi biaya serta peninjauan berkas tersebut.

Direktori yang sama juga disaring lebih awal di penyedia diff melalui daftar `providerDirIgnoreDirs` di `internal/diff/git.go`. Daftar itu mencocokkan prefiks path sehingga hanya mencakup direktori di **root repositori**. `vendor/pkg/x.go` tidak sampai ke penyaringan per berkas. `api/vendor/pkg/x.go` sampai ke tahap tersebut dan dikecualikan oleh `default_path`.

Perbedaannya tampak dalam pratinjau. Berkas pertama dilaporkan sebagai `provider_directory` dan tidak dapat disertakan kembali dengan `include`. Berkas kedua dilaporkan sebagai `default_path`, sehingga aturan `include` tetap dapat menyertakannya.

Jalankan `ocr review --preview` untuk melihat seluruh hasil penyaringan tanpa memakai token. Lihat [Aturan Peninjauan](../review-rules/#how-files-are-filtered) untuk algoritme lengkapnya.

## Pengelompokan berkas berdasarkan keterkaitan {#semantic-file-grouping}

`groupDiffs` langsung mengirim satu berkas untuk ditinjau. Untuk dua berkas atau lebih, OCR menggunakan path dan isi diff untuk mengenali pasangan implementasi dan pengujian, pasangan header dan kode sumber, referensi berkas eksplisit, serta pengenal yang berubah di beberapa berkas.

Secara default, OCR mengelompokkan dua atau tiga berkas secara lokal. Jika jumlah baris yang ditambahkan dan dihapus kurang dari 200, berkas biasanya ditinjau bersama. Mulai dari 200 baris, berkas yang berkaitan erat tetap dikelompokkan dan sisanya ditinjau secara terpisah. Jika ada setidaknya empat berkas dan pengelompokannya belum jelas, `GROUPING_TASK` dapat mengirim satu permintaan berisi daftar lengkap berkas bernomor dan petunjuk perubahan opsional, tanpa isi patch.

Model memanggil `submit_review_groups` sekali untuk mengusulkan kumpulan berkas yang saling berkaitan. OCR menentukan kelompok akhir secara lokal. Misalnya, dua usulan dapat memasangkan definisi API yang sama dengan dua pemanggil yang berbeda. Setiap pasangan berkas hanya dihitung sekali meskipun muncul dalam beberapa usulan. Jika permintaan gagal, OCR menjalankan algoritme yang sama tanpa usulan model.

Jika pengelompokan belum jelas, OCR mengutamakan pasangan kode sumber dan pengujian serta pasangan header dan implementasi, lalu referensi langsung dan kemungkinan hubungan antara deklarasi dan pemanggilan yang berubah. Untuk menggabungkan dua kelompok, setiap pasangan berkas dari kedua kelompok yang berbeda harus memiliki bukti hubungan langsung atau muncul bersama dalam satu usulan. Dua pemanggil API yang sama tidak harus ditinjau bersama.

Jika jumlah baris yang berubah di masing-masing kelompok mencapai `GROUPING_BUNDLE_LINE_THRESHOLD` (default 200 baris), OCR juga harus menemukan setidaknya satu hubungan langsung secara lokal. `groupingAnalysis.validate` memeriksa batas 10 berkas per kelompok dan anggaran token untuk prompt setelah dirender. Keluaran JSON CLI menunjukkan kelompok akhir.

Hanya satu kelompok yang bertanggung jawab meninjau setiap berkas. Berdasarkan hubungan antarkelompok yang terdeteksi secara lokal, OCR dapat menyertakan hingga dua berkas dari kelompok lain sebagai konteks hanya-baca. Bagian ini dibatasi hingga 800 token dan tidak boleh melebihi 10% dari anggaran prompt. Untuk patch yang terlalu besar, OCR hanya menyertakan path, bukan potongan diff. Jika anggaran tidak cukup, tahap perencanaan dan peninjauan utama menghapus bagian ini sebelum menghapus panduan rencana atau melewatkan peninjauan. Komentar yang dikirim melalui `code_comment` atau dipindahkan ke berkas lain hanya boleh ditujukan ke berkas yang menjadi tanggung jawab kelompok tersebut.

## Subtugas per kelompok — perencanaan dan peninjauan utama {#per-group-subtask-plan-main}

OCR menjalankan satu subagen untuk setiap kelompok. Masing-masing berjalan dalam goroutine tersendiri, dengan batas konkurensi `--concurrency` (default **8**), dan memiliki buffer pesan LLM sendiri.

Satu subtugas memiliki hingga **dua tahap**:

### Tahap 1 — Perencanaan (opsional) {#phase-1-plan-optional}

Secara default, perencanaan peninjauan dinonaktifkan. Dengan `ocr review --plan`, OCR menentukan apakah setiap grup memerlukan perencanaan. Opsi ini hanya berlaku untuk peninjauan kali ini.

### Tahap 2 — Loop utama {#phase-2-main-loop}

Loop utama menyusun prompt `MAIN_TASK` dan menjalankan percakapan dengan model yang dapat memanggil alat. Alat yang dirujuk pada tahap perencanaan ditambah dengan **`task_done`** dan **`code_comment`**. Lihat daftar lengkapnya di [Alat](../tools/).

```
loop up to MAX_TOOL_REQUEST_TIMES (default 100):
    response = llm.complete(messages, tools)
    if response.toolCalls is empty:
        nudge model with "You did not successfully call any tools.
                          Please try again or use task_done if finished."
        continue
    for each call: execute → collect result
    if any call was task_done: break
    addNextMessage(...)              # may trigger compression
```

Loop berhenti jika salah satu dari lima kondisi berikut terpenuhi:

1. `task_done` dipanggil.
2. Batas `MAX_TOOL_REQUEST_TIMES` tercapai.
3. Tiga putaran berturut-turut tidak menghasilkan keluaran alat yang valid (`maxConsecutiveEmptyRounds = 3`).
4. Konteks dibatalkan.
5. `addNextMessage` mengembalikan false karena kompresi tidak berhasil menurunkan ukuran buffer pesan hingga di bawah ambang peringatan.

Apa pun alasan loop berakhir, hasil pemanggilan `code_comment` yang terkumpul menjadi komentar tinjauan.

### Putaran peninjauan {#review-rounds}

Untuk memperbesar cakupan temuan pada kelompok besar, loop utama dapat dijalankan hingga `MAX_REVIEW_ROUNDS` kali per kelompok. Jumlah putarannya ditentukan oleh preset `--effort`:

| `--effort` | Putaran |
|---|---|
| `low` | 1 |
| `medium` (default) | 2 |
| `high` | 3 |

Pada setiap putaran setelah putaran pertama, OCR menjalankan kembali `MAIN_TASK` dengan menyisipkan temuan yang telah dikonfirmasi melalui `{{confirmed_comments}}`. Putaran lanjutan berjalan **tanpa** rencana karena rencana cenderung membatasi cakupan setelah masalah yang paling jelas ditemukan. Peninjauan berhenti lebih awal jika satu putaran tidak menambah temuan, batas komentar yang dikonfirmasi tercapai, atau anggaran token total (`--max-tokens-budget`) habis.

## Kompresi memori {#memory-compression}

Loop pemanggilan alat yang panjang pada akhirnya akan melebihi kapasitas jendela konteks. OCR mengatasinya melalui strategi **pembagian tiga zona**, dengan ambang berdasarkan anggaran prompt yang ditetapkan oleh `MAX_TOKENS = 200000`:

| Ambang | Konstanta | Tindakan |
|---|---|---|
| 60% dari MAX_TOKENS | `tokenSoftThreshold` | Memulai kompresi **asinkron** di latar belakang. Loop yang berjalan tidak terputus. |
| 80% dari MAX_TOKENS | `tokenWarningThreshold` | Menjalankan kompresi **secara sinkron** sebelum mengirim permintaan berikutnya. |

> **`MAX_TOKENS` adalah batas *masukan*.** Nilai ini hanya membatasi prompt, yaitu anggaran jendela konteks yang menjadi target kompresi buffer pesan. Batas *keluaran* model diatur secara terpisah melalui `MAX_COMPLETION_TOKENS = 16384` (`Template.CompletionTokenLimit()`). Dengan pengaturan terpisah ini, menaikkan batas prompt dengan `--max-tokens` untuk model berkonteks panjang tidak otomatis menaikkan anggaran keluaran. Jika `MAX_COMPLETION_TOKENS` tidak ditetapkan, `MAX_TOKENS` dipakai sebagai batas keluaran untuk menjaga kompatibilitas dengan versi lama.

Sebelum memilih putaran yang tetap aktif, OCR mencadangkan ruang untuk **ringkasan yang terlihat**. Batas ruang itu mengikuti batas keluaran yang dikonfigurasi, margin konteks 20%, dan ruang tersisa di luar prompt tetap serta pembungkus ringkasan. Sebagian penyedia juga menghitung token penalaran sebagai keluaran. Jika permintaan kompresi masih memiliki ruang di bawah ambang peringatan 80%, OCR dapat meminta anggaran generasi yang lebih besar hingga batas keluaran yang dikonfigurasi dan meminta model menjaga panjang ringkasan akhirnya agar muat di ruang cadangan. Riwayat yang disusun ulang tetap harus muat. Batas ini terpisah dari anggaran total `--max-tokens-budget`. Menyetel anggaran itu ke nol tidak menonaktifkan kompresi konteks.

### Tiga zona {#the-three-zones}

```mermaid
flowchart LR
    subgraph messages["messages"]
        direction LR
        F["<b>frozen</b><br/>first 2 msgs<br/>(system +<br/>initial user)"]
        C["<b>compress</b><br/>summarized<br/>into one<br/>user msg"]
        A["<b>active</b><br/>K most recent<br/>complete<br/>rounds"]
    end
    F --- C --- A
```

Satu "putaran" terdiri dari satu pesan asisten beserta pesan hasil alat yang mengikutinya. `partitionMessages` menelusuri putaran dari yang terbaru dan mempertahankan sebanyak mungkin putaran dengan ukuran yang tetap kurang dari `(0.80 × MAX_TOKENS) - reservedTokens`. Ruang cadangan mencakup dua pesan pertama (termasuk ringkasan sebelumnya), ringkasan yang terlihat, dan pembungkusnya. Pesan yang lebih lama masuk ke **zona kompresi**. Jika zona kompresi kosong, percakapan tetap seperti semula. Anggaran juga mencakup instruksi percobaan ulang di antara putaran, selain pesan asisten dan hasil alat. Kompresi di latar belakang tidak merangkum seluruh rangkaian putaran terkini selama ukurannya masih di bawah ambang peringatan. Pada atau di atas ambang itu, putaran terbaru pun dapat dirangkum jika tidak muat bersama ringkasan yang dicadangkan.

Zona kompresi diubah ke XML lalu dikirim ke model bersama prompt `MEMORY_COMPRESSION_TASK`. Ringkasan dari model ditambahkan ke pesan pengguna asli di dalam tag `<previous_review_summary>`.

Setelah kompresi, susunannya menjadi `messages = system + (original_user + summary) + active`. Percakapan hasil penyusunan ulang diperiksa menggunakan perkiraan token lokal yang sama dan harus lebih kecil daripada percakapan asli. Jika templat kompresi tidak tersedia, ringkasan kosong, atau ukurannya tidak berkurang, riwayat asli tetap utuh. OCR hanya menggunakan ringkasan yang terlihat. Penalaran model saja tidak bisa menggantikan riwayat. Respons yang terpotong karena batas keluaran, templat ringkasan yang tidak bisa digunakan, atau hasil penyusunan ulang yang terlalu besar menyebabkan kesalahan tanpa menghapus pesan asli.

### Kompresi asinkron dan sinkron {#async-vs-sync}

Kompresi asinkron berjalan di latar belakang, sehingga loop utama tetap bisa memanggil alat. Saat pemeriksaan token berikutnya, `tryApplyPendingCompression` menerapkan ringkasan jika sudah siap. Jika rasio melewati ambang peringatan sebelum proses asinkron selesai, loop menunggu dan menjalankan `runCompression` secara sinkron. Pesan yang ditambahkan setelah cuplikan latar belakang diambil tetap disimpan saat ringkasannya diterapkan. Jika percakapan masih tidak muat di bawah ambang peringatan lokal, loop berhenti dengan `StopCompression`. Riwayat yang belum dikompresi tidak dihapus diam-diam. Perkiraan ini tidak menjamin kapasitas jendela konteks sebenarnya dari penyedia.

## Alur pemrosesan komentar {#comment-processing-pipeline}

Setiap pemanggilan alat `code_comment` menghasilkan satu atau beberapa komentar mentah. Komentar tersebut diproses melalui **CommentWorkerPool**, yaitu kumpulan goroutine berukuran tetap. Dengan begitu, loop pemanggilan alat utama tidak perlu menunggu pascapemrosesan:

1. **Menentukan nomor baris** (oleh worker) — `existing_code` dicocokkan dengan diff menggunakan algoritme jendela geser untuk menentukan `start_line` dan `end_line` secara akurat. Jika pencocokan gagal, kedua nilai menjadi `0`. Rentang baris `0` menandakan komentar yang belum tertaut ke baris, sehingga pengguna harus menentukan lokasinya secara manual. Tidak ada flag yang disimpan. Komponen yang memakai hasil ini memeriksa `start_line == 0`.
2. **Penentuan ulang lokasi** *(cadangan opsional)* — jika penentuan baris gagal pada diff yang cukup kompleks, OCR mengirim prompt `RE_LOCATION_TASK` agar model menemukan kembali lokasi cuplikan. Ini berguna jika teks `existing_code` sudah diparafrasakan.
3. **Menyaring hasil tinjauan** — setelah loop utama selesai dan semua worker menyelesaikan tugasnya, pemanggilan LLM untuk `REVIEW_FILTER_TASK` membandingkan komentar dengan diff dan menghapus komentar yang terbukti keliru. Kesalahan pada tahap ini dicatat, lalu proses dilanjutkan.
4. **Memeriksa kembali nomor baris** — setelah `Agent.Run` selesai, perintah tingkat atas menjalankan ulang `diff.ResolveLineNumbers` untuk semua komentar (lihat `cmd/opencodereview/review_cmd.go`). Tujuannya mencakup komentar dengan `existing_code` yang melintasi beberapa berkas atau diubah pada tahap penentuan ulang lokasi.
5. **Menyajikan hasil** — komentar disajikan sebagai teks atau JSON sesuai nilai `--format`.

## Pemeriksaan anggaran token {#token-budget-guards}

Sebelum memanggil LLM, OCR melakukan pemeriksaan awal agar bisa segera menghentikan tugas yang melampaui batas:

```go
tokenLimit := MaxTokens * 4 / 5     // 80 %
if countMessagesTokens(messages) > tokenLimit {
    record warning "token_threshold_exceeded"
    return nil      // skip this group
}
```

Pemeriksaan ini menangkap diff berukuran sangat besar, seperti lockfile yang dihasilkan otomatis atau refaktor yang menyentuh ribuan baris, sebelum menghabiskan satu permintaan. Kelompok yang dilewati dilaporkan melalui peringatan nonfatal di stdout dan ditambahkan ke array `warnings` dalam JSON.

Pemeriksaan kedua berjalan di `selectFiles`. Jika diff saja melampaui 80% dari `MAX_TOKENS`, berkas disaring sebelum pengelompokan dan pengiriman tugas serta dilaporkan sebagai `too_large`. Pemeriksaan ketiga berjalan di dalam pengelompokan melalui `groupingAnalysis.validate`.

## Templat dan placeholder {#the-template-placeholders}

`internal/config/template/task_template.json` berisi **enam prompt**:

| Kunci | Kegunaan |
|---|---|
| `GROUPING_TASK` | Mengusulkan hubungan antarberkas yang berubah. |
| `PLAN_TASK` | Menghasilkan daftar periksa pada tahap perencanaan. |
| `MAIN_TASK` | Menjalankan loop peninjauan utama yang memanggil `code_comment`. |
| `MEMORY_COMPRESSION_TASK` | Merangkum zona kompresi. |
| `REVIEW_FILTER_TASK` | Menghapus komentar yang terbukti keliru setelah loop selesai. |
| `RE_LOCATION_TASK` | Menentukan ulang lokasi komentar jika `existing_code` tidak bisa dicocokkan. |

Setiap prompt berupa daftar referensi `{role, prompt_file}` yang menunjuk ke berkas `.md` dalam direktori templat, misalnya `{"role": "system", "prompt_file": "main_task_system.md"}`. Saat memuat templat, `resolveConversation` membaca berkas tersebut sebagai pesan `{role, content}` di memori. Placeholder pada templat kemudian diisi untuk setiap kelompok:

| Placeholder | Diisi dengan |
|---|---|
| `{{system_rule}}` | Isi aturan yang ditentukan menggunakan empat lapisan prioritas, digabung dari aturan semua berkas dalam kelompok. |
| `{{change_files}}` | Status dan path setiap berkas yang berubah dalam pull request *di luar* kelompok ini. |
| `{{related_changes}}` | Konteks hanya-baca opsional dari kelompok lain, di luar sasaran peninjauan. |
| `{{diffs}}` | Diff dalam kelompok, satu elemen XML per berkas. |
| `{{plan_guidance}}` | Keluaran tahap perencanaan. Placeholder dihapus jika perencanaan dilewati atau pada putaran ke-2 dan seterusnya. |
| `{{confirmed_comments}}` | Temuan yang telah dikonfirmasi pada putaran sebelumnya (kosong pada putaran pertama). |
| `{{plan_tools}}` | Definisi alat tahap perencanaan sebagai teks biasa (dibuat oleh `formatToolDefs`), digunakan dalam prompt sistem `PLAN_TASK`. |
| `{{requirement_background}}` | Konteks yang berlaku dari `--background` atau `--background-file` (berkas didahulukan). |
| `{{current_system_date_time}}` | Waktu lokal saat eksekusi, berformat `YYYY-MM-DD HH:MM` (tanpa detik atau zona waktu). |
| `{{file_list}}` | Path bernomor, status, jumlah baris `+/-`, serta petunjuk opsional tentang hubungan, nama simbol dan kunci konfigurasi tanpa nilainya. |
| `{{context}}` | Khusus kompresi: pesan dalam XML yang perlu dirangkum. |
| `{{path}}` | Kunci kelompok (path yang diurutkan dan dipisahkan dengan koma), dipakai oleh `REVIEW_FILTER_TASK`. |
| `{{comments}}` | Kumpulan komentar (JSON), dipakai oleh `REVIEW_FILTER_TASK`. |

Penggantian placeholder dilakukan di [`agent.go`](https://github.com/alibaba/open-code-review/blob/main/internal/agent/agent.go). Anda tidak dapat mengganti templat melalui CLI. Untuk mengubah prompt, sunting [`task_template.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/template/task_template.json) dan buat ulang binarinya. Definisi alat bawaan juga tertanam dan tidak bisa diganti saat aplikasi berjalan. Gunakan aturan peninjauan dan konteks tambahan untuk memberikan panduan proyek, atau MCP untuk konteks bisnis eksternal. Lihat [Alat](../tools/#customizing-tools).

> **Catatan sintaks placeholder.** Semua placeholder di atas memakai kurung kurawal ganda `{{…}}`, *kecuali* `RE_LOCATION_TASK` yang mengganti `{diff}`, `{existing_code}`, dan `{suggestion_content}` dengan kurung kurawal tunggal (lihat `internal/diff/relocation.go`).

## Penyimpanan {#persistence}

Setiap peninjauan disimpan ke disk dalam format JSONL:

```
~/.opencodereview/sessions/<encoded-repo-path>/<session-id>.jsonl
```

Path repositori **tidak** dikodekan dengan base64. `encodeRepoPath` (di `internal/session/persist.go`) mengganti `/` dan `\` dengan `-`, serta `:` dengan `_` agar path aman digunakan pada sistem berkas.

Setiap baris berisi satu peristiwa, seperti pengiriman prompt, respons LLM, pemanggilan alat, hasil alat, atau pembuatan komentar. Antarmuka web (`ocr viewer`) membaca berkas log ini langsung tanpa basis data. Entri baru selalu ditambahkan di akhir berkas. Lihat [Penampil Sesi](../viewer/) untuk panduan antarmuka dan skema peristiwa.

## Telemetri {#telemetry}

Jika telemetri aktif, agen menghasilkan tiga span tingkat alur pemrosesan, yaitu `review.run` untuk keseluruhan pekerjaan, `diff.parse` untuk pemuatan diff, dan satu `subtask.execute.group.<group-key>` untuk setiap kelompok yang ditinjau. Agen juga menghasilkan span `event.<name>` berdurasi singkat pada setiap titik pengambilan keputusan (`plan.skipped`, `token.threshold.exceeded`, `subtask.error`, dan sebagainya). Di loop peninjauan utama, permintaan LLM dan pemanggilan alat menghasilkan span dan dicatat sebagai metrik. Isi prompt dan respons **tidak pernah** disertakan dalam telemetri. Pengaturan `OCR_CONTENT_LOGGING` dapat dibaca, tetapi belum berpengaruh. Lihat [Telemetri](../telemetry/) untuk skema lengkapnya.

## Hal yang *tidak* diotomatisasi {#what-s-not-automated}

Beberapa keputusan sengaja diserahkan kepada pengguna:

- **Penentuan endpoint tidak memiliki cadangan.** Jika konfigurasi, variabel lingkungan, dan berkas rc tidak menentukan kombinasi lengkap `(URL, token, model)`, OCR berhenti dengan kode keluar selain nol. OCR tidak menebak nilai yang hilang.
- **Kegagalan subagen ditangani secara terpisah tanpa percobaan ulang.** Jika satu kelompok gagal, OCR mencatat peringatan dan kelompok lainnya tetap diproses. Jika percobaan ulang diperlukan, atur di alur pemrosesan CI yang menjalankan OCR.
- **Komentar terbatas pada berkas dalam kelompok.** Berkas dalam satu kelompok berbagi satu percakapan LLM. Agen dapat menggunakan konteks hanya-baca dari kelompok lain atau memeriksa berkas melalui `file_read_diff` dan `code_search`. Keduanya tidak mengubah berkas mana yang boleh dikomentari oleh kelompok tersebut.

Keputusan ini membuat alur **deterministik untuk setiap kelompok** dan biaya tetap dapat diperkirakan.

## Peta kode sumber {#source-code-map}

Gunakan peta berikut jika Anda ingin menelusuri implementasinya:

| Bagian | Berkas |
|---|---|
| Pengiriman perintah tingkat atas | `cmd/opencodereview/main.go` |
| Penguraian flag `review` | `cmd/opencodereview/shared_flags.go` |
| Koordinasi agen | `internal/agent/` (agent.go, util.go) |
| Pengelompokan berkas secara semantik | `internal/agent/grouping.go` |
| Loop pemanggilan alat dan kompresi memori | `internal/llmloop/` (loop.go, compression.go) |
| Preset kedalaman peninjauan | `internal/config/template/effort.go` |
| Penyaringan berkas dan pratinjau | `internal/agent/selection.go`, `internal/agent/preview.go` |
| Pemuatan diff (mode Git) | `internal/diff/git.go` |
| Urutan penentuan aturan | `internal/config/rules/system_rules.go` |
| Registri dan implementasi alat | `internal/tool/` |
| Penentuan endpoint LLM | `internal/llm/resolver.go` |
| Penyimpanan sesi JSONL | `internal/session/persist.go` |
| Penampil web | `internal/viewer/server.go` |

Lihat [Kontribusi](../contributing/) untuk petunjuk build dan pengujian.

## Lihat juga {#see-also}

- [Alat](../tools/) — enam alat yang dipanggil dalam loop agen.
- [Aturan Peninjauan](../review-rules/) — cara menentukan teks aturan untuk setiap berkas.
- [Penampil Sesi](../viewer/) — cara memeriksa transkrip yang dihasilkan alur pemrosesan ini.
