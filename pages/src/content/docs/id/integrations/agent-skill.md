---
title: Agent Skills
---

Pilih platform, lalu model yang akan meninjau kode. Kedua mode memakai Git 2.41+ dan CLI `ocr`. [Agen Pemrograman](../integrations/coding-agents/)

## Pemasangan {#install}

Jalankan dari dalam proyek yang akan menggunakan skill ini.

```bash
npx skills add alibaba/open-code-review --skill open-code-review
```

Perintah ini memasang direktori skill dari
[registri skill](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md)
ke proyek. Agen pengodean yang mengikuti konvensi skill akan memuatnya saat dijalankan kembali. Jalankan ulang perintah tersebut untuk memperbarui skill ke versi terbaru.

> **Prasyarat:** Mode native memerlukan penyedia model yang sudah dikonfigurasi di OCR lokal. Jangan tempel kredensial ke percakapan. Jika `ocr` belum tersedia, petunjuk pemecahan masalah pada skill menjelaskan cara memasangnya dengan `npm install -g @alibaba-group/open-code-review`. Python 3 dan `gh` yang sudah diautentikasi hanya diperlukan untuk mode PR GitHub. Lihat [Konfigurasi](../../configuration/).

## Jalankan tinjauan {#usage}

```text
Tinjau perubahan lokal saya dengan open-code-review.
```

Untuk memakai langganan agen, minta `open-code-review-delegate`. Batas penggunaan dan biaya agen tetap berlaku.

```bash
npx skills add alibaba/open-code-review --skill open-code-review-delegate
```

```text
Tinjau perubahan lokal saya dengan open-code-review-delegate.
```

[GitHub PR](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md) · [FAQ](../faq/)

<details>
<summary>Salin secara manual (seluruh sistem)</summary>

Untuk memasang skill secara global, salin foldernya ke direktori skill Anda.

```bash
mkdir -p ~/.claude/skills
cp -R /path/to/open-code-review/skills/open-code-review ~/.claude/skills/
```

Skill ini kemudian tersedia untuk setiap proyek di perangkat tersebut.

</details>

### Google Antigravity

Kedua skill memerlukan Git 2.41 atau versi lebih baru serta CLI `ocr`.

```bash
agy plugin install https://github.com/alibaba/open-code-review
```

Untuk memasang dari checkout lokal, jalankan `bash .antigravity-plugin/install-local.sh` dari root repositori OCR (gunakan Git Bash di Windows). Skrip ini mengambil berkas plugin dari `HEAD` lalu memasangnya.

Jalankan `agy plugin list --json` untuk memeriksa apakah kedua skill sudah terpasang. Mulai `agy` di proyek yang ingin Anda tinjau. Jika perintah belum tersedia di sesi CLI yang sedang berjalan, jalankan `/skills reload`.

- `/open-code-review` menjalankan peninjauan dengan model yang dikonfigurasi di OCR.
- `/open-code-review-delegate` menggunakan model dari sesi Antigravity untuk meninjau perubahan dan melaporkan temuan. Dalam [Mode Delegasi](https://open-codereview.ai/docs/delegate), CLI `ocr` lokal memilih berkas dan menyediakan aturan peninjauan.

[Agen Pemrograman](../integrations/coding-agents/) · [Mode Delegasi](../integrations/delegate/)
