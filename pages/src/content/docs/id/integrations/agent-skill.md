---
title: Agent Skill
sidebar:
  order: 1
---

Daftarkan OCR sebagai skill yang bisa dipanggil. Kerangka kerja agen dapat menjalankannya dengan flag dan alur verifikasi temuan yang sesuai, sehingga Anda tidak perlu menyusun ulang langkah-langkah itu di sisi pemanggil.

## Isi repositori {#what-ships-in-the-repo}

Repositori ini menyediakan manifes skill di
[`skills/open-code-review/SKILL.md`](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md).
Manifes ini menjelaskan cara memanggil OCR, memverifikasi temuannya, melaporkan ketidakpastian, dan menerapkan perbaikan jika diminta. Direktori skill juga berisi skrip bantu peninjauan PR GitHub. Pasang seluruh direktori, termasuk SKILL.md.

## Pemasangan {#install}

### Opsi 1 — `npx skills add` (disarankan) {#option-1-npx-skills-add-recommended}

Jalankan dari dalam proyek yang akan menggunakan skill ini.

```bash
npx skills add alibaba/open-code-review --skill open-code-review
```

Perintah ini memasang direktori skill dari
[registri skill](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md)
ke proyek. Agen pengodean yang mengikuti konvensi skill akan memuatnya saat dijalankan kembali. Jalankan ulang perintah tersebut untuk memperbarui skill ke versi terbaru.

> **Prasyarat:** Mode native memerlukan penyedia model yang sudah dikonfigurasi di OCR lokal. Jangan tempel kredensial ke percakapan. Jika `ocr` belum tersedia, petunjuk pemecahan masalah pada skill menjelaskan cara memasangnya dengan `npm install -g @alibaba-group/open-code-review`. Python 3 dan `gh` yang sudah diautentikasi hanya diperlukan untuk mode PR GitHub. Lihat [Konfigurasi](../../configuration/).

### Opsi 2 — Salin secara manual (seluruh sistem) {#option-2-manual-copy-system-wide}

Untuk memasang skill secara global, salin foldernya ke direktori skill Anda.

```bash
mkdir -p ~/.claude/skills
cp -R /path/to/open-code-review/skills/open-code-review ~/.claude/skills/
```

Skill ini kemudian tersedia untuk setiap proyek di perangkat tersebut.

### Google Antigravity {#google-antigravity}

Kedua skill memerlukan Git 2.41 atau versi lebih baru serta CLI `ocr`.

```bash
agy plugin install https://github.com/alibaba/open-code-review
```

Untuk memasang dari checkout lokal, jalankan `bash .antigravity-plugin/install-local.sh` dari root repositori OCR (gunakan Git Bash di Windows). Skrip ini mengambil berkas plugin dari `HEAD` lalu memasangnya.

Jalankan `agy plugin list --json` untuk memeriksa apakah kedua skill sudah terpasang. Mulai `agy` di proyek yang ingin Anda tinjau. Jika perintah belum tersedia di sesi CLI yang sedang berjalan, jalankan `/skills reload`.

- `/open-code-review` menjalankan peninjauan dengan model yang dikonfigurasi di OCR.
- `/open-code-review-delegate` menggunakan model dari sesi Antigravity untuk meninjau perubahan dan melaporkan temuan. Dalam [Mode Delegasi](https://open-codereview.ai/docs/delegate), CLI `ocr` lokal memilih berkas dan menyediakan aturan peninjauan.

## Cara kerja skill {#what-the-skill-does}

SKILL.md adalah prompt. Saat agen pemanggil memuatnya, agen itu sendiri menjalankan langkah-langkah yang tercantum. Satu permintaan `/open-code-review` (atau perintah yang setara) berjalan sebagai berikut.

1. **Ambil konteks bisnis.** Periksa sasaran peninjauan (commit, branch, atau salinan kerja) dan rangkum konteksnya dalam teks singkat untuk `--background`.
2. **Jalankan peninjauan yang diminta.** Untuk peninjauan lokal baru, skill secara default menjalankan
   `ocr review --audience agent --analysis --format json --background "…"`.
   Peninjauan ruang kerja tidak memerlukan flag revisi. Review dan Analysis menggunakan snapshot yang sama, yang diambil saat mulai berjalan.
   Untuk satu commit atau rentang, tambahkan `--commit` atau `--from`/`--to`. Gunakan format keluaran yang diminta.
   Dalam alur normal, skill langsung berjalan tanpa memeriksa pemasangan atau konektivitas terlebih dahulu.
   Lewati Analysis untuk pratinjau, pelanjutan sesi, SARIF, atau jika pengguna secara eksplisit memintanya. Cari penyebab kegagalan sebelum mencoba lagi.
   Jika pengguna memberikan nomor atau URL PR GitHub, gunakan skrip bantu `python3 "$SKILL_DIR/scripts/review_pr.py" <id-or-url>` yang sudah terpasang. Jika yang diberikan berupa nomor, repositori default `gh` pada checkout akan digunakan. Repositori tersebut bisa merupakan upstream dari fork. Laporkan URL PR, revisi, apakah revisi masih mutakhir, dan path artefak.
3. **Verifikasi dan laporkan.** Cocokkan setiap temuan, termasuk yang tingkat keparahannya rendah, dengan kode yang ditinjau. Laporkan dalam kelompok **Reproduced** (tereproduksi) dan **Uncertain** (belum pasti), dengan mempertahankan tingkat keparahan dan urutan OCR di setiap kelompok. Abaikan temuan hanya jika ada bukti konkret yang menyanggahnya. Ketidakpastian saja tidak cukup untuk membuang temuan. Pertahankan hasil mentah tanpa perubahan dan laporkan cakupan serta bagian yang belum tercakup oleh Review. Jika Review dan Analysis dijalankan bersama, tampilkan Markdown Analysis secara terpisah dan bedakan status eksekusi dari penilaian model atas kelengkapannya.
4. **Perbaiki jika diminta.** Terapkan perbaikan yang sudah diverifikasi dan aman hanya jika pengguna meminta perubahan, dengan memprioritaskan temuan kritis, tinggi, dan sedang. Permintaan peninjauan saja tidak memberi izin untuk mengubah kode. Dalam mode PR, simpan snapshot sampai pengguna secara eksplisit menyetujui pembersihan. Laporan tetap tersedia.

Prompt lengkap, termasuk ketentuan verifikasi, pelaporan, pembatasan mode PR, dan hal-hal yang perlu diperhatikan, tersedia di
[`skills/open-code-review/SKILL.md`](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md).
Anda dapat mengedit salinan lokalnya untuk memperketat ketentuan tersebut, misalnya agar skill selalu meminta izin sebelum memperbaiki kode.

## Anthropic Agent SDK {#anthropic-agent-sdk}

Arahkan inisialisasi SDK ke path skill yang sudah terpasang.

```python
from anthropic_agent_sdk import Agent

agent = Agent(
    skill_paths=["/path/to/open-code-review/skills/open-code-review"],
)

agent.run("Review my staged changes — focus on race conditions.")
```

SDK memuat prompt SKILL.md dan agen menjalankan alur kerja dalam
[Cara kerja skill](#what-the-skill-does), termasuk menelusuri penyebab kegagalan pemanggilan dan meminta pengguna mengonfigurasi kredensial secara lokal jika diperlukan.

## Kerangka kerja agen lain {#other-agent-frameworks}

Kerangka kerja apa pun yang menyediakan cara untuk mendaftarkan skill eksternal dapat membaca SKILL.md, yang berupa Markdown dengan frontmatter. Jika kerangka kerja membutuhkan skema lain, isi Markdown tetap dapat digunakan sebagai template prompt.

## Lihat juga {#see-also}

- [Perintah (Plugin Claude Code)](../claude-code/) — versi perintah garis miring dari skill yang sama.
