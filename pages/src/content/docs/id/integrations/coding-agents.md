---
title: Agen Pemrograman
---

Open Code Review (OCR) terintegrasi dengan agen pemrograman melalui plugin khusus platform dan Agent Skills yang dapat digunakan lintas platform.

Pilih platform, lalu model yang akan meninjau kode. Kedua mode memakai Git 2.41+ dan CLI `ocr`.

## Pilih agen Anda {#choose-your-agent}

| Agen | Integrasi | Penyiapan |
| --- | --- | --- |
| Claude Code | Perintah garis miring | [Panduan Claude Code](../claude-code/) |
| GitHub Copilot CLI | Agent Skills | [Panduan Copilot CLI](../copilot-cli/) |
| Codex | Agent Skills | [Penyiapan Codex](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#codex) |
| Cursor | Agent Skills | [Penyiapan Cursor](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#cursor) |
| Google Antigravity | Agent Skills | [Penyiapan Antigravity](../agent-skill/#google-antigravity) |
| Kimi Code | Perintah garis miring dan Agent Skills | [Penyiapan Kimi Code](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#kimi-code) |
| MiniMax Code | Agent Skills | [Penyiapan MiniMax Code](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#minimax-code) |
| OpenCode | Alat native | [Panduan OpenCode](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/opencode/README.md) |
| QCA Forward | Agent Skill dan template Forward | [Panduan QCA Forward](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/qca/README.md) |

## Pilih mode peninjauan {#choose-a-review-mode}

- **Peninjauan yang dikelola OCR.** OCR menjalankan peninjauan menggunakan [LLM yang dikonfigurasi](../../configuration/).
- **Peninjauan terdelegasi.** Agen host meninjau dengan modelnya sendiri. OCR memilih berkas dan menyediakan aturan peninjauan. Lihat [Mode Delegasi](../delegate/).

QCA Forward menggunakan peninjauan terdelegasi. Semua integrasi lain dalam tabel mendukung kedua mode.

## Agen pengodean lainnya {#other-coding-agents}

Untuk mengintegrasikan agen pemrograman di platform lain, ikuti [panduan Agent Skill](../agent-skill/) jika agen Anda dapat memuat Agent Skills dan menjalankan perintah lokal.
