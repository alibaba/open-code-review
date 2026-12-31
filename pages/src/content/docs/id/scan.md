---
title: Pemindaian Berkas
---

Gunakan `ocr review` untuk perubahan dan `ocr scan` untuk berkas lengkap, meski tidak ada perubahan. [Tinjauan Kode](../review/)

## Mulai dari satu direktori {#directory}

Ganti `src` dengan jalur relatif terhadap akar repositori. Periksa jumlah berkas dan baris sebelum mengirim seluruh isi berkas ke model.

```bash
ocr scan --path src --preview
```

Periksa cakupan, atur model, lalu jalankan tanpa `--preview`. [Konfigurasi Model](../configuration/)

```bash
ocr scan --path src
```

## Pilih berkas atau direktori {#paths}

```bash
ocr scan --path src/api,src/checkout.ts
```

## Kecualikan berkas yang dihasilkan {#exclude}

```bash
ocr scan --path src --exclude '**/generated/**,*.pb.go'
```

[Aturan Peninjauan](../review-rules/)

## Pindai seluruh repositori {#repository}

Tanpa `--path`, semua berkas yang memenuhi syarat dipindai. Untuk proyek besar, pratinjau lalu pindai per direktori agar penggunaan token terkendali.

Batasi total token dengan `--max-tokens-budget`. Hasilnya bisa parsial, jadi periksa cakupan dan peringatan. [Referensi CLI](../cli-reference/)

```bash
ocr scan --preview
```

```bash
ocr scan
```

## Lanjutkan proses yang terhenti {#resume}

Temukan ID sesi dan gunakan cakupan semula. Mulai lagi jika masukan berubah.

```bash
ocr session list
ocr scan --path src --resume <session-id>
```

[Penampil Sesi](../viewer/) · [Referensi CLI](../cli-reference/)
