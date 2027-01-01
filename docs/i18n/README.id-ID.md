<div align="center">
  <a href="https://open-codereview.ai">
    <img src="../../imgs/logo-core.svg" alt="OpenCodeReview logo" width="180" />
  </a>
  <h1>OpenCodeReview</h1>
</div>

<p align="center">
  <a href="https://trendshift.io/repositories/41087?utm_source=repository-badge&amp;utm_medium=badge&amp;utm_campaign=badge-repository-41087" target="_blank" rel="noopener noreferrer">
    <img src="https://trendshift.io/api/badge/repositories/41087" alt="alibaba%2Fopen-code-review | Trendshift" style="width: 280px; height: 60px;" width="280" height="60" />
  </a>
</p>
<p align="center">
  <a href="https://trendshift.io/repositories/41087" target="_blank">
    <img src="https://trendshift.io/api/badge/trendshift/repositories/41087/weekly" alt="alibaba%2Fopen-code-review | Trendshift" style="width: 280px; height: 60px;" width="280" height="60" />
  </a>
  <a href="https://trendshift.io/repositories/41087" target="_blank">
    <img src="https://trendshift.io/api/badge/trendshift/repositories/41087/monthly?language=Go" alt="alibaba%2Fopen-code-review | Trendshift" style="width: 280px; height: 60px;" width="280" height="60" />
  </a>
</p>
<p align="center">
  <a href="https://www.npmjs.com/package/@alibaba-group/open-code-review"><img alt="npm" src="https://img.shields.io/npm/v/@alibaba-group/open-code-review?style=flat-square" /></a>
  <a href="https://github.com/alibaba/open-code-review/actions/workflows/release.yml"><img alt="Build status" src="https://img.shields.io/github/actions/workflow/status/alibaba/open-code-review/release.yml?style=flat-square" /></a>
  <a href="https://app.codecov.io/gh/alibaba/open-code-review"><img alt="Go test coverage" src="https://img.shields.io/codecov/c/github/alibaba/open-code-review/main?style=flat-square" /></a>
  <a href="https://github.com/alibaba/open-code-review/blob/main/LICENSE"><img alt="License" src="https://img.shields.io/github/license/alibaba/open-code-review?style=flat-square" /></a>
  <a href="https://deepwiki.com/alibaba/open-code-review"><img alt="Ask DeepWiki" src="https://img.shields.io/badge/Ask-DeepWiki-blue?style=flat-square" /></a>
  <a href="https://www.bestpractices.dev/projects/13328"><img alt="OpenSSF Best Practices" src="https://img.shields.io/badge/OpenSSF-Gold-D4AF37?style=flat-square" /></a>
</p>
<p align="center">
  <a href="#supported-platforms"><img alt="Windows" src="https://img.shields.io/badge/Windows-supported-blue.svg" /></a>
  <a href="#supported-platforms"><img alt="macOS" src="https://img.shields.io/badge/macOS-supported-blue.svg" /></a>
  <a href="#supported-platforms"><img alt="Linux" src="https://img.shields.io/badge/Linux-supported-blue.svg" /></a>
  <a href="#supported-agents"><img alt="Claude Code" src="https://img.shields.io/badge/Claude_Code-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Codex" src="https://img.shields.io/badge/Codex-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Copilot CLI" src="https://img.shields.io/badge/Copilot_CLI-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Cursor" src="https://img.shields.io/badge/Cursor-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Kimi Code" src="https://img.shields.io/badge/Kimi_Code-supported-blueviolet.svg" /></a>
</p>
<p align="center">
  <a href="../../README.md">English</a> | <a href="README.zh-CN.md">简体中文</a> | <a href="README.ja-JP.md">日本語</a> | <a href="README.ko-KR.md">한국어</a> | <a href="README.ru-RU.md">Русский</a> | <a href="README.tr-TR.md">Türkçe</a> | <a href="README.fr-FR.md">Français</a> | <a href="README.vi-VN.md">Tiếng Việt</a> | Bahasa Indonesia | <a href="README.pt-BR.md">Português (Brasil)</a>
</p>

---

## Apa itu Open Code Review?

Open Code Review adalah alat baris perintah (CLI) untuk meninjau kode dengan bantuan AI. Alat ini awalnya merupakan asisten AI resmi untuk peninjauan kode di lingkungan internal Alibaba Group. Dalam dua tahun terakhir, alat ini telah membantu puluhan ribu pengembang dan menemukan jutaan cacat pada kode. Setelah melalui validasi menyeluruh dalam skala besar, kami mengembangkannya menjadi proyek sumber terbuka bagi komunitas. Cukup konfigurasikan endpoint model untuk memulai.

Open Code Review membaca diff Git, mengirim berkas yang berubah ke model bahasa besar (LLM) yang dapat dikonfigurasi melalui agen yang bisa menggunakan alat, lalu menghasilkan komentar peninjauan terstruktur yang merujuk ke baris kode secara tepat. Agen dapat membaca isi berkas secara utuh, menelusuri basis kode, dan memeriksa berkas lain yang berubah untuk memahami konteks. Dengan begitu, agen dapat meninjau kode secara mendalam hingga melampaui perubahan yang tampak di diff. Untuk mengaudit basis kode yang belum Anda kenal atau direktori tanpa perubahan yang berarti, gunakan `ocr scan` untuk meninjau berkas secara utuh.

Kunjungi [situs resmi](https://open-codereview.ai) untuk informasi selengkapnya.

![Fitur utama](../../imgs/highlights-id.png)

## Benchmark

> Kami terus menyempurnakan Open Code Review berdasarkan kinerjanya pada data evaluasi dan tugas peninjauan kode nyata dari puluhan ribu pengembang di Alibaba. Kami menyeimbangkan kualitas tinjauan, penggunaan token, dan waktu peninjauan agar alat ini praktis digunakan sehari-hari dalam skala besar.

Kami menggunakan [AACR-Bench](https://open-codereview.ai/benchmark) untuk mengevaluasi kualitas peninjauan kode pada pull request nyata dari proyek sumber terbuka dalam berbagai bahasa pemrograman. Set data ini menggabungkan komentar tinjauan yang ditulis oleh pengembang dan yang dihasilkan oleh beberapa model AI. Komentar dari kedua sumber tersebut dibersihkan, dan para insinyur senior melakukan validasi silang terhadap anotasi cacat kode.

Untuk AACR-Bench v2.1, kami menggunakan **Claude Sonnet 5.5** sebagai model penilai dengan prompt dan parameter bawaan AACR-Bench. Lihat [papan peringkat](https://open-codereview.ai/benchmark) untuk rincian evaluasi setiap versi.

<a href="https://huggingface.co/datasets/Alibaba-Aone/aacr-bench"><img src="https://huggingface.co/favicon.ico" alt="Hugging Face" width="20" height="20" /> Jelajahi set data AACR-Bench di Hugging Face</a>.

| Metrik | Yang diukur | Mengapa penting |
|--------|-----------------|----------------|
| **F1** | Rata-rata harmonik presisi dan recall | Metrik tunggal terbaik untuk menilai mutu peninjauan secara keseluruhan |
| **Presisi (Precision)** | Proporsi laporan yang benar-benar menunjukkan cacat | Semakin tinggi presisi, semakin sedikit laporan keliru yang harus diperiksa |
| **Recall** | Proporsi cacat nyata yang berhasil ditemukan | Semakin tinggi recall, semakin sedikit cacat yang luput dari peninjauan |
| **Waktu rata-rata (Avg Time)** | Waktu yang benar-benar berlalu untuk setiap peninjauan | Memengaruhi latensi pipeline CI |
| **Rata-rata token (Avg Token)** | Jumlah total token yang digunakan dalam setiap peninjauan | Berdampak langsung pada biaya API |

![Benchmark](../../imgs/benchmark-en.png)

## Mengapa Open Code Review?

### Kendala agen serbaguna

Jika Anda pernah meninjau kode dengan agen serbaguna seperti Claude Code yang menggunakan skill, Anda mungkin pernah mengalami kendala berikut.

- **Cakupan tidak lengkap** — Saat menangani banyak perubahan, agen cenderung mengambil jalan pintas dengan meninjau sebagian berkas dan melewatkan sisanya.
- **Lokasi temuan meleset** — Nomor baris atau rujukan berkas dalam laporan sering kali meleset dari lokasi masalah yang sebenarnya.
- **Mutu tidak konsisten** — Skill yang mengandalkan bahasa alami sulit di-debug, dan sedikit perubahan pada prompt dapat membuat mutu peninjauan sangat bervariasi.

Akar masalahnya adalah bahwa arsitektur yang sepenuhnya mengandalkan bahasa alami tidak menetapkan batasan yang tegas pada proses peninjauan.

### Desain inti yang memadukan rekayasa deterministik dan agen

Open Code Review menggabungkan rekayasa deterministik dengan agen. Masing-masing menangani bagian yang paling sesuai dengan kemampuannya.

**Rekayasa deterministik — batasan tegas**

Untuk langkah peninjauan yang *harus selalu berjalan dengan benar*, ketepatan dijamin oleh logika program sehingga tidak bergantung pada model bahasa.

- **Pemilihan berkas yang tepat** — Menentukan secara tepat berkas yang perlu ditinjau dan berkas yang perlu disaring keluar, sehingga perubahan penting tidak terlewat.
- **Pengelompokan berkas yang relevan** — Menggabungkan berkas yang saling berkaitan ke dalam satu unit peninjauan. Misalnya, `message_en.properties` dan `message_zh.properties` dikelompokkan bersama. Setiap kelompok ditangani oleh subagen dengan konteks tersendiri. Strategi membagi pekerjaan ini menjaga kestabilan saat menangani perubahan berskala sangat besar dan memungkinkan peninjauan berjalan secara bersamaan.
- **Pencocokan aturan secara terperinci** — Mencocokkan aturan peninjauan dengan karakteristik setiap berkas agar model tetap fokus dan informasi yang tidak relevan tersaring sejak awal. Pencocokan dengan mesin templat lebih stabil dan mudah diprediksi dibandingkan panduan aturan yang sepenuhnya disampaikan dalam bahasa alami.
- **Modul eksternal untuk penentuan lokasi dan evaluasi ulang komentar** — Modul terpisah yang menentukan lokasi komentar dan mengevaluasi ulang isinya secara sistematis meningkatkan ketepatan lokasi dan isi umpan balik AI.

**Agen — pengambilan keputusan dinamis**

Agen unggul dalam mengambil keputusan dan mencari konteks sesuai kebutuhan.

- **Prompt yang disesuaikan dengan skenario** — Templat prompt dioptimalkan secara menyeluruh untuk peninjauan kode agar lebih efektif sekaligus menghemat token.
- **Kumpulan alat yang disesuaikan dengan skenario** — Kumpulan alat ini disusun berdasarkan analisis mendalam atas rekam jejak pemanggilan alat dalam data produksi berskala besar. Analisisnya mencakup distribusi frekuensi pemanggilan, tingkat pengulangan untuk setiap alat, dan dampak alat baru terhadap keseluruhan rantai pemanggilan. Hasilnya adalah kumpulan alat khusus peninjauan kode yang lebih stabil dan mudah diprediksi dibandingkan kumpulan alat agen serbaguna.

## Cara menggunakan

<a id="supported-platforms"></a>

### Prasyarat

- **Sistem operasi** — Windows, macOS, atau Linux.
- **Git >= 2.41** — Open Code Review mengandalkan Git untuk membuat diff, mencari kode, dan menjalankan operasi pada repositori.

<a id="supported-agents"></a>

### Agent Skills

Gunakan skill di Claude Code, Codex, Copilot CLI, Cursor, Google Antigravity, Kimi Code, atau agen lain yang mendukung Agent Skills dan dapat menjalankan perintah lokal. Kedua mode memerlukan **Git >= 2.41** dan **CLI `ocr`**. Penyedia model untuk OCR hanya diperlukan dalam mode native.

#### 1. Pasang skill

Jalankan perintah berikut di proyek yang ingin Anda tinjau, lalu pilih skill yang diperlukan dan agen yang Anda gunakan ketika diminta.

```bash
npx skills add alibaba/open-code-review
```

Jika `ocr` belum terpasang, skill akan memandu agen Anda untuk memasangnya sesuai izin yang berlaku di lingkungan Anda. Anda juga dapat memasangnya terlebih dahulu dengan `npm install -g @alibaba-group/open-code-review`. Untuk pemasangan melalui plugin atau secara manual, lihat [panduan penyiapan untuk tiap agen](../../plugins/open-code-review/README.md), atau salin folder yang diperlukan dari [`skills/`](../../skills/) ke direktori skill agen Anda.

#### 2. Pilih mode peninjauan

| | Mode native | Mode delegasi |
|---|---|---|
| Skill | [`open-code-review`](../../skills/open-code-review/SKILL.md) | [`open-code-review-delegate`](../../skills/open-code-review-delegate/SKILL.md) |
| Siapa yang meninjau? | Agen peninjau khusus dan pipeline OCR | Agen pemrograman yang sudah Anda gunakan, dengan mengikuti pipeline dan aturan peninjauan OCR |
| Model dan autentikasi | Konfigurasi penyedia milik OCR | Model dan autentikasi yang sudah digunakan agen induk |
| Kapan sebaiknya dipilih? | Anda memiliki endpoint model untuk OCR dan ingin menggunakan pipeline peninjauannya secara lengkap | Anda tidak memiliki kunci API terpisah atau ingin menggunakan langganan atau konfigurasi agen yang sudah ada |

**Tidak punya kunci terpisah? Mulailah dengan mode delegasi.** Anda dapat melewati penyiapan penyedia OCR. Autentikasi, batas penggunaan, dan biaya agen induk tetap berlaku. Langganan agen induk tidak otomatis memberi Anda kredensial API untuk mode native. Dalam mode delegasi, CLI dan skill OCR menyediakan pipeline beserta aturan peninjauannya, termasuk pemilihan berkas, penentuan aturan yang berlaku, persyaratan cakupan, dan pelaporan terstruktur. Agen induk menganalisis kode, menentukan lokasi temuan, dan menyusun laporan dalam alur kerja tersebut tanpa menjalankan seluruh pipeline native OCR.

Untuk mode native, cukup konfigurasikan penyedia sekali dengan `ocr config provider` dan `ocr config model`. Autentikasi bergantung pada penyedia. Lihat [Konfigurasi](https://open-codereview.ai/docs/configuration).

### CLI

#### Pemasangan

```bash
npm install -g @alibaba-group/open-code-review
```

Setelah pemasangan, perintah `ocr` tersedia secara global.

Untuk metode pemasangan lain (skrip pemasangan, berkas biner dari GitHub Releases, atau pemasangan dari kode sumber), lihat [Pemasangan](https://open-codereview.ai/docs/installation).

#### Mulai cepat

**1. Konfigurasikan LLM**

Sebelum meninjau kode, Anda perlu mengonfigurasi LLM, kecuali jika menggunakan [mode delegasi](https://open-codereview.ai/docs/delegate).

- **OCR memanggil model** — `ocr review`, perintah `/open-code-review:review`, dan skill `open-code-review` menggunakan konfigurasi penyedia OCR sendiri. Kredensial langganan Claude Code Team/Pro Anda tidak digunakan. Persyaratan autentikasi bergantung pada penyedia. Lihat [Konfigurasi](https://open-codereview.ai/docs/configuration).
- **Agen induk memanggil model** — Perintah `/open-code-review:delegate-review` dan skill `open-code-review-delegate` menggunakan model dan autentikasi yang telah dikonfigurasi di agen induk. OCR tidak memerlukan konfigurasi LLM atau kredensial terpisah. Lihat [langkah pemasangan untuk Claude Code](../../plugins/open-code-review/README.md#claude-code).

```bash
ocr config provider          # Select a built-in provider or add a custom one
ocr config model             # Pick a model for the active provider
```

![Penyedia model](../../imgs/providers.jpg)

Antarmuka interaktif memandu Anda memilih penyedia, memasukkan kunci API, dan mengonfigurasi model. Setelah itu, antarmuka menguji koneksi secara otomatis.

Untuk penyiapan CLI, variabel lingkungan, penyedia khusus, dan konfigurasi lanjutan lainnya, lihat [Konfigurasi](https://open-codereview.ai/docs/configuration).

**2. Tinjau kode**

```bash
cd your-project

# Workspace mode — review all staged, unstaged, and untracked changes
ocr review

# Current branch — review changes since it diverged from main (--to defaults to HEAD)
ocr review --from main

# Branch range — reviews feature-branch's changes since it diverged from main (merge-base mode)
ocr review --from main --to feature-branch

# Single commit
ocr review --commit abc123

# Resume an interrupted range or commit review
ocr session list
ocr review --from main --to feature-branch --resume <session-id>

# Full-file scan — review whole files instead of a diff (no git history needed)
ocr scan                          # scan the entire repository
ocr scan --path internal/agent    # scan a directory or specific files
ocr scan --resume <session-id>   # resume an interrupted full-file scan

# Save results to a file (recommended for AI host agents)
ocr review --format json --output result.json

# Delegation mode — let your AI coding agent perform the review itself
# OCR handles file selection and rule resolution; no LLM configuration needed
ocr delegate preview
ocr delegate rule src/main.go src/handler.go
```

`ocr session list` menyimpan sesi yang telah selesai dalam cache. Tidak semua perubahan otomatis membatalkan cache. Jika Anda hanya mengedit bagian tengah berkas log yang besar tanpa mengubah identitas berkas, ukuran, stempel waktu, serta sampel isi di awal dan akhir berkas, daftar mungkin menampilkan ringkasan yang sudah usang. Hapus `.ocr-list-v1.cache` dari direktori sesi repositori agar cache dibuat ulang saat Anda menampilkan daftar berikutnya.

## Dokumentasi

Dokumentasi lengkap tersedia di **[open-codereview.ai/docs](https://open-codereview.ai/docs)**.

- [Panduan mulai cepat](https://open-codereview.ai/docs/quickstart) — pasang OCR dan jalankan peninjauan pertama Anda
- [Pemasangan](https://open-codereview.ai/docs/installation) — semua platform dan pengelola paket
- [Referensi CLI](https://open-codereview.ai/docs/cli-reference) — semua perintah dan opsi
- [Aturan peninjauan](https://open-codereview.ai/docs/review-rules) — sesuaikan aturan peninjauan dengan memfilter dan menetapkan jalur berkas sasaran
- [Konfigurasi](https://open-codereview.ai/docs/configuration) — kunci konfigurasi dan variabel lingkungan
- [Server MCP](https://open-codereview.ai/docs/mcp) — perluas kemampuan agen peninjau dengan alat eksternal
- Integrasi agen pemrograman — pilih platform yang Anda gunakan
  - [Claude Code](../../plugins/open-code-review/README.md#claude-code) — pasang plugin dengan perintah peninjauan berawalan garis miring
  - [Codex](../../plugins/open-code-review/README.md#codex) — pasang plugin dengan skill peninjauan yang dapat dipanggil
  - [Copilot CLI](../../plugins/open-code-review/README.md#copilot-cli) — pasang plugin dengan skill peninjauan native dan delegasi
  - [Cursor](../../plugins/open-code-review/README.md#cursor) — pasang plugin dengan skill peninjauan portabel
  - [Google Antigravity](../../plugins/open-code-review/README.md#google-antigravity) — pasang plugin dengan skill peninjauan native dan delegasi
  - [Kimi Code](../../plugins/open-code-review/README.md#kimi-code) — pasang plugin dengan perintah peninjauan berawalan garis miring dan skill
  - [MiniMax Code](../../plugins/open-code-review/README.md#minimax-code) — pasang skill peninjauan ke MiniMax Code
  - [OpenCode](../../plugins/open-code-review/opencode/README.md) — pasang alat peninjauan native dan perintah berawalan garis miring
  - [QCA Forward](../../plugins/open-code-review/qca/README.md) — jalankan mode delegasi menggunakan model dari agen induk QCA dan templat siap terbit
  - [Agen yang mendukung skill](https://open-codereview.ai/docs/agent-skill) — pasang skill agen portabel
- Mode peninjauan — setelah integrasi, pilih LLM yang akan menjalankan peninjauan
  - [Bawaan (dikelola OCR)](https://open-codereview.ai/docs/configuration) — OCR menjalankan peninjauan dengan LLM yang telah dikonfigurasi di OCR
  - [Mode delegasi](https://open-codereview.ai/docs/delegate) — agen pemrograman menjalankan peninjauan dengan LLM-nya sendiri tanpa memerlukan kunci API OCR
- [Integrasi CI/CD](https://open-codereview.ai/docs/cicd) — integrasi GitHub Actions, GitLab CI, GitFlic CI, Gerrit, dan Azure Pipelines
- [Penampil sesi](https://open-codereview.ai/docs/viewer) — telusuri dan putar ulang sesi peninjauan di browser, tandai komentar sebagai sudah diperbaiki atau diabaikan, lalu sembunyikan komentar tersebut sambil menindaklanjuti temuan
- [Telemetri](https://open-codereview.ai/docs/telemetry) — integrasi OpenTelemetry untuk observabilitas
- [Pertanyaan umum](https://open-codereview.ai/docs/faq) — pertanyaan yang sering diajukan dan pemecahan masalah

## Kontribusi

Proyek ini hadir berkat semua orang yang telah berkontribusi. Lihat [panduan kontribusi](CONTRIBUTING.id-ID.md) untuk mengetahui cara menyiapkan lingkungan pengembangan, membaca pedoman penulisan kode, dan mengirim pull request.

<a href="https://github.com/alibaba/open-code-review/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=alibaba/open-code-review" />
</a>

## Lisensi

[Apache-2.0](../../LICENSE) — Hak cipta 2026 Alibaba
