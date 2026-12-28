---
title: Claude Code
---

Pasang perintah bawaan agar OCR dapat menjalankan seluruh alur di dalam
[Claude Code](https://docs.anthropic.com/en/docs/claude-code), mulai dari meninjau
diff dan mengelompokkan temuan hingga menerapkan perbaikan yang layak secara otomatis.

## Pemasangan {#install}

Jalankan kedua perintah ini **di dalam Claude Code**.

```bash
/plugin marketplace add alibaba/open-code-review
/plugin install open-code-review@open-code-review
```

Langkah ini mendaftarkan slash command `/open-code-review:review`. Perintah ini
bisa terus diperbarui melalui `/plugin`.

## Jalankan tinjauan {#usage}

`/open-code-review:review` → [Konfigurasi Model](../configuration/)

`/open-code-review:delegate-review` → [Mode Delegasi](../integrations/delegate/)

```
/open-code-review:review
/open-code-review:review review this PR against main
/open-code-review:review focus on race conditions in commit abc123
```

<details>
<summary>Cara kerja perintah</summary>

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

</details>

<details>
<summary>Salin berkas perintah secara langsung</summary>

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

</details>

[FAQ](../faq/)
