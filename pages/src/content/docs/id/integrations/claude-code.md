---
title: Perintah (Plugin Claude Code)
sidebar:
  order: 2
---

Pasang perintah bawaan agar OCR dapat menjalankan seluruh alur di dalam
[Claude Code](https://docs.anthropic.com/en/docs/claude-code), mulai dari meninjau
diff dan mengelompokkan temuan hingga menerapkan perbaikan yang layak secara otomatis.

## Isi repositori {#what-ships-in-the-repo}

Repositori menyediakan plugin Claude Code di
[`plugins/open-code-review/claude-code/`](https://github.com/alibaba/open-code-review/tree/main/plugins/open-code-review/claude-code).
Prompt perintahnya tersimpan di
[`plugins/open-code-review/claude-code/commands/review.md`](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/claude-code/commands/review.md)
dan menjadi acuan untuk alur kerja di bawah ini.

## Pemasangan {#install}

### Opsi 1. Marketplace plugin (disarankan) {#option-1-plugin-marketplace-recommended}

Jalankan kedua perintah ini **di dalam Claude Code**.

```bash
/plugin marketplace add alibaba/open-code-review
/plugin install open-code-review@open-code-review
```

Langkah ini mendaftarkan slash command `/open-code-review:review`. Perintah ini
bisa terus diperbarui melalui `/plugin`.

### Opsi 2. Salin berkas perintah secara langsung {#option-2-copy-the-command-file-directly}

Jika ingin melewati marketplace plugin, letakkan berkas perintah langsung di
`.claude/commands/`. Perintah akan terdaftar sebagai `/open-code-review`
(tanpa akhiran `:review`).

**Tingkat proyek** (sertakan dalam commit repositori agar dapat digunakan bersama oleh tim).

```bash
mkdir -p .claude/commands
curl -o .claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

**Tingkat pengguna** (tersedia untuk setiap proyek di perangkat ini).

```bash
mkdir -p ~/.claude/commands
curl -o ~/.claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

### Agen lain yang mendukung perintah {#other-agents-with-command-support}

Berkas perintah ini berupa Markdown biasa dengan satu kolom frontmatter,
sehingga dapat dipakai di luar Claude Code. Jika agen Anda mendukung konvensi
**perintah** serupa (memuat prompt Markdown dari sebuah direktori sebagai
perintah yang dapat dipanggil), pasang dengan cara penyalinan di atas.
Letakkan `open-code-review.md` di direktori tempat agen membaca perintah,
lalu panggil sesuai cara kerja agen tersebut. Isi prompt tidak bergantung
pada agen tertentu. Prompt hanya mengarahkan model untuk memilih flag `ocr`
dan memilah keluarannya.

> **Tips** Jika ingin memakai model tanpa mengonfigurasi LLM sendiri, gunakan
> [Mode Delegasi](../delegate/). Agen host (Claude Code) menyediakan model
> sehingga tidak perlu menyiapkan LLM secara terpisah.

## Penggunaan {#use}

Di Claude Code, panggil perintah berdasarkan namanya. Gunakan
`/open-code-review:review` jika memasang lewat marketplace plugin, atau
`/open-code-review` jika menyalin berkas secara langsung.

```
/open-code-review:review
/open-code-review:review review this PR against main
/open-code-review:review focus on race conditions in commit abc123
```

Prompt menafsirkan permintaan Anda dan memilih flag `ocr review` yang tepat.
Tanpa argumen, OCR memakai mode ruang kerja (perubahan staged, unstaged, dan
untracked). Jika commit disebutkan, OCR memakai `--commit`. Jika rentang
branch disebutkan, OCR memakai `--from` dan `--to`.
Anda juga bisa meneruskan flag OCR secara langsung, misalnya
`/open-code-review:review --commit abc123` atau `--from main --to feature`.

## Cara kerja perintah {#what-the-command-does}

Prompt perintah menjalankan tiga langkah.

1. **Jalankan peninjauan.** Panggil `ocr review --audience agent` dengan
   flag yang ditentukan dari permintaan Anda. Jika Anda memberikan konteks
   kebutuhan, `--background` juga dapat disertakan. Keluaran ditangkap dengan
   batas waktu 5 menit.
2. **Saring dan evaluasi.** Kelompokkan setiap komentar sebagai **High**,
   **Medium**, atau **Low**. Komentar yang kurang meyakinkan, seperti dugaan
   positif palsu, masalah sepele, atau temuan yang kurang konteks, dibuang
   tanpa pemberitahuan. Komentar lainnya ditampilkan.
3. **Perbaiki.** Terapkan secara otomatis perbaikan untuk temuan High/Medium
   yang layak ditindaklanjuti. Berbeda dengan [Agent Skill](../agent-skill/),
   perintah ini **secara default menerapkan perbaikan otomatis**. Gunakan
   perintah ini untuk alur kerja yang mencakup peninjauan dan perbaikan kode.

Agar perintah meminta persetujuan sebelum menyentuh kode atau memakai kriteria
pemilahan yang lebih ketat, sunting salinan lokal prompt. Claude Code membaca
ulang perintah setiap kali dipanggil, sehingga Anda tidak perlu memulai ulang.

## Lihat juga {#see-also}

- [Agent Skill](../agent-skill/) — Padanan di tingkat SDK yang memakai CLI yang
  sama, dengan perilaku default yang meminta persetujuan sebelum memperbaiki kode.
