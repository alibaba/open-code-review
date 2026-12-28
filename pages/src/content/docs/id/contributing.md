---
title: Panduan Kontribusi
---

OCR adalah proyek sumber terbuka berlisensi Apache-2.0. Kami menyambut laporan bug, perbaikan dokumentasi, dan kontribusi kode. Halaman ini adalah referensi singkat. Panduan utama ada di [`CONTRIBUTING.md`](https://github.com/alibaba/open-code-review/blob/main/CONTRIBUTING.md).

[Arsitektur](../architecture/) · [Alat Bawaan](../tools/)

## Cara Berkontribusi {#ways-to-contribute}

Anda bisa berkontribusi tanpa menulis Go:

- **Laporkan bug** — buka [issue GitHub](https://github.com/alibaba/open-code-review/issues/new/choose) dan sertakan langkah untuk mereproduksinya.
- **Usulkan fitur** — mulai percakapan di [Discussions](https://github.com/alibaba/open-code-review/discussions/categories/ideas) atau buka issue permintaan fitur.
- **Perbaiki dokumentasi** — perbaiki salah ketik, lengkapi contoh, atau betulkan tautan rusak. PR semacam ini biasanya paling cepat digabungkan.
- **Tinjau PR lain** — komentar dari kontributor membantu meringankan pekerjaan peninjau.
- **Tulis kode** — perbaiki bug, tingkatkan kinerja, atau tambahkan fitur.

## Penyiapan lingkungan pengembangan lokal {#local-development-setup}

### Prasyarat {#prerequisites}

- [Go ≥ 1.26.10](https://go.dev/dl/)
- [Git](https://git-scm.com/)
- [Make](https://www.gnu.org/software/make/)

### Mengambil kode sumber {#getting-the-source}

```bash
# Fork on GitHub, then:
git clone https://github.com/<your-username>/open-code-review.git
cd open-code-review
git remote add upstream https://github.com/alibaba/open-code-review.git

make build       # writes dist/opencodereview (dist/opencodereview.exe on Windows)
make test        # LC_ALL=C go test -v -race -count=1 ./...
```

> Remote `upstream` hanya bisa dibaca. Push ke `origin` (fork Anda) dan buka PR dari sana.

### Menjalankan hasil build lokal {#running-your-local-build}

```bash
./dist/opencodereview review --preview        # macOS / Linux
.\dist\opencodereview.exe review --preview   # Windows (PowerShell / cmd)
```

Agar mudah dipanggil dari repositori mana pun, buat symlink bernama `~/bin/ocr-dev` yang menunjuk ke `dist/opencodereview`. Setelah itu, gunakan perintah `ocr-dev`.

### Target Make {#make-targets}

| Target | Kegunaan |
|---|---|
| `make build` | Membangun untuk platform saat ini → `dist/opencodereview` (`dist/opencodereview.exe` di Windows). |
| `make build-darwin-amd64` | Kompilasi silang untuk macOS Intel. |
| `make build-darwin-arm64` | Kompilasi silang untuk macOS Apple Silicon. |
| `make build-linux-amd64` | Kompilasi silang untuk Linux x86_64. |
| `make build-linux-arm64` | Kompilasi silang untuk Linux ARM64. |
| `make build-windows-amd64` | Kompilasi silang untuk Windows x86_64. |
| `make build-windows-arm64` | Kompilasi silang untuk Windows ARM64. |
| `make build-all` | Membangun keenam biner melalui kompilasi silang (linux/darwin/windows × amd64/arm64). |
| `make sha256sum` | Membuat `sha256sum.txt` untuk artefak build. |
| `make dist` | `clean → build-all → sha256sum`. Inilah yang dijalankan CI. |
| `make test` | Menjalankan pengujian dengan pendeteksi kondisi balapan. |
| `make clean` | Menghapus `dist/`. |

## Konvensi branch dan commit {#branching-and-commit-conventions}

### Awalan branch {#branch-prefixes}

| Awalan | Kegunaan |
|---|---|
| `feat/` | Fitur baru |
| `fix/` | Perbaikan bug |
| `docs/` | Perubahan dokumentasi saja |
| `refactor/` | Refaktor tanpa perubahan perilaku |
| `test/` | Perubahan pengujian saja |
| `chore/` | Build, CI, atau alat pengembangan |

```bash
git checkout main
git pull upstream main
git checkout -b feat/anthropic-streaming
```

### Pesan commit {#commit-messages}

Format [Conventional Commits](https://www.conventionalcommits.org/):

```
<type>(<scope>): <short summary>

[optional body explaining the why]
```

Contoh:

```
feat(viewer): add session search
fix(llm): handle timeout errors in Anthropic API calls
docs(readme): clarify endpoint resolution priority
refactor(viewer): extract task-card rendering into helper
```

Gunakan format yang sama untuk **judul PR** agar judul tampil rapi di changelog yang dihasilkan.

`PR Commit Policy` memeriksa judul PR dan pesan lengkap setiap commit, termasuk isi pesan, tanpa membedakan huruf besar dan kecil. Jangan menyertakan `[skip ci]`, `[ci skip]`, `[no ci]`, `[skip actions]`, `[actions skip]`, atau baris `skip-checks: true` maupun `skip-checks:true`.

Jika pemeriksaan gagal, ubah judul PR atau tulis ulang pesan commit terkait di branch kontribusi Anda. Menambahkan commit yang lolos pemeriksaan tidak menghapus pelanggaran sebelumnya. Anda boleh membahas ketentuan ini di deskripsi PR karena deskripsi tidak diperiksa.

## Struktur proyek {#project-layout}

```
open-code-review/
├── acp/                       # Independent ACP (Agent Client Protocol) adapter for the CLI
├── cmd/opencodereview/        # CLI entry point — flag parsing, dispatch
├── docs/                      # Localized README and contributing guides
├── imgs/                      # README images and logos
├── internal/
│   ├── agent/                 # Review agent logic, sub-agent dispatch
│   ├── chatgptauth/           # ChatGPT OAuth and credential management
│   ├── config/                # Template, rules, allowlist, embedded JSON
│   ├── delegate/              # Review specification generation without LLM calls
│   ├── diff/                  # Git diff parsing
│   ├── gitcmd/                # Git subprocess runner
│   ├── llm/                   # LLM clients and endpoint resolution
│   ├── llmloop/               # LLM tool-use loop shared by review and scan
│   ├── mcp/                   # MCP clients and tool adapters
│   ├── model/                 # Data structs (LlmComment, Diff, …)
│   ├── pathutil/              # Path utilities
│   ├── release/               # Release artifact naming consistency checks
│   ├── scan/                  # Full-file code review
│   ├── session/               # JSONL session writer
│   ├── stdout/                # Quiet-able stdout writer
│   ├── suggestdiff/           # Suggestion diff rendering
│   ├── telemetry/             # OpenTelemetry config + helpers
│   ├── tool/                  # Tool registry + provider impls
│   └── viewer/                # Embedded HTTP UI for browsing review sessions
├── pages/                     # Website landing page and docs (separate React app)
├── plugins/                   # Coding agent integrations (Claude Code, Codex, OpenCode, …)
├── extensions/                # VS Code and IntelliJ IDEA extensions, shared frontend
├── examples/                  # CI recipes (GitHub Actions, GitLab CI)
├── skills/                    # Review and delegation skill definitions
├── scripts/                   # Install, publish, and repository check scripts
├── npm/                       # Per-platform optional dependency packages
└── bin/                       # NPM wrapper (Node)
```

Sebagian besar kontribusi menyentuh `internal/agent/`, `internal/tool/`, atau `internal/llm/`. Lapisan CLI di `cmd/opencodereview/` sengaja dibuat sederhana dan berfokus pada penguraian flag serta penerusan perintah.

## Pengembangan Berbantuan AI {#ai-assisted-development}

Kami menyambut penggunaan AI jika membantu Anda berkontribusi. Kode yang dihasilkan model perlu dibaca, diperiksa, dan dibersihkan dari bagian berulang atau kesalahan sebelum dimasukkan ke commit. Kiriman yang langsung memasukkan keluaran AI memperlambat diskusi peninjauan dan menyulitkan proses penggabungan PR.

Jika AI membantu pekerjaan Anda, ikuti ketentuan berikut.

### Ketentuan: {#rules}

1. **Sebutkan bahwa Anda menggunakan AI/LLM di issue atau pull request awal, beserta alat dan model yang digunakan.**
2. Pahami setiap baris kode yang ditulis AI dan ketahui apa yang AI kerjakan.
3. Jika peninjau menanyakan alasan perubahan, Anda harus bisa menjelaskannya sendiri, siapa pun yang menulis kode tersebut. Isi jawaban atas pertanyaan pengelola dan komentar peninjauan harus berasal dari pemahaman Anda sendiri. AI/LLM hanya boleh membantu menerjemahkan atau memperhalus redaksi jawaban.
4. Hindari siklus berulang seperti `AI generated -> fixed -> fixed -> fixed` dalam PR. Siklus tersebut dapat menunjukkan bahwa Anda membiarkan AI terus memperbaiki masalah yang muncul tanpa memeriksa kode hasil AI sendiri.
5. Tinjau sendiri seluruh kode, teks, dan konten lain yang dihasilkan AI/LLM sebelum meminta anggota proyek meninjaunya.
6. Jangan mencantumkan AI/LLM sebagai pihak yang berkontribusi pada commit, termasuk melalui trailer seperti "Assisted-by", "Co-developed-by", atau yang sejenis.
7. Hindari pesan commit yang terlalu panjang. Masukkan informasi penting ke deskripsi PR agar pembaca dapat melihatnya tanpa membuka detail commit.
8. Jika Anda tidak bersedia atau tidak bisa mengikuti semua ketentuan ini, tutup issue atau pull request Anda.

Terima kasih!

## Header lisensi {#license-headers}

Setiap berkas sumber (`.go`, `.js`, `.mjs`, `.ts`, `.tsx`, `.kt`, `.kts`, `.sh`, `.py`, `.css`) wajib memiliki header lisensi SPDX. Setelah membuat berkas baru, jalankan:

```bash
make license-add
```

Perintah ini otomatis menambahkan header yang diwajibkan. CI akan menolak PR jika ada header yang hilang.

## Pemeriksaan kualitas kode {#code-quality-checks}

Sebelum membuka PR, jalankan:

```bash
make check      # format, lint, and verify license headers
make test       # race-enabled, runs in CI on every push
make build      # smoke test the binary builds
```

CI menjalankan pemeriksaan yang sama pada setiap push.

## Menambahkan alat baru {#adding-new-tools}

Bagian ini membahas perubahan kode sumber agen bawaan. Validasi perubahan alat inti dengan pengujian dan benchmark. Untuk menghubungkan konteks bisnis dari luar, gunakan [server MCP](../mcp/).

Sebuah alat terdiri atas dua bagian:

1. **Definisi JSON** di [`internal/config/toolsconfig/tools.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json), yang berisi nama, deskripsi, dan parameter dalam skema JSON yang dilihat LLM.
2. **Penyedia Go** yang didaftarkan di `internal/tool/definitions.go` dan memuat implementasinya.

Kedua bagian harus tersedia agar nama alat baru bisa digunakan. Lihat enam alat yang sudah ada di [Alat](../tools/) dan gunakan sebagai contoh.

Pilih alat di array `MAIN_TASK.tools` pada setiap template yang sesuai. Peninjauan dan pemindaian menggunakan daftar masing-masing. Pertahankan urutan dalam daftar karena urutan memengaruhi permintaan ke model. Untuk mendeskripsikan alat saat menyusun rencana peninjauan tanpa mengizinkan pemanggilan, tambahkan alat tersebut ke `PLAN_TASK.tool_references`. Definisi alat tidak boleh memuat flag keanggotaan tugas, dan namanya harus sama dengan nama entri katalog.

Daftar ini memilih definisi yang dikirim pada permintaan ke model. Pembatasan eksekusi melalui sandbox diatur secara terpisah. Penemuan alat MCP serta protokol penyelesaian dan penyaringan khusus peninjauan tetap dikelola oleh adaptor tugas yang sudah ada. Tugas pembantu lainnya tidak menggunakan pengaitan katalog ini. Kolom `tools` atau `tool_references` yang tidak didukung akan ditolak secara eksplisit.

## Menambahkan pola aturan baru {#adding-new-rule-patterns}

Sunting `internal/config/rules/system_rules.json` untuk memetakan pola glob baru ke dokumen aturan, lalu tambahkan berkas Markdown yang sesuai di `internal/config/rules/rule_docs/`. Setiap pola memiliki satu berkas aturan dalam bahasa Inggris. Pengaturan `language` hanya menambahkan instruksi ke prompt sistem agar model menjawab dalam bahasa yang dipilih. Berkas dokumen aturan yang digunakan tetap sama.

## Proses PR {#pr-process}

1. **Buka issue terlebih dahulu untuk perubahan besar.** Sepakati pendekatannya sebelum memulai peninjauan kode.
2. **Ajukan satu perubahan yang utuh per PR.** Jika dua perbaikan tidak berkaitan, ajukan dua PR.
3. **Perbarui pengujian.** Perubahan perilaku memerlukan cakupan pengujian, dan `make test` harus lulus.
4. **Perbarui dokumentasi.** Jika perubahan memengaruhi flag, kunci konfigurasi, atau pipeline peninjauan, perbarui situs dokumentasi ini (di [`pages/src/content/docs/`](https://github.com/alibaba/open-code-review/tree/main/pages/src/content/docs)) dan bantuan langsung yang relevan.
5. **Isi template PR.** Pengelola akan meninjau PR, biasanya dalam beberapa hari kerja.

## Menulis panduan pengguna {#writing-guides}

Mulai dari tugas, contoh yang bisa dijalankan, dan hasil yang diharapkan. Simpan opsi dan nilai bawaan di referensi serta detail internal di panduan kontribusi. Perbarui semua terjemahan di `pages/src/content/docs/` dan pertahankan ID judul tertaut.

## Kiat agar PR lebih cepat ditinjau {#tips-for-faster-pr-reviews}

Ingin PR Anda cepat ditinjau dan digabungkan? Ikuti praktik ini:

- **Tandatangani CLA sejak awal** — Banyak kontributor baru terhambat karena melewatkan komentar bot CLA. Tandatangani Perjanjian Lisensi Kontributor begitu bot memintanya. PR tidak bisa digabungkan sebelum perjanjian ditandatangani.
- **Pastikan semua pemeriksaan CI lulus** — PR dengan pemeriksaan yang gagal tidak akan ditinjau. Jalankan `make test` dan `make build` secara lokal sebelum push untuk menemukan masalah lebih awal.
- **Batasi perubahan pada satu tujuan** — PR yang menyelesaikan satu hal dengan baik jauh lebih mudah ditinjau. PR kecil umumnya lebih cepat diperiksa dan lebih jarang membutuhkan banyak putaran revisi.
- **Tulis deskripsi yang jelas dan akurat** — Jelaskan *apa* yang berubah dan *mengapa*. Deskripsi harus sesuai dengan diff yang sebenarnya agar peninjau dapat mengandalkannya. Jika cakupan berubah selama pengembangan, sesuaikan deskripsi sebelum meminta peninjauan.
- **Sertakan pengujian untuk perubahan perilaku** — Fitur atau perbaikan bug tanpa pengujian menimbulkan pertanyaan. Pengujian memperlihatkan bahwa perubahan bekerja serta membantu peninjau memahami perilaku yang diharapkan.
- **Ikuti pola kode yang sudah ada** — Sesuaikan gaya, konvensi penamaan, dan arsitektur dengan kode di sekitarnya. Konsistensi memudahkan peninjau memahami perubahan dan mengurangi komentar yang hanya membahas gaya.
- **Tanggapi umpan balik dengan segera** — Jika peninjau meminta perubahan, tanggapi segera agar peninjauan terus berjalan. Jika tidak setuju, jelaskan alasan Anda.

## Perjanjian Lisensi Kontributor (CLA) {#contributor-license-agreement-cla}

Proyek ini mewajibkan Alibaba Open Source CLA. Saat Anda pertama kali membuka PR, bot akan mengirim tautan untuk tanda tangan elektronik. Prosesnya sekitar satu menit. Anda tidak perlu menandatangani ulang untuk PR berikutnya.

## Kontribusi pertama? {#first-contribution}

Cari issue berlabel [`good first issue`](https://github.com/alibaba/open-code-review/labels/good%20first%20issue) atau [`help wanted`](https://github.com/alibaba/open-code-review/labels/help%20wanted). Kebanyakan berlingkup kecil, dapat dikerjakan secara mandiri, dan cukup dijelaskan di deskripsi issue.
