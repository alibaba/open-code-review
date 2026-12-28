---
title: Peninjauan Berdasarkan Kebutuhan
sidebar:
  order: 8
---

Berikan kriteria penerimaan suatu perubahan kepada OCR agar peninjauan mencakup perilaku bisnis dan cacat kode. Alur kerja yang disarankan adalah menyimpan kebutuhan di berkas Markdown lokal, lalu meneruskannya dengan `--background-file`.

## Berkas kebutuhan untuk satu perubahan {#requirements-file-for-a-change}

Untuk satu perubahan, simpan berkas Markdown lokal yang ringkas, misalnya `docs/requirements/checkout.md`:

```markdown
# Checkout requirements

Scope: src/checkout/**
Review changes against these criteria and cite the requirement ID in findings.

- PAY-1: Reject checkout when the cart is empty.
- PAY-2: Calculate the total on the server; never trust a client-supplied total.
- PAY-3: A repeated idempotency key must not create a second charge.

Out of scope: refunds and subscription billing.
```

Jalankan perintah berikut dari root repositori setelah OCR dikonfigurasi dan branch `main` tersedia:

```bash
ocr review --from main --to HEAD --background-file docs/requirements/checkout.md
```

`--background-file` memberikan konteks untuk seluruh peninjauan. Path relatif dihitung dari **root repositori**, sekalipun Anda menjalankan OCR dari subdirektori. Path absolut juga didukung. Jika Anda juga menggunakan `--background`, isi berkas diutamakan dan teks dari flag tersebut diabaikan. Batasi isi berkas pada hal yang relevan. OCR memberi peringatan jika isi melebihi 2.000 karakter dan menolaknya jika melebihi 8.000 karakter, dihitung setelah sanitasi. Ukuran berkas masukan maksimal 1 MiB dan isinya harus tetap ada setelah sanitasi.

## Kebutuhan dari basis pengetahuan internal {#requirements-from-an-internal-knowledge-base}

Jika menggunakan basis pengetahuan internal, ekspor kebutuhan, batasan, dan kriteria penerimaan yang relevan ke berkas Markdown lokal yang ringkas, lalu teruskan dengan `--background-file`. Menyebut nama berkas atau menyertakan tautan eksternal dalam konteks peninjauan tidak membuat OCR otomatis memuat dokumen atau membuka tautannya. Sertakan kriteria yang sebenarnya, lalu periksa temuan berdasarkan spesifikasi dan hasil pengujian.

## Batasan {#limitations}

OCR menggunakan kebutuhan sebagai konteks untuk satu peninjauan. Saat ini belum ada cara khusus untuk mengaitkan dokumen referensi dengan modul atau direktori secara terpisah dari aturan peninjauan. Aturan berdasarkan path menentukan teks aturan yang berlaku untuk berkas yang cocok dan tidak berfungsi untuk melampirkan bahan referensi. Jika kebutuhan akan integrasi basis pengetahuan berkembang, dukungan khusus dapat dirancang secara terpisah.

## Lihat Juga {#see-also}

- [Referensi CLI](../cli-reference/) — `ocr review --background-file` dan flag peninjauan lainnya.
- [Aturan Peninjauan](../review-rules/) — lapisan aturan, aturan berdasarkan path, dan cara menentukan aturan yang berlaku.
