---
title: Alat
sidebar:
  order: 9
---

OCR menyediakan **enam alat bawaan** yang dapat dipanggil LLM selama peninjauan. Halaman ini menjelaskan kegunaan, skema masukan, serta contoh masukan dan keluaran setiap alat. Definisi dasar yang dapat dibaca oleh program tersedia di [`internal/config/toolsconfig/tools.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json).

## Ketersediaan alat pada setiap tahap {#tool-availability-per-phase}

Templat tugas mengambil alat berdasarkan nama dari kumpulan definisi bersama. Di `task_template.json`, `MAIN_TASK.tools` berisi daftar terurut alat yang dikirim agar dapat dipanggil model. `PLAN_TASK.tool_references` hanya ditampilkan sebagai teks referensi dalam prompt perencanaan. Tahap perencanaan tetap terdiri dari satu permintaan tanpa alat yang bisa dipanggil. Kedua bidang itu tidak mengubah definisi alat.

`scan_template.json` memilih alat tugas utamanya sendiri. `file_read_diff` tidak disertakan karena pemindaian seluruh berkas tidak memiliki diff. Daftar yang tidak ditetapkan atau kosong berarti tidak ada alat yang dipilih. Seluruh katalog tidak pernah diaktifkan dengan cara ini. Nama yang berulang dalam kedua daftar hanya disertakan sekali, berdasarkan kemunculan pertamanya di array. Referensi yang tidak dikenal, entri katalog duplikat, dan definisi yang tidak valid menyebabkan tahap penyiapan tugas gagal.

Kolom Perencanaan hanya berlaku jika perencanaan peninjauan diaktifkan dengan `--plan`:

| Alat | Perencanaan | Utama | Kegunaan |
| ---------------- | ---- | ---- | --------------------------------------------------------- |
| `task_done` | ✗ | ✓ | Menandakan bahwa pekerjaan selesai dan menghentikan loop. |
| `code_comment` | ✗ | ✓ | Membuat komentar tinjauan dengan rentang baris dan saran. |
| `file_read` | ✓ | ✓ | Membaca sebagian isi berkas dari sisi perbandingan yang dipilih. |
| `file_read_diff` | ✓ | ✓ | Membaca diff berkas lain untuk memastikan masalah yang berkaitan dengan beberapa berkas. |
| `file_find` | ✓ | ✓ | Menemukan berkas berdasarkan kata kunci pada nama. |
| `code_search` | ✓ | ✓ | Menelusuri isi repositori dengan grep menggunakan string literal atau ekspresi reguler. |

`task_done` dan `code_comment` sengaja **tidak** tersedia pada tahap perencanaan karena tahap ini hanya membaca.

> **Alat konteks hanya membaca untuk memahami perubahan.** Prompt `main_task` secara eksplisit melarang model membuat komentar untuk temuan di berkas _lain_. `file_read`, `file_read_diff`, `file_find`, dan `code_search` membantu model memahami diff berkas saat ini. Masalah yang terlihat hanya saat mengumpulkan konteks itu memang diabaikan. Masalah yang berkaitan dengan beberapa berkas hanya muncul sebagai komentar jika dapat diamati dari **diff berkas saat ini**.

Definisi alat bawaan sudah disertakan dalam OCR dan tidak dapat diganti saat aplikasi berjalan. Gunakan [aturan peninjauan](../review-rules/) untuk panduan proyek dan [MCP](../mcp/) untuk konteks bisnis eksternal. Jika sebelumnya Anda menggunakan berkas konfigurasi alat kustom, lihat [panduan migrasi](#customizing-tools).

## Sisi perbandingan {#comparison-sides}

Peninjauan ruang kerja, commit, dan rentang commit menyediakan parameter opsional `side` pada `file_read`, `code_search`, dan `file_find`. Abaikan parameter itu atau isi dengan `"new"` agar perilaku dan format keluaran default tetap berlaku. Gunakan `"old"` untuk membaca, mencari, atau mencantumkan berkas dari sisi sebelumnya pada perbandingan yang sama:

```json
{"file_path": "src/foo.go", "start_line": 10, "end_line": 80, "side": "old"}
{"search_text": "OldAPI", "file_patterns": ["src/"], "side": "old"}
{"query_name": "foo.go", "side": "old"}
```

| Masukan peninjauan | Sisi baru | Sisi lama |
| --- | --- | --- |
| `--from BASE --to HEAD` | Commit head yang dibekukan | Basis penggabungan dari kedua titik akhir yang dibekukan, yang bisa berbeda dari ujung branch tujuan |
| `--commit COMMIT` | Commit yang dibekukan | Induk pertama, termasuk untuk commit merge |
| Commit awal | Commit yang dibekukan | Pohon kosong |
| Peninjauan ruang kerja | Cuplikan ruang kerja | HEAD yang dibekukan saat inisialisasi, tanpa mundur ke commit induknya |
| Ruang kerja sebelum commit pertama | Cuplikan ruang kerja | Pohon kosong |

Peninjauan menggunakan sisi lama dan baru yang sama dan tidak berubah untuk diff dan alat pembaca kode sumber. Path dan nomor baris merujuk sisi yang dipilih. Jika nama berkas berubah, gunakan path lama pada sisi lama. Alat tidak menerjemahkan nama atau beralih ke versi lain. Berkas yang telah dihapus tetap dapat diakses pada sisi lama. Pada commit awal, sisi lama tidak berisi berkas. Operasi baca melaporkan bahwa berkas tidak ditemukan, sedangkan pencarian dan pencantuman berkas mengembalikan hasil kosong. Objek Git yang tidak tersedia atau kegagalan Git dilaporkan sebagai kesalahan. Kondisi itu tidak dianggap sebagai pohon kosong. Riwayat commit pada batas klona dangkal perlu diperdalam sebelum peninjauan, meskipun objek induknya sudah tersedia secara lokal. Dengan begitu, diff Git dan alat pada sisi lama memakai basis yang sama. Ini juga berlaku untuk `ocr review --preview` dan `ocr delegate preview` dengan `--commit`.

Peninjauan ruang kerja membekukan HEAD (atau pohon kosong) dan merekam sisi baru sekali saja, termasuk berkas yang belum dilacak dan tidak diabaikan. Perubahan setelah perekaman tidak memengaruhi patch, hasil pembacaan sumber, atau baris yang disebutkan dalam komentar. Tidak perlu penguncian atau pemantauan perubahan. Jika perekaman gagal, peninjauan berhenti. Alat MCP eksternal tidak dijalankan karena keadaannya tidak dapat dibekukan. Peninjauan ruang kerja tidak memerlukan induk HEAD sehingga klona dangkal dengan HEAD yang dapat dibaca tetap didukung.

Jika berkas baru yang belum dilacak terlalu besar sehingga tidak dimasukkan ke cuplikan, `file_read` pada sisi baru dan `file_read_diff` melaporkan bahwa berkas tersebut tidak direkam. `file_find` dan `code_search` tidak mengembalikannya, meskipun ukuran berkas kemudian mengecil.

Pratinjau dan peninjauan menggunakan logika perbandingan ruang kerja yang sama. Jika perubahan yang sudah disiapkan untuk commit (staged) diikuti penyuntingan lain yang belum disiapkan (unstaged), perbandingan menggunakan isi working tree. Diff kosong tidak menyebabkan peninjauan beralih ke perubahan staged. Repositori yang belum memiliki commit membandingkan pohon kosong dengan working tree, sehingga versi staged yang lebih lama tidak ditinjau. Ini memperbaiki perilaku sebelumnya yang beralih ke versi staged. Kegagalan Git lainnya tetap dilaporkan sebagai kesalahan. Saat peninjauan ruang kerja dilanjutkan, checkpoint yang telah selesai digunakan kembali selama HEAD dan masukan peninjauan tetap sama. Diff terpilih, termasuk penghapusan atau pemulihan berkas yang dilacak, harus sama persis dengan eksekusi asal. Hasil untuk berkas yang sudah selesai dipakai kembali dan berkas yang belum selesai dicoba ulang. Penggunaan kembali hasil secara inkremental tidak didukung setelah perubahan substansial. Perbandingan menggunakan diff terpilih yang sudah dinormalisasi. Karena itu, penambahan atau penghapusan akhir baris terakhir pada berkas yang belum dilacak dan perubahan yang hanya menyangkut akhir baris LF/CRLF tidak menghalangi pelanjutan. Perubahan substansial mengharuskan peninjauan baru.

Hasil dari sisi lama diawali `SIDE: old` dan `REVISION: <commit-sha>`, atau `SOURCE: empty-tree` untuk pohon kosong. Kesalahan pada sisi lama juga menyebutkan sumbernya. Batas baris dan kecocokan yang ada berlaku pada kedua sisi. Alat hanya menerima string `"new"` dan `"old"`. Nilai null, string kosong, dan ref lain tidak valid.

Pemindaian tetap menggunakan definisi, prompt, dan format keluaran alat default yang sudah ada. Pemindaian tidak menyediakan `side` dan menolaknya jika disertakan. Peninjauan ruang kerja mempertahankan format keluaran alat default dan menambahkan parameter opsional untuk sisi perbandingan. Katalog bersama `tools.json` tetap menjadi sumber definisi untuk versi terkini saja dan tidak mendeklarasikan `side`. Saat menyiapkan peninjauan perbandingan, OCR menggunakan `WithComparisonSides` untuk mengambil definisi alat dan referensi perencanaan dari katalog itu, lalu menambahkan `side` serta memperbarui deskripsi tanpa mengubah definisi dasar. Peninjauan ruang kerja menggunakan `WithSnapshotSides` untuk menjelaskan sisi lama yang dibekukan dan sisi baru yang direkam dalam definisi alat dan referensi perencanaan.

Untuk melanjutkan peninjauan commit atau rentang, OCR memakai alat bawaan terkini dan memerlukan titik akhir lama dan baru yang sama setelah resolusi, termasuk jika patch terpilih tidak berubah. Konteks yang berbeda di bagian lain salah satu pohon dapat memengaruhi peninjauan sebelumnya. Nama ref yang berbeda tetap valid jika mengarah ke kedua titik akhir yang sama. Mulai peninjauan baru jika salah satu titik akhir berubah atau sesi yang lama tidak memuat informasi untuk memverifikasi perbandingan. Hasil berkas yang selesai digunakan kembali, sedangkan berkas yang belum selesai ditinjau dengan alat terkini. Mulai peninjauan baru untuk memeriksa ulang semua berkas dengan kemampuan terkini. Peninjauan ruang kerja mengikuti aturan penggunaan kembali checkpoint yang sama, tetapi identitasnya ditentukan oleh HEAD dan masukan peninjauan. Setiap perubahan masukan, termasuk penghapusan atau pemulihan berkas yang dilacak, mengharuskan peninjauan baru.

## `task_done`

Mengakhiri loop utama.

```json
{
  "name": "task_done",
  "input": { "state": "DONE" }
}
```

| Bidang | Wajib | Arti |
| ------- | -------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| `state` | ya | `DONE` (default) atau `FAILED`. Gunakan `FAILED` hanya jika tugas benar-benar tidak dapat dikerjakan dengan alat yang tersedia. Pilihan ini hampir tidak pernah diperlukan. |

Saat agen menerima `task_done`, agen berhenti memanggil LLM dan mulai memproses hasil pemanggilan `code_comment` yang terkumpul. `task_done` segera selesai, sebelum hasilnya masuk ke log sesi. Nilai `state` diterima, tetapi **tidak** disimpan dan tidak memengaruhi kode keluar.

## `code_comment`

Membuat satu atau beberapa komentar tinjauan. Setiap komentar ditautkan ke cuplikan kode (`existing_code`), sehingga OCR dapat menentukan nomor baris secara otomatis.

### Skema {#schema}

```json
{
  "name": "code_comment",
  "input": {
    "path": "string — optional, override the file path for this comment",
    "comments": [
      {
        "content": "string — the comment in the configured language",
        "existing_code": "string — snippet from the diff to anchor on",
        "suggestion_code": "string — optional fix snippet",
        "thinking": "string — optional, the model's reasoning for this comment"
      }
    ]
  }
}
```

`comments` berupa array, sehingga model dapat menghasilkan beberapa komentar dalam satu pemanggilan alat. `content` dan `existing_code` wajib diisi. `suggestion_code` opsional, tetapi dianjurkan. `path` adalah opsi pengganti di tingkat teratas. Jika tidak diberikan, agen otomatis mengisi path berkas yang sedang ditinjau. Model karenanya jarang perlu menetapkan `path` secara eksplisit. `thinking` tersedia per komentar untuk menyimpan penalaran model. OCR mengisinya dari penalaran yang dihasilkan model pada giliran tersebut, atau membiarkannya kosong jika model tidak menghasilkan penalaran. Bidang ini disertakan dalam keluaran JSON dan tidak ditampilkan di terminal.

> **`thinking` hanya digunakan saat aplikasi berjalan.** OCR mengurai dan menyimpan bidang tersebut, tetapi sengaja **tidak** menyertakannya dalam skema `code_comment` yang disampaikan ke model melalui `tools.json`. Skema itu hanya memuat `content`, `existing_code`, dan `suggestion_code`. Jika model yang lebih mampu tetap mengirim blok `thinking`, OCR menyimpannya. Sebagian besar model tidak mengirimnya dan itu tidak mengganggu peninjauan.

### Algoritme penentuan lokasi komentar {#anchoring-algorithm}

OCR menelusuri diff untuk mencari teks dalam `existing_code` menggunakan **jendela geser dinamis**. Pencocokan dilakukan dalam urutan berikut:

1. **Sisi baru pada hunk** — mencocokkan rangkaian **baris konteks dan baris tambahan** yang berurutan. Rangkaian itu tidak boleh hanya berisi baris yang dihapus atau baris yang tidak berubah. Hasilnya berupa nomor baris berkas baru. Jika gagal, OCR mencoba **sisi lama pada hunk**, yaitu baris konteks dan baris yang dihapus, untuk mendapatkan nomor baris berkas lama.
2. **Pemindaian seluruh berkas baru** — jika tidak ada hunk yang cocok, OCR menelusuri seluruh isi berkas setelah perubahan untuk mencari kecocokan pada baris berurutan (`resolveFromFileContent`).
3. **Penentuan ulang lokasi** — jika teks masih tidak cocok pada diff yang cukup kompleks, OCR menggunakan prompt `RE_LOCATION_TASK` untuk meminta model menentukan ulang lokasi cuplikan.

Pencocokan **mengabaikan spasi kosong di awal dan akhir** baris. Baris dirapikan dan penanda diff `+`/`-` dihapus sebelum perbandingan, sehingga indentasi tidak harus sama persis. Jika semua upaya gagal, komentar dikirim dengan `start_line=0`. Nilai ini menunjukkan bahwa masalah ditemukan, tetapi pengguna perlu mencari sendiri lokasinya.

### Contoh {#example}

```json
{
  "comments": [
    {
      "content": "`tx.Rollback()` is never deferred — early returns leak the transaction.",
      "existing_code": "tx, err := db.Begin()\nif err != nil {\n    return err\n}",
      "suggestion_code": "tx, err := db.Begin()\nif err != nil {\n    return err\n}\ndefer tx.Rollback()"
    }
  ]
}
```

## `file_read`

Secara default, alat ini membaca rentang baris dari berkas **setelah perubahan**. Peninjauan ruang kerja, commit, dan rentang juga mendukung [sisi perbandingan](#comparison-sides) opsional.

`file_read` hanya membaca berkas. Jika berkas kosong, pembacaan berhasil dengan nol baris. Direktori menimbulkan kesalahan dalam semua mode. Revisi Git juga tidak lagi mengembalikan daftar isi direktori. Pesan kesalahan untuk path yang tidak ditemukan menyebutkan working tree atau revisi tempat pencarian dilakukan. Untuk berkas yang dihapus, gunakan `side: "old"` agar dapat membaca isi sebelum penghapusan. Jika target tidak dapat diperiksa, alat melaporkan kesalahan yang terjadi tanpa menganggap berkas itu hilang.

### Skema {#schema-2}

```json
{
  "name": "file_read",
  "input": {
    "file_path": "src/foo.go",
    "start_line": 10,
    "end_line": 80
  }
}
```

| Bidang | Wajib | Default | Keterangan |
| ------------ | -------- | ----------- | ------------------------------- |
| `file_path` | ya | — | Path relatif terhadap root repositori. |
| `start_line` | tidak | `1` | Penghitungan baris dimulai dari 1. |
| `end_line` | tidak | akhir berkas | Baris terakhir ikut dibaca. |

### Keluaran {#output}

```
File: src/foo.go (Total lines: 220)
IS_TRUNCATED: false
LINE_RANGE: 10-80
10|package foo
11|
12|import (
13|    "fmt"
…
```

Setiap baris diawali nomor baris yang dimulai dari 1 dan pemisah `|`. Dengan demikian, model dapat merujuk nomor baris secara tepat pada pemanggilan `code_comment` berikutnya.

### Batas {#limits}

- **Maksimal 500 baris per pemanggilan.** Rentang yang lebih besar dipotong, `IS_TRUNCATED:
true` ditetapkan, dan pesan `Note: Results truncated to 500 lines.
Please narrow your line range.` ditambahkan di akhir.
- **Batas ukuran keluaran dalam byte.** Baris yang melebihi 2.048 byte dipotong pada batas karakter UTF-8 dan diberi penanda `[line truncated, N more bytes
  omitted]`. Penyajian keluaran juga berhenti ketika isi mencapai 256 KiB dan menambahkan baris `Note: Output truncated at 262144 bytes. …`. Kedua kondisi menetapkan `IS_TRUNCATED: true` agar berkas satu baris yang telah diminifikasi tidak memenuhi percakapan dengan data berukuran megabyte.
- Secara default, alat membaca **versi berkas yang telah diubah**. Pada peninjauan perbandingan, gunakan `side: "old"` untuk membaca versi lama secara utuh, atau `file_read_diff` untuk melihat patch.

Jika model membutuhkan konteks di sekitar perubahan, misalnya untuk mengomentari sebuah fungsi yang hanya terlihat di diff, hitung rentang dari header hunk diff `@@ -x,y +m,n @@`. Rentang yang umumnya dipakai adalah `m-50` hingga `m+n+50`.

## `file_read_diff`

Membaca diff dari satu atau beberapa berkas _lain_ dalam kumpulan perubahan yang sama. Ini berguna jika sebuah komentar bergantung pada apakah berkas terkait juga diperbarui.

### Skema {#schema-3}

```json
{
  "name": "file_read_diff",
  "input": {
    "path_array": ["src/api/handler.go", "src/db/queries.go"]
  }
}
```

### Keluaran {#output-2}

```
==== FILE: src/api/handler.go ====
--- a/src/api/handler.go
+++ b/src/api/handler.go
@@ -10,1 +10,2 @@
- old line
+ new line 1
+ new line 2

==== FILE: src/db/queries.go ====
@@ -5,1 +5,1 @@
- query := "SELECT *"
+ query := "SELECT id"
```

Untuk baris kode sumber yang melebihi 2.048 byte, `file_read_diff` mempertahankan awalan diff dan hingga 2.048 byte teks tanpa memotong karakter UTF-8. Setiap baris yang dipersingkat diakhiri dengan `…[line truncated, N more bytes omitted]`. Awalan yang sama bisa menyembunyikan perubahan pada bagian yang dihilangkan. Alat ini tidak membatasi jumlah baris atau ukuran total respons.

Jika path tidak ada dalam kumpulan perubahan, alat mencantumkannya di `Error: diff not found for: <path>`. Diff dari path yang *berhasil* ditemukan tetap dikembalikan terlebih dahulu. Jika ada diff untuk berkas lain, pesan menampilkan daftarnya (`Diffs exist for: ...`) agar path yang salah ketik bisa diperbaiki. Jika tidak ada diff sama sekali, pesan mengarahkan ke `file_read`. `path_array` kosong mengembalikan `Error: no files found`.

## `file_find`

Menemukan berkas dalam repositori berdasarkan potongan path relatif terhadap repositori atau kata kunci pada nama berkas.

### Skema {#schema-4}

```json
{
  "name": "file_find",
  "input": {
    "query_name": "UserService",
    "case_sensitive": false,
    "fuzzy": false,
    "offset": 0
  }
}
```

| Bidang | Wajib | Default | Keterangan |
| ---------------- | -------- | ------- | ---------------------------------------------------------------------------------------------------------------- |
| `query_name` | ya | — | Potongan teks yang dicocokkan dengan **path relatif terhadap repositori** setiap berkas (menerima pemisah `/` dan `\`). |
| `case_sensitive` | tidak | `false` | Tetapkan ke `true` untuk membedakan huruf besar dan kecil. |
| `fuzzy` | tidak | `false` | Tetapkan ke `true` untuk menampilkan hasil yang mendekati, mulai dari yang paling mirip, jika pencarian biasa tidak menemukan hasil yang relevan. |
| `offset` | tidak | `0` | Jumlah hasil yang dilewati, untuk membaca halaman hasil berikutnya. |

Saat peninjauan, `git ls-tree -r --name-only <ref>` mencantumkan berkas pada sisi yang dipilih. Secara default, sisi ini berupa cuplikan ruang kerja atau commit tujuan yang telah diresolusikan. Alat melewati berkas tanpa ekstensi kecuali `Makefile`, `Dockerfile`, `LICENSE`, `Vagrantfile`, `Containerfile`, `BUILD`, dan `WORKSPACE`.

### Keluaran {#output-3}

Daftar path yang dipisahkan dengan karakter baris baru:

```
src/main/java/com/example/UserService.java
src/test/java/com/example/UserServiceTest.java
src/main/java/com/example/internal/UserServiceImpl.java
```

Jika tidak ada nama berkas yang memuat `query_name` persis seperti yang ditulis, pencarian diulang dengan mengabaikan `_`, `-`, `.`, spasi, dan huruf besar/kecil, sehingga `fileReader` juga menemukan `file_reader.go`; daftar kemudian diikuti catatan yang menyebutkan hal tersebut. Pengulangan ini dilewati jika `case_sensitive` bernilai `true`.

Jika tidak ada yang cocok atau `query_name` kosong, alat mengembalikan string literal `// The file was not found`. Jika ada nama berkas yang mirip, maksimal lima di antaranya ditampilkan di bawah `Closest file names (approximate, not matches):`, disertai petunjuk untuk mencoba lagi dengan `fuzzy: true`.

Dengan `fuzzy: true`, daftar diawali judul `Approximate matches for "<query>", closest first:`. Pencocokan perkiraan menoleransi beberapa salah ketik dan huruf yang terlewat, membandingkan path lengkap jika kueri berisi pemisah path, mengabaikan kueri yang lebih pendek dari tiga karakter, serta melewati gambar, media, arsip, dan berkas biner lainnya.

### Batas {#limits-2}

Alat mengembalikan maksimal **100** hasil per panggilan. Jika hasilnya lebih banyak, daftar diikuti `Showing 1-100 of <total> matches.` dan nilai `offset` yang perlu diberikan untuk halaman berikutnya; mempersempit `query_name` biasanya merupakan langkah berikutnya yang lebih baik. Jika model memerlukan pencarian yang lebih luas, gunakan `code_search`.

## `code_search`

Pencarian teks lengkap di seluruh repositori. Alat ini menggunakan `git grep` sehingga memahami sintaks `pathspec` dan mengikuti `.gitignore`.

### Skema {#schema-5}

```json
{
  "name": "code_search",
  "input": {
    "search_text": "TODO|FIXME",
    "file_patterns": ["*.go", ":(exclude)vendor/"],
    "case_sensitive": false,
    "use_perl_regexp": true
  }
}
```

| Bidang | Wajib | Default | Keterangan |
| ----------------- | -------- | ---------- | ----------------------------------------------------------- |
| `search_text` | ya | — | String literal atau pola PCRE (lihat `use_perl_regexp`). |
| `file_patterns` | tidak | seluruh repositori | Array entri pathspec. Gunakan `:(exclude)pat` untuk mengecualikan pola. |
| `case_sensitive` | tidak | `false` | — |
| `use_perl_regexp` | tidak | `false` | Jika bernilai `true`, `search_text` dianggap sebagai ekspresi reguler. |

### Keluaran {#output-4}

Hasil dikelompokkan per berkas. Setiap kelompok diawali `File: <path>` dan `Match lines: <n>`, diikuti satu baris `line|content` untuk setiap baris yang cocok. Jika hanya sebagian baris ditampilkan, keluaran menyertakan catatan. Untuk melihat bagian lain dari baris yang panjang, cari teks di bagian tersebut.

```
File: path/to/example.java
Match lines: 2
433|      String name = toolRequest.get().getName();
438|      logToolRequest(newPath, tool, toolRequest.get());

File: path/to/other.java
Match lines: 1
22|      var req = new ToolRequest();
```

Jika pencarian berjalan tetapi tidak menemukan hasil, `No matches found` diikuti mode pencarian. Pada mode literal, baris kedua juga menjelaskan cara mengaktifkan pencarian regex. Jika pencarian tidak dijalankan, misalnya karena pohon kosong, tidak ada mode yang dilaporkan.

### Contoh pathspec {#pathspec-cookbook}

| Tujuan | `file_patterns` |
| ------------------------- | ------------------------------------------------------------------ |
| Satu berkas | `["src/main.go"]` |
| Semua berkas Go | `["*.go"]` |
| Semua berkas Go kecuali pengujian | `["*.go", ":(exclude)*_test.go"]` |
| Hanya satu direktori | `["src/api/"]` |
| Beberapa jenis berkas, kecuali direktori dependensi | `["*.go", "*.ts", ":(exclude)vendor/", ":(exclude)node_modules/"]` |

### Batas {#limits-3}

- `search_text` literal harus satu baris dengan panjang maksimal **256 byte UTF-8**. Karakter LF, termasuk dalam CRLF, atau kueri yang terlalu panjang ditolak sebelum Git dijalankan. Untuk mencari beberapa string literal, lakukan pemanggilan terpisah untuk setiap string.
- Baris yang cocok dan panjangnya **512 byte atau kurang** dikembalikan utuh. Untuk baris yang lebih panjang, batas ukuran tidak menghitung prefiks `line|`. Kedua mode tidak memotong karakter UTF-8 yang valid atau mengalihkan byte tersisa dari satu sisi ke sisi lain.
  - Literal: kecocokan pertama diprioritaskan. Sisa byte dibagi merata sebelum dan sesudah kecocokan (jika tersisa satu byte, bagian sesudahnya mendapat tambahan itu). Jika kecocokan tanpa membedakan huruf besar dan kecil itu sendiri melebihi 512 byte, hanya bagian awalnya yang ditampilkan.
  - Regex: menampilkan hingga 256 byte sebelum kecocokan pertama dan hingga 256 byte mulai dari kecocokan tersebut. Bagian akhir kecocokan yang panjang mungkin tidak terlihat.
- Alat mengembalikan paling banyak **100 baris yang cocok dari seluruh berkas**. Jika ada lebih banyak kecocokan, keluaran diawali catatan. Persempit `file_patterns` untuk melihat hasil lainnya.
- `search_text` yang kosong atau hanya berisi spasi mengembalikan `Error: search_text is
blank` tanpa mencocokkan semua baris.
- Secara default, alat mencari di **cuplikan yang direkam** saat peninjauan ruang kerja, atau di ref tujuan yang telah ditentukan pada mode rentang atau commit (`FileReader.Ref` diteruskan sebagai argumen posisi kepada `git grep`).

## Eksekusi alat dan penanganan kesalahan {#tool-execution-errors}

Eksekusi alat berjalan secara sinkron di dalam loop agen, dengan dua pengecualian:

- `code_comment` dikirim ke **CommentWorkerPool** sehingga loop dapat berlanjut tanpa menunggu penentuan nomor baris dan refleksi.
- `task_done` langsung mengakhiri loop tanpa memanggil penyedia.

Jika terjadi kesalahan alat, misalnya gangguan jaringan, format argumen yang keliru, atau berkas tidak ditemukan, model menerimanya sebagai hasil alat biasa dengan pesan seperti `file "src/missing.go" does not exist in the working tree.` Model kemudian dapat mencoba lagi, meminta berkas lain, atau memanggil `task_done`.

Jika nama alat tidak terdaftar, OCR tetap berjalan dan mengembalikan konstanta `tool.NotAvailableMsg`. Model menerima hasil bahwa alat tersebut tidak tersedia.

## Batas kustomisasi alat dan migrasi {#customizing-tools}

OCR menggunakan agen khusus peninjauan. Alur kerja inti dan alat bawaannya divalidasi bersama melalui pengujian dan benchmark. Pengguna tidak mengatur registri alat sendiri.

**Migrasi:** `--tools` telah dihapus dari `ocr review` dan `ocr scan`. Pemanggilan lama akan gagal dengan `unknown flag: --tools`. Hapus flag tersebut beserta argumen berkasnya dari skrip, tugas CI, dan alias shell.

- Untuk panduan peninjauan proyek tertentu, gunakan [aturan peninjauan](../review-rules/) atau `--background` (`review` juga mendukung `--background-file`).
- Untuk kebutuhan, basis pengetahuan, atau konteks bisnis eksternal lainnya, konfigurasikan [server MCP](../mcp/). MCP tersedia pada peninjauan commit dan rentang. MCP tidak tersedia pada peninjauan ruang kerja atau `scan` dan tidak dapat mengganti alat dengan nama bawaan.
- Menonaktifkan alat bawaan atau mengubah deskripsi, skema, maupun tahap ketersediaannya tidak dapat dilakukan saat aplikasi berjalan. Untuk melakukan perubahan tersebut, sunting kode sumber, buat ulang binarinya, lalu jalankan pengujian dan benchmark yang sesuai.

`--max-tools` tetap mengatur anggaran putaran pemanggilan alat. Pengaturan MCP `mcp_servers.<name>.tools` tetap menyaring alat eksternal dan tidak terkait dengan flag yang dihapus. Berkas sesi yang lama masih dapat dibaca. Jika sesi menggunakan definisi alat kustom, mulai peninjauan baru.

## Lihat juga {#see-also}

- [Arsitektur](../architecture/) — cara loop agen menjalankan alat.
- [Aturan Peninjauan](../review-rules/) — bagian yang perlu diperhatikan LLM.
- [Penampil Sesi](../viewer/) — melihat alat mana saja yang dipanggil dalam peninjauan sebelumnya.
