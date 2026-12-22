---
title: ACP
sidebar:
  order: 6
---

**Fitur eksperimental:** Adaptor ACP masih belum stabil dan hanya didukung jika dikompilasi secara lokal dari kode sumber. Saat meningkatkan versi, perbarui kode sumber lalu build ulang.

## Prasyarat {#prerequisites}

- Pasang [CLI OCR](../../installation/), konfigurasikan [model peninjauan](../../configuration/), lalu periksa koneksi dengan `ocr llm test`.
- Untuk mem-build adaptor, siapkan salinan kode sumber yang memuat `acp/`, serta Git dan Go 1.26.10+. Build CLI OCR dari kode sumber juga memerlukan Go 1.26.10+.
- Gunakan klien yang mendukung ACP v1 melalui stdio dan dapat menjalankan agen dengan perintah kustom.

Adaptor dan CLI OCR di-build secara terpisah. Petunjuk berikut menggunakan build lokal.

## Build adaptor dan hubungkan klien {#build-and-connect-your-client}

Jalankan dari root repositori.

```bash
make -C acp build
command -v ocr
```

Hasil build berada di `dist/ocr-acp`. Isi `--ocr-binary` di bawah dengan path absolut yang dicetak oleh `command -v ocr`.

Tambahkan konfigurasi berikut ke pengaturan Agent di klien. Ganti setiap placeholder `/absolute/path` dan nilai model pengurai dengan pengaturan Anda sendiri.

```json
{
  "agent_servers": {
    "OpenCodeReview": {
      "type": "custom",
      "command": "/absolute/path/open-code-review/dist/ocr-acp",
      "args": [
        "--ocr-binary",
        "/absolute/path/ocr"
      ],
      "env": {
        "OCR_ACP_PARSER_PROVIDER": "anthropic",
        "OCR_ACP_PARSER_MODEL": "deepseek-flash",
        "OCR_ACP_PARSER_BASE_URL": "https://your-gateway.example",
        "OCR_ACP_PARSER_API_KEY": "YOUR_PARSER_API_KEY"
      }
    }
  }
}
```

Nama kolom bisa berbeda antar klien. Lihat panduan konfigurasi ACP untuk klien Anda.

## Jalankan peninjauan atau pemindaian {#run-a-review-or-scan}

Kirim perintah berikut dalam percakapan OpenCodeReview.

| Permintaan | Perintah |
| --- | --- |
| Tinjau perubahan staged, unstaged, dan untracked | `/review` |
| Jalankan paling banyak satu putaran peninjauan | `/review --effort low` |
| Tinjau commit terakhir yang di-checkout | `/review --commit HEAD` |
| Bandingkan dua ref yang sudah ada | `/review --from main --to HEAD` |
| Pindai sebuah direktori | `/scan --path internal/agent` |
| Pindai beberapa path | `/scan --path internal/agent,internal/config` |

Saat meninjau, direktori kerja harus berupa repositori Git dan path hasil peninjauan ditentukan relatif terhadap root repositori tersebut. Saat memindai, direktori kerja sesi menjadi root.

`--effort low` menjalankan paling banyak satu putaran peninjauan, `medium` paling banyak dua, dan `high` paling banyak tiga. Peninjauan dapat berhenti lebih awal jika satu putaran tidak menemukan hal baru. Jika opsi ini tidak disertakan, OCR memakai nilai yang sudah dikonfigurasi. Mengurangi jumlah putaran dapat membuat beberapa temuan terlewat, jadi pilih sesuai kebutuhan Anda.

Jika klien mendukung saran perintah ACP, ketik `/` untuk melihat perintah dan opsi yang tersedia.

Jika klien melampirkan tautan ke berkas lokal, kirim tautan tersebut dengan `/scan` tanpa `--path`. Tautan berkas tidak dapat digabung dengan `/review` atau dengan path pemindaian eksplisit. Tautan yang tidak didukung atau ambigu akan ditolak agar cakupan pemindaian tidak melebar.

Adaptor hanya menerima opsi CLI yang terdokumentasi berikut.

- Peninjauan: `--commit`, `--from`, `--to`, `--effort`, `--no-filter`, `--background`, `--background-file`.
- Pemindaian: `--path`, `--batch`, `--no-plan`, `--no-dedup`, `--no-summary`, `--background`.

`/review` tidak mendukung `--staged`. Perintah dalam percakapan juga menolak opsi keluaran seperti `--format` dan `--audience`, serta opsi pengganti konfigurasi seperti `--repo`, `--model`, dan `--provider`. Konfigurasikan model peninjauan langsung melalui OCR.

## Aktifkan permintaan dalam bahasa alami {#enable-natural-language-requests}

Model pengurai mengubah permintaan dalam bahasa alami menjadi perintah peninjauan atau pemindaian, atau meminta klarifikasi jika informasinya belum lengkap. Model ini dikonfigurasi terpisah dari model peninjauan OCR. Pemilihan model di klien tidak mengatur salah satu model tersebut.

Tambahkan pengaturan berikut ke objek `env` milik Agent, lalu ganti placeholder untuk model dan kunci.

```json
{
  "OCR_ACP_PARSER_PROVIDER": "openai",
  "OCR_ACP_PARSER_MODEL": "YOUR_TOOL_CALLING_MODEL",
  "OCR_ACP_PARSER_BASE_URL": "https://your-gateway.example",
  "OCR_ACP_PARSER_API_KEY": "YOUR_PARSER_API_KEY"
}
```

Contoh ini memakai protokol Chat Completions yang kompatibel dengan OpenAI. Gunakan penyedia `anthropic` untuk memakai protokol Anthropic Messages. Jika memakai gateway yang kompatibel, isi `OCR_ACP_PARSER_BASE_URL` dengan URL dasar API gateway tersebut.

Aturan path URL dasar bergantung pada protokol.

| Protokol | Contoh `OCR_ACP_PARSER_BASE_URL` | URL permintaan yang sebenarnya |
| --- | --- | --- |
| `openai` | `https://gateway.example/v1` | `https://gateway.example/v1/chat/completions` |
| `anthropic` | `https://gateway.example` | `https://gateway.example/v1/messages` |

Anda juga bisa memberikan URL lengkap yang berakhiran `/chat/completions` atau `/v1/messages`. Adaptor tidak akan menambahkan akhiran itu lagi. Untuk Anthropic, URL dasar berakhiran `/v1` akan menghasilkan `/v1/v1/messages`. Gunakan path sesuai kebutuhan gateway.

| Variabel lingkungan | Flag saat memulai | Kegunaan |
| --- | --- | --- |
| `OCR_ACP_PARSER_PROVIDER` | `--parser-provider` | `openai` atau `anthropic` |
| `OCR_ACP_PARSER_MODEL` | `--parser-model` | Model yang mendukung pemanggilan alat |
| `OCR_ACP_PARSER_BASE_URL` | `--parser-base-url` | Pengganti URL dasar API, opsional |
| `OCR_ACP_PARSER_API_KEY` | Tidak ada | Kunci model pengurai, hanya melalui variabel lingkungan |

Protokol pengurai yang didukung adalah `openai` dan `anthropic`. `openai-responses` dan `anthropic-bedrock` tidak didukung.

Permintaan ke pengurai Anthropic secara eksplisit menonaktifkan Thinking agar pemanggilan alat `submit_intent` yang wajib dapat berjalan. Pengaturan Thinking untuk model peninjauan OCR tetap sama.

Setelah mengonfigurasi pengurai, mulai percakapan baru dan coba permintaan berikut.

```text
Review the changes in my current workspace.
Review the latest checked-out commit.
Scan internal/agent for potential issues.
```

Jika permintaan ambigu, jawab pertanyaan klarifikasi sebelum perintah dijalankan. Model diarahkan untuk bertanya dan menjelaskan dalam bahasa Anda. Pesan validasi dan label laporan yang sudah ditentukan tetap berbahasa Inggris. Slash command tetap berfungsi jika pengurai tidak tersedia. Konfigurasi pengurai yang tidak lengkap menghasilkan pesan kesalahan saat memulai.

Frasa “commit terakhir yang di-checkout” dipetakan ke `/review --commit HEAD`. Setiap sesi menyimpan satu permintaan klarifikasi yang masih tertunda. Informasi dari kolom yang kompatibel dapat dihimpun melalui beberapa klarifikasi, dan nilai baru yang diberikan secara eksplisit menggantikan nilai lama. Kolom milik jenis peninjauan lain tidak digabungkan. Status ini dihapus setelah tugas selesai atau dibatalkan dan tidak dipulihkan antar sesi.

## Baca hasil dan batalkan pekerjaan {#read-results-and-cancel-work}

Tampilan progres memakai log dan JSON akhir yang sudah dihasilkan CLI OCR. Tampilan ini menampilkan aktivitas terakhir yang dilaporkan dan total waktu berlalu. Tahapan kelompok berkas, durasi tahapan, dan waktu menunggu model tidak dihitung berdasarkan perkiraan.

Satu entri **OCR review** atau **OCR scan** menampilkan progres dan waktu eksekusi yang diukur secara lokal. Buka detail entri untuk melihat **Command:**, direktori kerja, dan log teks biasa yang dibatasi ukurannya. Diagnostik tetap berada di bagian detail dan tidak menggantikan judul progres. Perintah dan log juga tidak diulang dalam isi percakapan. Klien menentukan apakah detail terbuka saat pertama ditampilkan.

Laporan akhir terlebih dahulu menampilkan status penyelesaian, jumlah berkas dan temuan, serta sebaran tingkat keparahan. Setiap temuan memiliki judul bernomor yang memuat tingkat keparahan dan lokasi berkas, diikuti kategori, penjelasan, dan blok kode dengan penanda bahasa. Saran perbaikan ditandai dengan jelas sebagai belum diterapkan. Setiap temuan hanya muncul sekali. Lokasi yang valid ditautkan ke berkas. Berkas yang hilang, nomor baris yang tidak valid, dan path di luar root direktori kerja tetap berupa teks biasa. Cara hasil ditampilkan dan perilaku saat diklik bergantung pada versi klien.

Rincian kegagalan parsial dan pemberitahuan batas anggaran tetap ditampilkan. Bagian bawah laporan mencantumkan total token kumulatif dan waktu eksekusi yang dilaporkan OCR jika data tersedia. Detail eksekusi juga menampilkan jumlah pemanggilan alat serta token masukan, keluaran, dan cache jika tersedia. Data yang tidak tersedia dilewati. Pengukur waktu langsung mencatat durasi eksekusi lokal yang dapat berbeda dari durasi yang dilaporkan OCR. Total token dihitung dari semua permintaan ke model, bukan hanya dari token jawaban yang baru dihasilkan.

Gunakan tombol batal di klien untuk menghentikan permintaan. Adaptor membatalkan tugas dan menunggu proses yang dikelolanya menyelesaikan pembersihan. Untuk membatasi durasi seluruh giliran percakapan, termasuk proses penguraian, tambahkan `"--turn-timeout", "10m"` ke array `args` milik Agent. Nilai default adalah `0` (tanpa batas untuk seluruh giliran). Permintaan ke pengurai memiliki batas default sendiri, yaitu 15 detik. Setelah batas waktu terlampaui, adaptor meminta Anda mencoba lagi.

## Pemecahan masalah {#troubleshooting}

| Gejala | Yang perlu diperiksa |
| --- | --- |
| Agen gagal dimulai | Periksa path dan izin kedua berkas executable. Jalankan `ocr llm test` untuk memeriksa konfigurasi OCR. Hapus pengaturan pengurai yang tidak lengkap atau isi semua nilai yang wajib. |
| Slash command berjalan, tetapi permintaan bahasa alami tidak | Konfigurasikan variabel lingkungan `OCR_ACP_PARSER_*` secara terpisah, lalu periksa penyedia, model, kunci, dan URL gateway. |
| Penguraian bahasa alami melampaui batas waktu | Penguraian memiliki batas default 15 detik sendiri dan OCR belum dimulai. Gunakan informasi tahap permintaan, status HTTP, dan respons penyedia dari diagnostik untuk mencari penyebabnya. Menambah `--turn-timeout` tidak memperpanjang batas pengurai. Coba lagi atau gunakan `/review` dan `/scan` untuk melewati penguraian. |
| Peninjauan gagal atau mengembalikan hasil parsial | Buka detail peninjauan atau pemindaian OCR untuk melihat diagnostik, lalu baca pesan kegagalan terakhir. Periksa konfigurasi model OCR dan ketersediaan penyedia. |
| Tugas terlalu lama | Batalkan tugas, lihat detail progres, atau tetapkan batas waktu untuk seluruh giliran. Untuk peninjauan, `--effort low` mengurangi jumlah putaran. |
| Perilaku lama masih muncul setelah build ulang | Periksa path biner yang dikonfigurasi, lalu mulai percakapan OpenCodeReview baru. Mulai ulang Agent atau klien jika proses lama masih digunakan. |

Jika koneksi bermasalah, periksa log ACP klien dan diagnostik pada stderr adaptor. Hapus kunci dan kode sumber privat sebelum membagikan log.

## Peningkatan versi dan batas dukungan {#upgrade-and-support-boundaries}

Setelah memperbarui kode sumber, jalankan lagi `make -C acp build` dan mulai percakapan OpenCodeReview baru. Proses yang sedang berjalan dan pesan lama tidak memuat pembaruan tersebut. Pemulihan sesi belum didukung. Percakapan baru tidak menyimpan permintaan klarifikasi dari percakapan sebelumnya.

Adaptor saat ini memakai transport stdio lokal. HTTP, beberapa root ruang kerja, penyuntingan berkas otomatis, serta permintaan gambar atau audio belum didukung. Klien ACP lain memerlukan pemeriksaan kompatibilitas tersendiri. Lolos uji protokol belum memastikan antarmuka setiap klien berperilaku sesuai harapan.

## Lihat juga {#see-also}

- [Konfigurasi](../../configuration/) — Pengaturan model peninjauan OCR dan penyedia.
- [Referensi CLI](../../cli-reference/) — Rincian opsi peninjauan dan pemindaian.
- [Pengantar ACP](https://agentclientprotocol.com/get-started/introduction) — Pengantar resmi Agent Client Protocol.
