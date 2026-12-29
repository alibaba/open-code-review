---
title: Arsitektur
---

`ocr review` menetapkan versi yang dibandingkan sebelum memanggil model. Berkas terkait dapat berbagi percakapan, tetapi hanya satu grup yang bertanggung jawab atas tiap berkas. Jalankan `ocr review --preview` untuk melihat cakupan tanpa memanggil model.

## Alur tinjauan {#review-pipeline}

```mermaid
---
config:
  flowchart:
    rankSpacing: 24
    padding: 8
---
flowchart TD
    A["Git diff"] --> B["Filter dan aturan"]
    B --> C["Grup paralel"]
    C -.-> P["Plan"] --> M["Main"]
    C --> M
    M <--> T["Alat"]
    M --> D["Verifikasi temuan"]
    D --> E["Text / JSON / SARIF"]
```

## Masukan dan pemilihan berkas {#review-inputs}

| Masukan peninjauan | Sisi baru | Sisi lama |
| --- | --- | --- |
| `--from BASE --to HEAD` | Commit head yang dibekukan | Basis penggabungan dari kedua titik akhir yang dibekukan, yang bisa berbeda dari ujung branch tujuan |
| `--commit COMMIT` | Commit yang dibekukan | Induk pertama, termasuk untuk commit merge |
| Commit awal | Commit yang dibekukan | Pohon kosong |
| Peninjauan ruang kerja | Cuplikan ruang kerja | HEAD yang dibekukan saat inisialisasi, tanpa mundur ke commit induknya |
| Ruang kerja sebelum commit pertama | Cuplikan ruang kerja | Pohon kosong |

Peninjauan ruang kerja membekukan HEAD (atau pohon kosong) dan merekam sisi baru sekali saja, termasuk berkas yang belum dilacak dan tidak diabaikan. Perubahan setelah perekaman tidak memengaruhi patch, hasil pembacaan sumber, atau baris yang disebutkan dalam komentar. Tidak perlu penguncian atau pemantauan perubahan. Jika perekaman gagal, peninjauan berhenti. Alat MCP eksternal tidak dijalankan karena keadaannya tidak dapat dibekukan. Peninjauan ruang kerja tidak memerlukan induk HEAD sehingga klona dangkal dengan HEAD yang dapat dibaca tetap didukung.

**Urutan filter penting.** `include` dapat mengesampingkan filter jalur dan ekstensi bawaan, tetapi tidak berlaku untuk berkas biner, jalur rahasia yang dilindungi, `exclude` eksplisit, atau direktori yang sudah dilewati saat mengambil diff. Berkas yang dihapus dan patch yang terlalu besar tidak ditugaskan untuk ditinjau. Lihat [Aturan Peninjauan](../review-rules/).

Setelah penyaringan, `selectFiles` menandai diff Git tanpa hunk sebagai `unchanged`. Berkas tetap tercantum dalam daftar perubahan di prompt sebagai konteks. OCR mencatatnya sebagai berkas yang dikecualikan dan melewati estimasi biaya serta peninjauan berkas tersebut.

## Pengelompokan dan konkurensi {#grouping}

Meninjau API bersama pemanggilnya dapat mengungkap ketidakcocokan yang tidak terlihat pada diff terpisah. Namun, memasukkan semua pemanggil bisa menyisihkan kode penting. OCR menggunakan jalur, pasangan kode dan pengujian, serta referensi dalam diff.

Secara default, OCR mengelompokkan dua atau tiga berkas secara lokal. Jika jumlah baris yang ditambahkan dan dihapus kurang dari 200, berkas biasanya ditinjau bersama. Mulai dari 200 baris, berkas yang berkaitan erat tetap dikelompokkan dan sisanya ditinjau secara terpisah. Jika ada setidaknya empat berkas dan pengelompokannya belum jelas, `GROUPING_TASK` dapat mengirim satu permintaan berisi daftar lengkap berkas bernomor dan petunjuk perubahan opsional, tanpa isi patch.

Perencana lokal membuat keputusan akhir meski permintaan ke model gagal. Perencana memeriksa batas 10 berkas per grup dan anggaran prompt. `--concurrency` membatasi jumlah grup aktif (bawaan 8). Tiap grup memiliki percakapan sendiri.

Hanya satu kelompok yang bertanggung jawab meninjau setiap berkas. Berdasarkan hubungan antarkelompok yang terdeteksi secara lokal, OCR dapat menyertakan hingga dua berkas dari kelompok lain sebagai konteks hanya-baca. Bagian ini dibatasi hingga 800 token dan tidak boleh melebihi 10% dari anggaran prompt. Untuk patch yang terlalu besar, OCR hanya menyertakan path, bukan potongan diff. Jika anggaran tidak cukup, tahap perencanaan dan peninjauan utama menghapus bagian ini sebelum menghapus panduan rencana atau melewatkan peninjauan. Komentar yang dikirim melalui `code_comment` atau dipindahkan ke berkas lain hanya boleh ditujukan ke berkas yang menjadi tanggung jawab kelompok tersebut.

## Siklus agen {#agent-loop}

1. **Plan** — Secara bawaan nonaktif. Dengan `--plan`, perubahan besar dapat memicu satu permintaan daftar periksa per grup. Model melihat deskripsi alat tetapi tidak dapat memanggilnya. Kegagalan perencanaan tidak menghentikan tinjauan.
2. **Main** — Model mengumpulkan bukti dengan [alat bawaan](../tools/), melaporkan temuan melalui `code_comment`, lalu menutup putaran dengan `task_done`.
3. **`--effort`** — `low`, `medium` (bawaan), dan `high` membatasi tinjauan hingga 1, 2, dan 3 putaran. Putaran berikutnya menerima temuan terkonfirmasi tanpa rencana awal. Jika tidak ada temuan baru, tinjauan grup selesai.

`--max-tools` membatasi giliran penggunaan alat **dalam satu putaran**. Pembatalan, tiga giliran berturut-turut tanpa hasil yang valid, atau habisnya anggaran dapat menghentikan siklus lebih awal. Jika laporan kosong, periksa peringatan.

## Konteks dan anggaran token {#token-budgets}

OCR mempertahankan instruksi awal, merangkum percakapan lama, dan menyimpan sebanyak mungkin giliran lengkap terbaru beserta hasil alat. Ambang berikut memakai estimasi lokal, bukan hitungan persis penyedia.

| Batas | Dampak |
|---|---|
| `--max-tokens` | Batas masukan per tugas. Keluaran dibatasi oleh `MAX_COMPLETION_TOKENS`. |
| > 60% | Mulai kompresi di latar belakang. |
| ≥ 80% | Kompresi sinkron. Hentikan siklus jika hasilnya masih mencapai 80%. |
| `--max-tokens-budget` | Batas lunak total masukan dan keluaran tinjauan. `0` menghapus batas tanpa menonaktifkan kompresi. |

## Temuan dan keluaran {#findings}

Saat agen bekerja, proses latar mencocokkan `existing_code` dengan diff. Jika gagal, OCR dapat meminta model mencari ulang lokasinya. Nomor baris `0` berarti lokasi belum terkonfirmasi. Setelah itu, filter memeriksa temuan terhadap diff dan menghapus temuan yang terbukti keliru.

`--format` memilih teks, JSON, atau SARIF. `--analysis` menganalisis perilaku dan dampak secara paralel (hanya teks atau JSON). Periksa statusnya secara terpisah. Buka sesi JSONL di [Penampil Sesi](../viewer/) atau telusuri tahapannya melalui [Telemetri](../telemetry/).

<details>
<summary>Kapan tinjauan dapat dilanjutkan? (<code>--resume</code>)</summary>

OCR menggunakan kembali hasil berkas yang sudah ditinjau dan melanjutkan sisanya. Perubahan yang dipilih harus sama dan OCR harus dapat memverifikasi kondisi berikut:

- **Ruang kerja:** `HEAD` dan masukan tinjauan cocok dengan sesi yang disimpan.
- **Commit atau rentang:** kedua sisi perbandingan merujuk ke revisi yang sama seperti pada sesi yang disimpan. Patch yang sama saja tidak cukup.

Jika verifikasi tidak dapat dilakukan, mulai tinjauan baru.

</details>

## Modul utama {#modules}

| Kode sumber | Fungsi |
|---|---|
| [`cmd/opencodereview`](https://github.com/alibaba/open-code-review/tree/main/cmd/opencodereview) | CLI dan keluaran |
| [`internal/diff`](https://github.com/alibaba/open-code-review/tree/main/internal/diff) | Perbandingan Git |
| [`internal/agent`](https://github.com/alibaba/open-code-review/tree/main/internal/agent) | Seleksi, pengelompokan, dan penugasan |
| [`internal/config/template`](https://github.com/alibaba/open-code-review/tree/main/internal/config/template) | Prompt dan batas tugas |
| [`internal/config/rules`](https://github.com/alibaba/open-code-review/tree/main/internal/config/rules) | [Aturan Peninjauan](../review-rules/) |
| [`internal/llmloop`](https://github.com/alibaba/open-code-review/tree/main/internal/llmloop) | Siklus alat dan kompresi |
| [`internal/tool`](https://github.com/alibaba/open-code-review/tree/main/internal/tool) | [Alat Bawaan](../tools/) |
| [`internal/session`](https://github.com/alibaba/open-code-review/tree/main/internal/session) | Penyimpanan sesi dan titik pemulihan |

[Berkontribusi](../contributing/) · [Referensi CLI](../cli-reference/)
