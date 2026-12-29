---
title: Berkontribusi
---

Mulai dengan perubahan kecil, uji secara lokal, lalu ajukan PR ke `main`. Baca aturan lengkap di [CONTRIBUTING.md](https://github.com/alibaba/open-code-review/blob/main/docs/i18n/CONTRIBUTING.id-ID.md).

## Cara berkontribusi {#ways-to-contribute}

| Tujuan | Mulai di sini |
|---|---|
| Laporkan bug beserta langkah reproduksi | [Issues](https://github.com/alibaba/open-code-review/issues/new/choose) |
| Diskusikan fitur sebelum mulai membuatnya | [Discussions](https://github.com/alibaba/open-code-review/discussions/categories/ideas) |
| Cari tugas pertama | [good first issue](https://github.com/alibaba/open-code-review/labels/good%20first%20issue) |
| Pelajari alur tinjauan | [Arsitektur](../architecture/) · [Alat Bawaan](../tools/) |
| Tambahkan pola aturan bawaan | [system_rules.json](https://github.com/alibaba/open-code-review/blob/main/internal/config/rules/system_rules.json) · [rule_docs](https://github.com/alibaba/open-code-review/tree/main/internal/config/rules/rule_docs) |
| Buat alat bawaan | [tools.json](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json) · [Go](https://github.com/alibaba/open-code-review/tree/main/internal/tool) · [Templat tugas](https://github.com/alibaba/open-code-review/tree/main/internal/config/template) |

## Pengembangan lokal {#local-development}

Instal [Go 1.26.10 atau lebih baru](https://go.dev/dl/), Git, dan Make. [Buat fork repositori](https://github.com/alibaba/open-code-review/fork), lalu ganti `YOUR_USERNAME` dengan nama pengguna GitHub Anda.

```bash
git clone https://github.com/YOUR_USERNAME/open-code-review.git
cd open-code-review
git remote add upstream https://github.com/alibaba/open-code-review.git
git switch -c docs/clarify-setup
make build
./dist/opencodereview review --commit HEAD --preview
```

Pratinjau menampilkan berkas dari commit terakhir yang akan ditinjau tanpa memanggil model. Di Windows, gunakan `dist\opencodereview.exe`.

| Perintah | Fungsi |
|---|---|
| `make build` | Kompilasi CLI ke `dist/` |
| `make check` | Format dan pemeriksaan statis |
| `make test` | Jalankan pengujian Go dengan deteksi kondisi balapan |
| `make coverage` | Periksa ambang cakupan 90% |

Untuk situs web, jalankan `npm install` lalu `npm run dev` di `pages/`. Plugin VS Code dan IntelliJ IDEA ada di `extensions/`.

## Menulis dokumentasi {#writing-guides}

- Awali dengan tujuan pembaca, contoh yang dapat dijalankan, dan hasil yang diharapkan.
- Jelaskan cara kerja OCR saat ini. Cantumkan perubahan yang memutus kompatibilitas dan langkah migrasi dalam catatan rilis. Sebutkan juga dalam panduan hanya jika berdampak pada penggunaan saat ini atau keamanan data.
- Perbarui semua terjemahan di `pages/src/content/docs/` dan tautan yang mengarah ke halaman tersebut. Periksa tautan dengan `npm test` di `pages/`.

## Pengembangan berbantuan AI {#ai-assisted-development}

- **Ungkapkan penggunaan AI saat pertama kali membuka issue atau PR**, termasuk alat dan modelnya. Jangan cantumkan AI sebagai kontributor commit.
- Pahami setiap baris. Periksa sendiri semua kode dan teks yang dihasilkan sebelum meminta tinjauan. Hindari perbaikan berulang oleh AI.
- Jawab pertanyaan pengelola berdasarkan pemahaman sendiri. Gunakan AI hanya untuk menerjemahkan atau menyunting bahasa jawaban.

Jika Anda tidak dapat memenuhi persyaratan ini, tutup issue atau PR Anda.

## Mengajukan PR {#pull-request}

1. Diskusikan perubahan besar di issue terlebih dahulu. Fokuskan setiap PR pada satu tujuan. Perbarui pengujian dan dokumentasi jika perilaku berubah.
2. Gunakan akhir baris LF. Tambahkan header SPDX pada kode baru dengan `make license-add`, lalu jalankan `make check`, `make test`, dan `make build`.
3. Gunakan format Conventional Commits yang singkat untuk pesan commit dan judul PR, misalnya `docs(cli): clarify setup`. Jangan sertakan perintah untuk melewati CI.
4. Kirim perubahan ke fork Anda, isi templat PR, dan pastikan CI lolos. Pada PR pertama, ikuti tautan dari bot untuk menandatangani Alibaba Open Source CLA.
