---
title: Alat Bawaan
---

Agen Review dan Scan memanggil alat berikut dalam siklus utama. Tahap Plan tidak dapat memanggil alat. Prompt perencanaan Review hanya memuat deskripsi alat.

## Ringkasan alat {#tool-overview}

| Alat | Fungsi | Review | Scan |
|---|---|:---:|:---:|
| [`file_read`](#fileread) | Baca isi berkas | ✓ | ✓ |
| [`file_read_diff`](#filereaddiff) | Lihat perubahan | ✓ | — |
| [`file_find`](#filefind) | Cari nama berkas | ✓ | ✓ |
| [`code_search`](#codesearch) | Cari kode | ✓ | ✓ |
| [`code_comment`](#codecomment) | Laporkan temuan | ✓ | ✓ |
| [`task_done`](#taskdone) | Akhiri siklus | ✓ | ✓ |

`--analysis` menjalankan tugas terpisah yang membaca bukti tersimpan dengan `context_read` dan mengirim laporan dampak dengan `submit_analysis`.

[Definisi alat](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json) · [Server MCP](../mcp/)

## `file_read`

Membaca berkas dengan nomor baris, bukan direktori. `IS_TRUNCATED` menandakan hasil terpotong. Jika batas 500 baris atau 256 KiB tercapai, lanjutkan dari baris setelah baris terakhir dalam `LINE_RANGE`. Setiap baris dibatasi hingga 2.048 byte. Mempersempit rentang tidak akan menampilkan bagian baris yang terpotong.

| Parameter | Tipe | Nilai bawaan | Keterangan |
|---|---|---|---|
| `file_path` | string | Wajib | Jalur relatif dari akar repositori. |
| `start_line` | integer | `1` | Baris awal, mulai dari 1. |
| `end_line` | integer | EOF | Termasuk baris akhir. |
| `side` | string | `new` | [Khusus Review](#comparison-sides): `new` atau `old`. |

<details>
<summary>Contoh pemanggilan: file_read</summary>

```json
{
  "name": "file_read",
  "input": {"file_path": "src/cart.go", "start_line": 10, "end_line": 12}
}
```

```text
File: src/cart.go (Total lines: 24)
IS_TRUNCATED: false
LINE_RANGE: 10-12
10|func first(items []Item) Item {
11|    return items[0]
12|}
```

</details>

## `file_read_diff`

Membaca patch dalam kumpulan perubahan yang sama. Jalur yang tidak ditemukan tercantum setelah hasil yang tersedia. Setiap baris mempertahankan awalan diff dan maksimal 2.048 byte teks. Perubahan bisa berada di bagian yang terpotong.

| Parameter | Tipe | Nilai bawaan | Keterangan |
|---|---|---|---|
| `path_array` | string[] | Wajib | Satu atau beberapa jalur yang berubah. |

<details>
<summary>Contoh pemanggilan: file_read_diff</summary>

```json
{
  "name": "file_read_diff",
  "input": {"path_array": ["src/cart.go", "src/cart_test.go"]}
}
```

</details>

## `file_find`

Mengembalikan hingga 100 jalur. Jika nama berkas tidak cocok, pencarian beralih ke jalur lengkap relatif terhadap akar repositori.

| Parameter | Tipe | Nilai bawaan | Keterangan |
|---|---|---|---|
| `query_name` | string | Wajib | Potongan teks, bukan glob. |
| `case_sensitive` | boolean | `false` | Bedakan huruf besar dan kecil. |
| `side` | string | `new` | [Khusus Review](#comparison-sides): `new` atau `old`. |

<details>
<summary>Contoh pemanggilan: file_find</summary>

```json
{
  "name": "file_find",
  "input": {"query_name": "src/cart"}
}
```

</details>

## `code_search`

Mencari isi berkas dengan `git grep`. Hasil dibatasi hingga 100 baris yang cocok dari seluruh berkas dan 512 byte teks per baris. Persempit `file_patterns` untuk melihat hasil lainnya.

| Parameter | Tipe | Nilai bawaan | Keterangan |
|---|---|---|---|
| `search_text` | string | Wajib | Tidak boleh kosong. Teks literal satu baris, maksimal 256 byte UTF-8. |
| `file_patterns` | string[] | Semua berkas | Git pathspec |
| `case_sensitive` | boolean | `false` | Bedakan huruf besar dan kecil. |
| `use_perl_regexp` | boolean | `false` | Gunakan PCRE alih-alih teks literal. |
| `side` | string | `new` | [Khusus Review](#comparison-sides): `new` atau `old`. |

<details>
<summary>Contoh pemanggilan: code_search · Git pathspec</summary>

```json
{
  "name": "code_search",
  "input": {
    "search_text": "first(",
    "file_patterns": ["*.go", ":(exclude)vendor/"]
  }
}
```

| Tujuan | `file_patterns` |
| ------------------------- | ------------------------------------------------------------------ |
| Satu berkas | `["src/main.go"]` |
| Semua berkas Go | `["*.go"]` |
| Semua berkas Go kecuali pengujian | `["*.go", ":(exclude)*_test.go"]` |
| Hanya satu direktori | `["src/api/"]` |
| Beberapa jenis berkas, kecuali direktori dependensi | `["*.go", "*.ts", ":(exclude)vendor/", ":(exclude)node_modules/"]` |

</details>

## `code_comment`

Kirim satu atau beberapa temuan dalam larik objek `comments`. Tabel ini menjelaskan setiap objek. Membaca berkas sebagai konteks tidak menjadikannya sasaran tinjauan.

| Parameter | Tipe | Nilai bawaan | Keterangan |
|---|---|---|---|
| `path` | string | Wajib | Berkas sasaran dalam grup ini. |
| `content` | string | Wajib | Kondisi pemicu dan dampak. |
| `existing_code` | string | Wajib | Salin kode apa adanya untuk menentukan lokasi komentar. Untuk Review, gunakan hanya baris tambahan yang berurutan dalam diff. Untuk Scan, gunakan baris dari berkas yang sedang dipindai. |
| `category` | string | Wajib | `bug`, `security`, `performance`, `maintainability`, `test`, `style`, `documentation`, `other` |
| `severity` | string | Wajib | `critical`, `high`, `medium`, `low` |
| `suggestion_code` | string | — | Kode pengganti opsional, tidak diterapkan otomatis. |

<details>
<summary>Contoh pemanggilan: code_comment</summary>

```json
{
  "name": "code_comment",
  "input": {
    "comments": [
      {
        "path": "src/cart.go",
        "content": "An empty cart causes an index-out-of-range panic.",
        "existing_code": "return items[0]",
        "category": "bug",
        "severity": "high"
      }
    ]
  }
}
```

</details>

## `task_done`

Mengakhiri siklus alat saat ini, bukan seluruh tinjauan.

| Parameter | Tipe | Nilai bawaan | Keterangan |
|---|---|---|---|
| `state` | string | Wajib | `DONE` jika selesai, `FAILED` jika tidak dapat diselesaikan. |

<details>
<summary>Contoh pemanggilan: task_done</summary>

```json
{"name": "task_done", "input": {"state": "DONE"}}
```

</details>

## Sisi perbandingan {#comparison-sides}

`file_read`, `file_find`, dan `code_search` menggunakan [versi tetap](../architecture/#review-inputs) yang sama dengan diff. Hanya Review yang menerima `side`. Scan menolaknya.

| `side` | Versi | Kegunaan |
|---|---|---|
| `new` | Sesudah (bawaan) | Jalur dan nomor baris baru |
| `old` | Sebelum | Berkas terhapus dan jalur sebelum diganti nama |

## Eksekusi dan kesalahan {#execution}

Alat tidak beralih sisi jika berkas tidak ditemukan. Jalur atau argumen yang salah mengembalikan kesalahan ke model agar permintaan dapat diperbaiki. Hasil pencarian kosong bukan kesalahan. `code_comment` mengantrekan temuan untuk [diverifikasi](../architecture/#findings). Panggilan yang berhasil tidak menjamin temuan masuk ke laporan.

## Memperluas kemampuan OCR {#extending-ocr}

Alat bawaan disertakan dalam OCR. Anda tidak dapat menonaktifkan atau mengubahnya saat OCR berjalan, maupun menggantinya dengan alat MCP bernama sama.

| Tujuan | Cara |
|---|---|
| Tetapkan pedoman tinjauan proyek | [Aturan Peninjauan](../review-rules/) |
| Tambahkan konteks untuk satu tinjauan | `--background` (`ocr review` juga mendukung `--background-file`) |
| Hubungkan basis pengetahuan atau layanan eksternal | [Server MCP](../mcp/) · Hanya untuk tinjauan commit atau rentang |
| Tambahkan atau ubah alat bawaan | [Berkontribusi](../contributing/) · Ubah kode sumber, kompilasi ulang, lalu jalankan pengujian dan tolok ukur. |
