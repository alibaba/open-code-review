---
title: Mode Delegasi
---

Agen meninjau kode dengan modelnya sendiri. OCR memilih berkas dan menyediakan aturan tanpa konfigurasi model terpisah.

Untuk memakai langganan agen, minta `open-code-review-delegate`. Batas penggunaan dan biaya agen tetap berlaku.

## Prasyarat {#prerequisites}

CLI `ocr` harus sudah terpasang.

```bash
which ocr || npm install -g @alibaba-group/open-code-review
```

## Pasang skill atau perintah {#install-the-skill-command}

### Agen apa pun — Skill {#any-agent-skill}

```bash
npx skills add alibaba/open-code-review --skill open-code-review-delegate
```

Anda juga bisa menyalin manifes secara manual.

```bash
cp -R /path/to/open-code-review/skills/open-code-review-delegate ~/.claude/skills/
```

## Jalankan tinjauan {#usage}

```text
Tinjau perubahan lokal saya dengan open-code-review-delegate.
```

### Claude Code — Perintah {#claude-code-command}

```bash
mkdir -p .claude/commands
curl -o .claude/commands/delegate-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/delegate-review.md
```

```text
/delegate-review
```

## Alur kerja {#workflow}

Agen host memilih berkas dengan `ocr delegate preview`, mengambil aturan dengan `ocr delegate rule`, lalu membaca diff melalui Git. Laporan mencantumkan temuan dan berkas yang dilewati.

<details>
<summary>ocr delegate preview / ocr delegate rule</summary>

### Langkah 1 — Pratinjau untuk menentukan bahan peninjauan {#step-1-preview-determine-what-to-review}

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
git --no-pager diff --no-ext-diff --no-textconv --no-color <merge_base>..<to> -- "<path>"
```

**Mode commit**:
```bash
git --no-pager show --no-ext-diff --no-textconv --no-color <commit> -- "<path>"
```

**Mode ruang kerja**:
```bash
git --no-pager diff --no-ext-diff --no-textconv --no-color HEAD -- "<path>"        # tracked files
cat "<path>"                     # new untracked files
```

Untuk membaca konteks:

```bash
git --no-pager log --no-color --oneline -- "<path>"
git --no-pager blame --no-textconv -- "<path>"
git --no-pager show --no-ext-diff --no-textconv --no-color "<ref>:<path>"
```

Untuk diff yang besar, tambahkan `--output="<absolute-diff-file>"` ke perintah untuk mode yang dipilih. Tentukan path absolut yang unik di luar repositori dan buat direktori induknya. Gunakan path yang sama saat memanggil alat pembaca berkas.

```bash
git --no-pager diff --no-ext-diff --no-textconv --no-color --output="<absolute-diff-file>" <merge_base>..<to> -- "<path>"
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

</details>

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
| `-f, --format <format>` | Format keluaran: `text` (bawaan) atau `json`. Gunakan `json` untuk skrip. |
| `--max-git-procs <n>` | Jumlah maksimum proses Git paralel (bawaan 16). |

[Agen Pemrograman](../integrations/coding-agents/) · [FAQ](../faq/)
