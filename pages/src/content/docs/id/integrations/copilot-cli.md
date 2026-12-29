---
title: GitHub Copilot CLI
---

Jalankan OCR dari awal hingga akhir di
[GitHub Copilot CLI](https://docs.github.com/en/copilot/concepts/agents/about-copilot-cli)
dengan [Agent Skill](../agent-skill/) portabel yang sama seperti pada agen pemrograman lain. Tinjau diff, kelompokkan temuan, lalu perbaiki temuan yang layak ditindaklanjuti. Untuk memakai skill ini, cukup salin direktori skill. Integrasi ini tidak memasang hook, tidak menambahkan instruksi wajib, dan tidak mengubah perilaku repositori.

## Pemasangan {#install}

Pasang plugin (disarankan).

```bash
copilot plugin install alibaba/open-code-review:plugins/open-code-review
```

Perintah ini memasang skill `open-code-review` dan `open-code-review-delegate`.
Copot dengan `copilot plugin uninstall open-code-review`.

Penginstal Copilot CLI saat ini memperingatkan bahwa pemasangan plugin langsung (dari repositori, path, atau URL) sudah tidak disarankan dan sebaiknya dilakukan melalui marketplace. Jika plugin tersedia di sana, `plugin@open-code-review` mungkin menjadi bentuk yang disarankan.

## Penggunaan {#use}

Sebutkan skill secara eksplisit dengan `/open-code-review`, atau jelaskan saja tugasnya. Copilot akan memilih skill berdasarkan deskripsinya.

```
/open-code-review
/open-code-review 42
/open-code-review focus on race conditions in commit abc123
```

| Permintaan Anda | Perintah yang dijalankan skill |
| --- | --- |
| "tinjau perubahan saya" | `ocr review --audience agent --analysis --format json` (perubahan dalam staging, di luar staging, dan berkas yang belum dilacak) |
| `42` | `python3 "$SKILL_DIR/scripts/review_pr.py" 42` |
| "tinjau commit abc123" | `ocr review --audience agent --commit abc123 --analysis --format json` |

Skill menjalankan `ocr` dengan model yang dikonfigurasi di OCR dan melaporkan temuan menurut tingkat keparahan. Jika Anda tidak ingin mengonfigurasi LLM terpisah untuk `ocr`, gunakan [Mode Delegasi](../delegate/). Agen host (Copilot) menyediakan model, sedangkan `ocr` hanya memilih berkas dan menentukan aturan yang berlaku.

Untuk memakai langganan agen, minta `open-code-review-delegate`. Batas penggunaan dan biaya agen tetap berlaku.

```text
Tinjau perubahan lokal saya dengan open-code-review-delegate.
```

<details>
<summary>Alternatif manual — salin skill</summary>

Salin skill ke direktori yang dikenali Copilot CLI. **Tingkat proyek**
(buat commit agar tersedia bagi tim):

```bash
mkdir -p .github/skills
curl -fsSL https://github.com/alibaba/open-code-review/archive/refs/heads/main.tar.gz |
  tar -xz -C .github/skills --strip-components=2 open-code-review-main/skills/open-code-review
```

**Tingkat pengguna** (tersedia di semua proyek pada perangkat):

```bash
mkdir -p ~/.copilot/skills
curl -fsSL https://github.com/alibaba/open-code-review/archive/refs/heads/main.tar.gz |
  tar -xz -C ~/.copilot/skills --strip-components=2 open-code-review-main/skills/open-code-review
```

Copilot CLI juga mendeteksi `.agents/skills/` dan `.claude/skills/` di proyek. Skill tingkat proyek didahulukan jika ada skill pribadi dengan nama yang sama.
Periksa skill yang dimuat dengan `/skills list` dari dalam sesi, atau `copilot skill list` dari luar sesi. Skill yang disalin secara manual mulai berlaku setelah `/skills reload` atau ketika sesi baru dimulai. Plugin yang sudah dipasang dapat diperbarui dengan memasangnya kembali (jalankan `copilot plugin install` lagi) atau menggunakan `copilot plugin update`.

</details>

## Menjalankan tanpa antarmuka interaktif {#headless-runs}

```bash
copilot -p "Review the current branch with /open-code-review and report the findings." \
  --allow-tool='shell(ocr:*)'
```

- `--allow-tool='shell(ocr:*)'` hanya memberi izin di muka untuk perintah shell `ocr`. Opsi ini tidak mengizinkan pengeditan berkas. Dalam sesi noninteraktif (`-p`), tindakan yang membutuhkan izin akan ditolak. Sesi interaktif akan berhenti sejenak untuk meminta izin. Jika ingin Copilot menerapkan perbaikan, gunakan sesi interaktif atau perluas daftar izin secara sengaja agar mencakup alat pengeditan.
- Skill tingkat proyek (`.github/skills/`) mungkin dilewati dalam sesi noninteraktif jika folder belum dipercaya. Copilot CLI v1.0.107+ menyediakan `--trust-folder` untuk mempercayai folder selama satu sesi.
- Jika sandbox Copilot aktif, `ocr` memerlukan akses jaringan ke endpoint LLM dan akses baca serta tulis ke `~/.opencodereview/`, tempat status sesi disimpan.
- `--output-format json` menghasilkan peristiwa sesi Copilot dalam format JSONL. Hasil peninjauannya sendiri berupa JSON dari `ocr`, yang diperoleh dengan menjalankan `ocr review --format json --audience agent` secara eksplisit.

Untuk pemeriksaan CI yang deterministik, jalankan `ocr` langsung. Lihat [CI/CD](../cicd/).

## Pemecahan masalah {#troubleshooting}

- **Skill tidak muncul** — pastikan path-nya benar (`~/.copilot/skills/` atau
  `<repo>/.github/skills/`), lalu jalankan `/skills reload` atau mulai sesi baru.
- **`ocr: command not found`** — pasang dengan
  `npm i -g @alibaba-group/open-code-review`.
- **Peninjauan gagal karena error LLM** — konfigurasikan penyedia dan uji dengan
  `ocr llm test`. Lihat [Konfigurasi](../configuration/).
- **Copilot terus meminta izin untuk `ocr`** — izinkan
  `shell(ocr:*)` via `--allow-tool` atau beri izin permanen saat diminta.

[Agen Pemrograman](../integrations/coding-agents/)
