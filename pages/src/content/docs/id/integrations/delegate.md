---
title: Mode Delegasi
sidebar:
  order: 5
---

OCR menangani proses rekayasa deterministik (pemilihan berkas dan penentuan aturan), sementara agen host meninjau kode menggunakan kemampuan LLM-nya sendiri. OCR dapat berjalan tanpa endpoint LLM dalam mode ini.

## Kapan menggunakan Mode Delegasi {#when-to-use-delegation-mode}

Mode Delegasi dirancang untuk agen pemrograman AI berbasis langganan, misalnya Claude Code, Codex, Cursor, Open Code, dan Qoder, yang sudah menyertakan langganan LLM. Anda dapat memakai kuota yang tersedia pada agen host untuk meninjau kode tanpa perlu mengonfigurasi endpoint model terpisah di OCR.

Gunakan Mode Delegasi jika:

1. Agen pengodean AI Anda menggunakan paket langganan dan Anda ingin memakai kuotanya untuk meninjau kode. Tidak perlu kunci API tambahan atau konfigurasi model.
2. Anda ingin OCR hanya menangani proses teknis, seperti menyaring berkas, menentukan aturan, dan menerapkan pengecualian. Semua penalaran LLM dikerjakan oleh agen host.
3. Anda sedang membuat pipeline agen kustom yang membutuhkan masukan terstruktur berupa daftar berkas dan aturan untuk tahap peninjauannya sendiri.

## Prasyarat {#prerequisites}

CLI `ocr` harus sudah terpasang.

```bash
which ocr || npm install -g @alibaba-group/open-code-review
```

Konfigurasi LLM (`ocr config set …` atau variabel lingkungan) tidak diperlukan karena OCR tidak memanggil LLM dalam Mode Delegasi.

## Pasang skill atau perintah {#install-the-skill-command}

### Claude Code — Perintah {#claude-code-command}

```bash
mkdir -p .claude/commands
curl -o .claude/commands/delegate-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/delegate-review.md
```

### Agen apa pun — Skill {#any-agent-skill}

```bash
npx skills add alibaba/open-code-review --skill open-code-review-delegate
```

Anda juga bisa menyalin manifes secara manual.

```bash
cp -R /path/to/open-code-review/skills/open-code-review-delegate ~/.claude/skills/
```

## Alur kerja {#workflow}

### Langkah 1 — Pratinjau untuk menentukan bahan peninjauan {#step-1-preview-determine-what-to-review}

```bash
ocr delegate preview [--from <ref> [--to <ref>]] [--commit <hash>] [--exclude <patterns>]
```

Keluaran:

- **Mode** — ruang kerja, rentang, atau commit
- **Metadata referensi** — from, to, commit, merge\_base
- **Daftar berkas yang dapat ditinjau** — path, status, jumlah baris yang ditambahkan atau dihapus
- **Berkas yang dikecualikan** — beserta alasannya

Contoh penggunaan:

| Skenario | Perintah |
|----------|---------|
| Perubahan di ruang kerja | `ocr delegate preview` |
| Perbandingan antarbranch | `ocr delegate preview --from main --to feature` |
| Branch saat ini dibandingkan dengan main | `ocr delegate preview --from main` |
| Satu commit | `ocr delegate preview -c abc123` |

### Langkah 2 — Ambil aturan untuk setiap berkas {#step-2-get-rules-for-files}

```bash
ocr delegate rule [--from <ref> [--to <ref>]] [--commit <hash>] <path1> <path2> ...
```

Teruskan path berkas yang dapat ditinjau dari langkah 1. Keluaran dikelompokkan berdasarkan isi aturan. Berkas dengan aturan yang sama dimasukkan ke satu kelompok agar aturan tidak perlu diulang.

### Langkah 3 — Ambil diff {#step-3-get-diffs}

Pilih perintah diff berdasarkan mode dan referensi dari langkah 1. Gunakan `git --no-pager` pada setiap pemanggilan Git selama peninjauan.

Perintah diff menonaktifkan program diff eksternal, konversi teks, dan pewarnaan agar menghasilkan patch dalam teks biasa.

**Mode rentang** (tersedia merge\_base):
```bash
git --no-pager --literal-pathspecs diff --no-ext-diff --no-textconv --no-color --find-renames --end-of-options <merge_base>..<to> -- "<path>"
```

**Mode commit**:
```bash
git --no-pager --literal-pathspecs show --no-ext-diff --no-textconv --no-color --find-renames --diff-merges=first-parent --end-of-options <commit> -- "<path>"
```

**Mode ruang kerja**:
```bash
git --no-pager --literal-pathspecs diff --no-ext-diff --no-textconv --no-color --find-renames --end-of-options <base> -- "<path>"        # tracked files
git --no-pager --literal-pathspecs ls-files -z --others --exclude-standard -- "<path>"
cat -- "<path>"                     # new untracked files
```

Gunakan `HEAD` sebagai `<base>`, atau hash dari `git --no-pager hash-object -t tree --stdin` dengan masukan kosong pada branch tanpa commit. Gunakan daftar file yang belum dilacak untuk membedakannya dari file baru yang sudah di-stage.

Untuk membaca konteks:

```bash
git --no-pager --literal-pathspecs log --no-color --oneline -- "<path>"
git --no-pager --literal-pathspecs blame --no-textconv -- "<path>"
git --no-pager show --no-ext-diff --no-textconv --no-color --end-of-options "<ref>:<path>"
```

Untuk diff yang besar, tambahkan `--output="<absolute-diff-file>"` ke perintah untuk mode yang dipilih. Tentukan path absolut yang unik di luar repositori dan buat direktori induknya. Gunakan path yang sama saat memanggil alat pembaca berkas.

```bash
git --no-pager --literal-pathspecs diff --no-ext-diff --no-textconv --no-color --find-renames --output="<absolute-diff-file>" --end-of-options <merge_base>..<to> -- "<path>"
```

Setelah Git keluar dengan kode 0, baca dan tinjau seluruh berkas bagian demi bagian, lalu hapus berkas itu. Jika Git gagal atau mencapai batas waktu, coba lagi atau catat `skipped` beserta pesannya. Jika keluaran kosong di luar dugaan, periksa dengan pratinjau baru.

### Langkah 4 — Tinjau tiap berkas {#step-4-review-each-file}

Untuk setiap berkas yang dapat ditinjau:

1. Ambil diff-nya (langkah 3).
2. Gunakan kelompok aturan yang sesuai (langkah 2) sebagai daftar pemeriksaan.
3. Tinjau secara menyeluruh dan telusuri konteks bila diperlukan.

Catat setiap pasangan `(path, status)` dari pratinjau sebagai `reviewed` atau `skipped`. Cantumkan alasan untuk setiap entri yang dilewati serta laporkan `total_files`, `reviewed_files`, `skipped_files`, dan `coverage_rate`.

### Langkah 5 — Laporkan hasilnya {#step-5-report}

Kelompokkan setiap temuan berdasarkan tingkat keparahan.

- **Kritis/tinggi** — bug, masalah keamanan, dan risiko kehilangan data. Selalu laporkan.
- **Sedang** — masalah kinerja atau celah dalam penanganan error. Laporkan beserta konteksnya.
- **Rendah** — detail gaya penulisan atau saran kecil. Abaikan jika tidak memberi manfaat yang jelas.

## Referensi subperintah {#sub-commands-reference}

| Perintah | Kegunaan |
|---------|---------|
| `ocr delegate preview` | Menampilkan berkas yang dapat ditinjau beserta mode dan metadata referensinya |
| `ocr delegate rule <path...>` | Menentukan aturan peninjauan yang dikelompokkan berdasarkan isinya |

## Flag yang sama untuk kedua subperintah {#shared-flags}

Kedua subperintah menerima `--from main` sebagai bentuk singkat dari `--from main --to HEAD`. Peninjauan rentang membandingkan `merge-base(from, to)..to` dan mengabaikan perubahan dalam staging, di luar staging, serta berkas yang belum dilacak. Untuk mode ruang kerja, jangan sertakan flag rentang atau commit. Gunakan flag rentang atau commit yang sama pada `preview` dan `rule` agar targetnya sama. Flag rentang dan flag commit tidak dapat dipakai bersamaan.

| Flag | Keterangan |
|------|-------------|
| `--from <ref>` | Referensi sumber untuk mode rentang |
| `--to <ref>` | Referensi target untuk mode rentang, dengan nilai default `HEAD` saat `--from` diberikan |
| `-c, --commit <hash>` | Mode satu commit |
| `--repo <path>` | Root repositori (default: direktori kerja saat ini) |
| `--rule <path>` | Path ke rule.json kustom |
| `--exclude <patterns>` | Pola pengecualian yang dipisahkan dengan koma |
| `-b, --background <text>` | Konteks bisnis |
| `-B, --background-file <path>` | Konteks bisnis dari berkas Markdown (didahulukan daripada `-b`) |

## Perbandingan dengan mode integrasi lain {#comparison-with-other-integration-modes}

| Mode | Siapa yang memanggil LLM? | Cara penggunaan |
|------|-------------------|----------|
| [Agent Skill](../agent-skill/) | OCR | Agen menjalankan `ocr review`, lalu OCR menangani seluruh peninjauan |
| [Perintah (Claude Code)](../claude-code/) | OCR | Perintah garis miring di Claude Code yang peninjauannya dijalankan OCR |
| **Mode Delegasi** | Agen host | OCR menyediakan proses teknis, sedangkan agen menjalankan peninjauan |

## Lihat juga {#see-also}

- [Agent Skill](../agent-skill/) — OCR menjalankan seluruh peninjauan atas nama agen.
- [Perintah (Claude Code)](../claude-code/) — versi perintah garis miring dengan perbaikan otomatis.
