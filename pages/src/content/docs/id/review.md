---
title: Tinjauan Kode
---

Gunakan `ocr review` untuk perubahan dan `ocr scan` untuk berkas lengkap, meski tidak ada perubahan. [Pemindaian Berkas](../scan/)

## Perubahan lokal {#workspace}

Lihat berkas yang dipilih dan alasan pengecualian tanpa memanggil model:

```bash
ocr review --preview
```

Mencakup perubahan yang sudah dan belum di-stage serta berkas tak terlacak yang tidak diabaikan Git. Periksa alasan pengecualian sebelum mengubah aturan.

Sebelum tinjauan native, siapkan model. OCR mengirim perubahan terpilih dan konteks kode terkait ke penyedia. [Konfigurasi Model](../configuration/)

```bash
ocr review
```

## Tinjau cabang {#branch}

```bash
ocr review --from main --to HEAD
```

Tinjau commit sejak cabang ini terpisah dari `main`, tanpa perubahan yang belum di-commit. Ganti `main` dengan cabang dasar Anda.

## Satu commit {#commit}

```bash
ocr review --commit HEAD
```

Ganti `HEAD` dengan hash commit untuk meninjau perubahan sebelumnya.

## Analisis dampak perubahan {#analysis}

Tinjauan biasa mencari cacat kode. Tambahkan `--analysis` untuk menyelidiki **perubahan perilaku, pihak yang terdampak, dan hal yang perlu diperiksa sebelum penggabungan** secara paralel dengan tinjauan.

Misalnya, sebuah PR mengubah kode respons saat pengguna mencoba membayar dengan keranjang kosong dari `200` menjadi `400`. Meskipun perubahan ini disengaja, apakah klien versi lama dapat menangani kesalahan tersebut?

Di cabang PR, jalankan perintah ini untuk membandingkannya dengan cabang tujuan `main`:

```bash
ocr review --from main --analysis
```

Anda juga dapat menganalisis perubahan lokal (`ocr review --analysis`) atau satu commit (`ocr review --commit HEAD --analysis`).

Jalankan `ocr viewer` dan buka sesi tersebut. Tab **Review** menampilkan temuan, sedangkan **Analysis** menampilkan laporan dampak. Klik nomor kutipan untuk melihat buktinya.

> Analisis menggunakan token tambahan dan tidak bisa digabungkan dengan `--preview`, `--resume`, atau `--format sarif`. Periksa status **Analysis** secara terpisah karena tinjauan yang berhasil tidak menjamin analisis selesai.

## Berikan konteks {#context}

Jelaskan perilaku yang diharapkan dalam satu kalimat atau berkas persyaratan untuk tinjauan ini. Gunakan aturan proyek untuk ketentuan tetap.

```bash
ocr review --background "Reject orders with an empty cart."
```

```bash
ocr review --background-file requirements.md
```

[Peninjauan Berdasarkan Kebutuhan](../reviewing-requirements/) · [Aturan Peninjauan](../review-rules/)

## Kecepatan dan kedalaman {#effort}

Gunakan `low` untuk hasil cepat. Nilai bawaan adalah `medium`. Untuk perubahan penting, `high` memungkinkan lebih banyak putaran sehingga waktu dan penggunaan token bisa meningkat.

```bash
ocr review --effort low
```

## Pahami hasilnya {#results}

Periksa jumlah berkas dan peringatan. Nol komentar tidak berarti semua berkas diperiksa. Jika dilewati, pratinjau cakupannya. Jika hanya sebagian selesai, periksa berkas yang terlewat.

Periksa saran berdasarkan jalur dan nomor baris. Buka sesi untuk membandingkan hasil dan menandai perbaikan. [Penampil Sesi](../viewer/)

## Lanjutkan proses yang terhenti {#resume}

Temukan ID sesi dan gunakan cakupan semula. Mulai lagi jika masukan berubah.

```bash
ocr session list
ocr review --resume <session-id>
```

[Referensi CLI](../cli-reference/) · [FAQ](../faq/)
