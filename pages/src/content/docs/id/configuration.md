---
title: Konfigurasi Model
---

Siapkan sekali untuk CLI atau skill native. Lewati langkah ini jika tinjauan dilakukan oleh agen Anda. [Mode Delegasi](../integrations/delegate/)

## Mengonfigurasi model {#configuring-a-model}

```bash
ocr config provider
```

Pilih penyedia, lakukan autentikasi dan pilih model. OCR memeriksa koneksi. Untuk mengganti model nanti:

```bash
ocr config model
```

## Memeriksa koneksi {#verify-connectivity}

```bash
ocr llm test
```

[FAQ](../faq/) · [Konfigurasi Lanjutan](../advanced-configuration/)

## Masuk dengan ChatGPT (Pratinjau) {#sign-in-with-chatgpt-preview}

Pratinjau ini menambahkan penyedia bawaan `chatgpt` untuk Responses API publik. Penyedia ini tidak memiliki variabel lingkungan untuk kunci API. Lihat [panduan pratinjau ChatGPT](../chatgpt-preview/) untuk proses masuk, persetujuan, dan batasan penggunaan.

## Mengatur bahasa peninjauan {#configuring-the-review-language}

Untuk meminta bahasa Jepang pada satu peninjauan tanpa mengubah berkas konfigurasi, biarkan `language` kosong atau belum disetel pada berkas tersebut:

```bash
OCR_LANGUAGE=Japanese ocr review
```

Anda juga dapat menyimpan bahasa untuk peninjauan berikutnya:

```bash
ocr config set language Chinese
```

Nilai `language` yang tersimpan dan tidak kosong diutamakan daripada `OCR_LANGUAGE`. Jika keduanya tidak memberikan nilai, bahasa default komentar tinjauan adalah bahasa Inggris.

- GitHub Actions: atur masukan Action `language: Japanese`.
- GitLab CI, Bitbucket Pipelines, CodeUp CI, GitFlic CI, dan Azure Pipelines: atur variabel CI `OCR_LANGUAGE=Japanese`.
- Gerrit: pada [contoh Jenkins](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/Jenkinsfile), jalankan `ocr config set language Japanese` sebelum tinjauan.

## Penyedia bawaan {#built-in-providers}

Jalankan `ocr llm providers` untuk melihat penyedia, protokol, dan URL dasar pada CLI yang terpasang. Tabel juga mencantumkan variabel lingkungan untuk kunci API.

Jika `providers.<name>.api_key` tidak diatur, OCR memeriksa variabel lingkungan terkait. Untuk `chatgpt`, gunakan `ocr auth login`.

<details>
<summary>Pengaturan penyedia dan variabel lingkungan kunci API</summary>

| Nama                  | Protokol          | URL dasar                                                             | Variabel lingkungan kunci API                       |
| --------------------- | ----------------- | -------------------------------------------------------------------- | ------------------------------------- |
<!-- docs:provider-rows -->

</details>

## Gateway pribadi {#private-gateway}

Gunakan alamat dasar API dan ID model dari gateway pribadi. Contoh ini memakai OpenAI Chat Completions dengan pemanggilan alat. Ganti URL dan model sebelum menguji.

```bash
ocr config set provider gateway
ocr config set custom_providers.gateway.url https://gateway.example.com/v1
ocr config set custom_providers.gateway.protocol openai
ocr config set custom_providers.gateway.model my-model
ocr config set custom_providers.gateway.api_key "$GATEWAY_API_KEY"
ocr llm test
```

[Konfigurasi Lanjutan](../advanced-configuration/) · [Referensi CLI](../cli-reference/)
