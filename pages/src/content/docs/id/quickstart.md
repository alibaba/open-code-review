---
title: Mulai Cepat
---

Jalankan tinjauan kode pertama Anda di repositori Git. Kedua cara memerlukan Git 2.41+ dan CLI `ocr`.

<!-- agent -->

## 1. Instal skill {#install-skills}

Di proyek Anda, pilih agen (Claude Code, Codex, Cursor, dll.) dan skill di bawah ini.

```bash
npx skills add alibaba/open-code-review
```

Jika `ocr` belum tersedia, agen dapat menginstalnya dengan izin. Instalasi manual: [Instalasi](../installation/).

## 2. Pilih peninjau {#choose-mode}

- **Mode native (disarankan)** `open-code-review` — Agen khusus OCR menjalankan seluruh proses tinjauan, termasuk menemukan lokasi masalah dan memeriksa ulang temuan. Sebelum memulai, atur model dengan `ocr config provider` di terminal.
- **Mode delegasi** `open-code-review-delegate` — Gunakan model dan kuota agen tanpa kredensial OCR terpisah.

## 3. Minta agen meninjau {#ask-agent}

Kirim salah satu perintah berikut ke agen. Untuk mode delegasi, ganti `open-code-review` dengan `open-code-review-delegate`.

**Tinjau perubahan lokal**

```text
Tinjau perubahan lokal saya dengan open-code-review.
```

**Tinjau PR GitHub**

Ganti URL contoh dengan tautan lengkap PR yang ingin ditinjau. Untuk meninjau PR, masuk ke GitHub CLI (`gh`). Mode native juga memerlukan Python 3.

```text
Tinjau PR ini dengan open-code-review: https://github.com/alibaba/open-code-review/pull/2471
```

Periksa berkas yang ditinjau, temuan, dan hal yang belum terverifikasi dalam laporan agen.

[Agen Pemrograman](../integrations/coding-agents/) · [Mode Delegasi](../integrations/delegate/) · [FAQ](../faq/)

<!-- cli -->

## 1. Instal CLI {#step-1-install-the-cli}

```bash
npm install -g @alibaba-group/open-code-review
```

Perintah ini memerlukan Node.js. Opsi lain: [Instalasi](../installation/).

## 2. Hubungkan model {#step-2-configure-an-llm}

```bash
ocr config provider
```

Pilih penyedia, lakukan autentikasi, lalu pilih model. OCR menguji koneksi secara otomatis.

## 3. Jalankan tinjauan {#step-4-run-your-first-review}

Pilih satu perintah sesuai cakupan tinjauan. OCR mengirim perubahan dan kode terkait ke penyedia.

```bash
ocr review  # Tinjau perubahan yang belum di-commit
```

```bash
ocr review --commit HEAD  # Tinjau commit terakhir
```

```bash
ocr review --from main  # Tinjau commit di cabang saat ini sejak terpisah dari main
```

Tambahkan `--preview` ke perintah yang dipilih untuk melihat cakupan tanpa memanggil model, misalnya `ocr review --preview`.

Periksa nama berkas, nomor baris, dan ringkasan. Contoh:

```text
─── src/checkout.ts:24 ───
An empty cart passes this check.
[ocr] Summary: 1 file(s) reviewed, 1 comment(s), ...
```

[Tinjauan Kode](../review/) · [Pemindaian Berkas](../scan/) · [Penampil Sesi](../viewer/) · [FAQ](../faq/)
