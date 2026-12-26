# Berkontribusi pada OpenCodeReview

Terima kasih atas minat Anda untuk berkontribusi pada OpenCodeReview! Setiap kontribusi berarti, baik itu memperbaiki salah ketik, melaporkan bug, maupun menerapkan fitur baru.

[English](../../CONTRIBUTING.md) | [简体中文版](CONTRIBUTING.zh-CN.md) | [日本語版](CONTRIBUTING.ja-JP.md) | [한국어](CONTRIBUTING.ko-KR.md) | [Русский](CONTRIBUTING.ru-RU.md) | [Türkçe](CONTRIBUTING.tr-TR.md) | [Tiếng Việt](CONTRIBUTING.vi-VN.md) | Bahasa Indonesia | [Português (Brasil)](CONTRIBUTING.pt-BR.md)

## Pedoman Perilaku

Dengan berpartisipasi dalam proyek ini, Anda setuju untuk menjaga lingkungan yang inklusif dan saling menghormati. Bersikaplah ramah dan konstruktif dalam setiap interaksi.

## Cara Berkontribusi

Selain menulis kode, ada banyak cara untuk berkontribusi.

- **Laporkan bug** — Jika menemukan masalah, buka issue dan sertakan langkah untuk mereproduksinya.
- **Usulkan fitur** — Jika punya ide perbaikan, mulai percakapan di [GitHub Discussions](https://github.com/alibaba/open-code-review/discussions/categories/ideas) atau buka [issue permintaan fitur](https://github.com/alibaba/open-code-review/issues/new?template=feature_request.yml).
- **Perbaiki dokumentasi** — Perbaiki salah ketik, perjelas penjelasan, atau tambahkan contoh. Anda juga bisa membuka [issue dokumentasi](https://github.com/alibaba/open-code-review/issues/new?template=docs_report.yml) untuk melaporkan masalah.
- **Tinjau pull request** — Bantu kami meninjau kode dari kontributor lain.
- **Tulis kode** — Perbaiki bug, tambahkan fitur, atau tingkatkan kinerja.

## Persiapan Awal

### Prasyarat

- [Go 1.26.10+](https://go.dev/dl/)
- [Git](https://git-scm.com/)
- [Make](https://www.gnu.org/software/make/)

### Penyiapan

```bash
# 1. Fork the repository on GitHub

# 2. Clone your fork
git clone https://github.com/<your-username>/open-code-review.git
cd open-code-review

# 3. Add upstream remote (for syncing updates from the main repo)
git remote add upstream https://github.com/alibaba/open-code-review.git

# 4. Build the project
make build

# 5. Run tests
make test
```

Jika semuanya berhasil, Anda siap berkontribusi.

> **Catatan:** Bagi kontributor, remote `upstream` hanya bisa dibaca dan digunakan untuk mengambil perubahan terbaru dari repositori utama. Anda tidak bisa melakukan push langsung ke upstream. Semua commit harus di-push ke fork Anda (`origin`) dan diajukan melalui pull request.

### Akhir Baris

Proyek ini mewajibkan penggunaan LF sebagai akhir baris melalui `.gitattributes`. Konfigurasikan Git agar menormalkan akhir baris secara otomatis.

```bash
git config core.autocrlf input
```

Dengan pengaturan ini, Git mengubah CRLF menjadi LF saat membuat commit sehingga masalah akhir baris di CI dapat dihindari.

## Alur Kerja Pengembangan

### Branch

Buat branch fitur dari `main`.

```bash
git checkout main
git pull upstream main
git checkout -b feat/your-feature-name
```

Gunakan awalan sesuai jenis perubahan.

| Awalan      | Kegunaan                                  |
| ----------- | ----------------------------------------- |
| `feat/`     | Fitur baru                                |
| `fix/`      | Perbaikan bug                             |
| `docs/`     | Perubahan dokumentasi saja                |
| `refactor/` | Refaktor kode tanpa perubahan perilaku    |
| `test/`     | Penambahan atau pembaruan pengujian        |
| `chore/`    | Perubahan proses build, CI, atau perkakas |

### Pesan Commit

Ikuti format [Conventional Commits](https://www.conventionalcommits.org/).

```
<type>(<scope>): <short summary>

[optional body]
```

Contoh pesan commit berikut mencakup fitur, perbaikan bug, dan dokumentasi.

```
feat(viewer): add session search
fix(llm): handle timeout errors in Anthropic API calls
docs(README): update configuration examples
```

Pemeriksaan `PR Commit Policy` memeriksa judul PR dan seluruh pesan tiap commit,
termasuk isinya, tanpa membedakan huruf besar dan kecil. Jangan sertakan
`[skip ci]`, `[ci skip]`, `[no ci]`, `[skip actions]`, `[actions skip]`,
atau baris `skip-checks: true` maupun `skip-checks:true`.

Jika pemeriksaan gagal, sunting judul PR atau tulis ulang pesan commit
yang bermasalah di branch kontribusi Anda. Menambahkan commit yang lolos
pemeriksaan tidak menghapus pelanggaran sebelumnya.
Deskripsi PR boleh membahas aturan ini dan tidak ikut diperiksa.

### Header Lisensi

Setiap berkas sumber (`.go`, `.js`, `.mjs`, `.ts`, `.tsx`, `.kt`, `.kts`, `.sh`, `.py`, `.css`) harus memiliki header lisensi SPDX. Setelah membuat berkas baru, jalankan perintah berikut.

```bash
make license-add
```

Perintah ini otomatis menambahkan header yang diperlukan. CI akan menolak PR jika ada header yang belum ditambahkan.

### Kualitas Kode

Sebelum mengajukan perubahan, pastikan semua pemeriksaan berikut berhasil.

```bash
# Format, lint, and verify license headers
make check

# Run tests with race detection
make test

# Build successfully
make build
```

### Struktur Proyek

```
├── acp/                  # ACP adapter for the CLI
├── bin/                  # NPM wrapper
├── cmd/opencodereview/   # CLI entry point
├── docs/                 # Localized README and CONTRIBUTING
├── examples/             # CI/CD integration examples
├── extensions/           # Editor extensions (VS Code and IDEA)
├── imgs/                 # Logo, benchmark, and highlight images
├── internal/
│   ├── agent/            # Review agent logic
│   ├── chatgptauth/      # ChatGPT OAuth and credential management
│   ├── config/           # Configuration management
│   ├── delegate/         # Delegation-mode review specs (no LLM)
│   ├── diff/             # Git diff parsing
│   ├── gitcmd/           # Bounded git subprocess runner
│   ├── llm/              # LLM API client (Anthropic, Bedrock & OpenAI)
│   ├── llmloop/          # Shared per-subtask tool-use loop
│   ├── mcp/              # MCP server client and tool adapter
│   ├── model/            # Data models
│   ├── pathutil/         # Canonical paths and containment checks
│   ├── release/          # Release asset URL naming checks
│   ├── scan/             # Full-file code review (ocr scan)
│   ├── session/          # Review session management
│   ├── stdout/           # Swappable stdout writer
│   ├── suggestdiff/      # Line-level diffs for suggestion rendering
│   ├── telemetry/        # OpenTelemetry integration
│   ├── tool/             # Built-in tools (file_read, code_search, etc.)
│   └── viewer/           # WebUI session viewer
├── npm/                  # Per-platform optional binary packages
├── pages/                # Landing page
├── plugins/              # Coding agent plugins
├── scripts/              # Install, publish, and check scripts
└── skills/               # Agent skill manifests
```

## Pengembangan dengan Bantuan AI

Anda boleh menggunakan AI untuk membantu pengembangan, dan kami senang jika AI memudahkan Anda berkontribusi. Kami tidak menerima kode buatan model yang langsung dimasukkan ke commit sebelum dibaca dan diperiksa untuk membuang bagian yang berlebihan serta memperbaiki kesalahan. Pengajuan seperti itu memperlambat diskusi peninjauan dan mempersulit proses persetujuan pull request.

Jika Anda menggunakan AI dalam pekerjaan Anda, ikuti aturan berikut.

### Aturan

1. **Pada issue atau pull request awal, Anda wajib menyatakan bahwa Anda menggunakan AI/LLM dan menyebutkan alat serta model yang digunakan.**
2. Anda perlu memahami setiap baris kode yang ditulis AI dan mengetahui apa yang dikerjakan AI.
3. Jika peninjau menanyakan alasan suatu perubahan, Anda harus bisa menjelaskannya sendiri, siapa pun yang menulis perubahan itu. Isi jawaban Anda atas pertanyaan maintainer dan komentar peninjauan harus berasal dari pemahaman Anda sendiri. Anda hanya boleh menggunakan AI/LLM untuk menerjemahkan atau merapikan redaksi jawaban.
4. PR Anda sebaiknya tidak berisi siklus berulang seperti `AI generated -> fixed -> fixed -> fixed`. Hal itu bisa menunjukkan bahwa Anda membiarkan AI memperbaiki masalah satu per satu saat muncul tanpa meninjau sendiri kode yang dihasilkannya.
5. Anda wajib meninjau sendiri semua kode, teks, dan konten lain yang dihasilkan AI/LLM sebelum meminta peninjauan dari anggota proyek mana pun atas inisiatif Anda sendiri.
6. Anda tidak boleh mencantumkan AI/LLM sebagai pihak yang berkontribusi pada commit, termasuk melalui trailer `Assisted-by`, `Co-developed-by`, atau yang serupa.
7. Jangan menulis pesan commit yang terlalu panjang. Tempatkan informasi penting di deskripsi PR agar mudah dibaca saat pesan commit diciutkan.
8. Jika Anda tidak bersedia atau tidak mampu mengikuti semua aturan di atas, tutup issue atau pull request Anda.

Terima kasih!

## Berkontribusi pada Dokumentasi

Dokumentasi merupakan bagian penting dari OpenCodeReview. Kami menyambut perbaikan pada berkas README, komentar di dalam kode, contoh konfigurasi, dan teks apa pun yang ditampilkan kepada pengguna.

### Jenis Kontribusi Dokumentasi

- Memperbaiki salah ketik, kesalahan tata bahasa, atau tautan yang rusak
- Memperjelas penjelasan yang membingungkan atau menambahkan konteks yang kurang
- Menambahkan contoh penggunaan perintah atau opsi konfigurasi
- Memperbarui konten yang sudah usang, misalnya setelah suatu fitur berubah
- Menerjemahkan atau menyempurnakan README dan panduan kontribusi dalam bahasa lain di `docs/i18n/`

### Alur Kerja Dokumentasi

1. Jika menemukan masalah dan tidak berencana memperbaikinya sendiri, buka [issue dokumentasi](https://github.com/alibaba/open-code-review/issues/new?template=docs_report.yml).
2. Jika ingin memperbaikinya, buat fork repositori, lakukan perubahan, lalu ajukan PR dari branch berawalan `docs/`, misalnya `docs/fix-config-example`.
3. PR yang hanya mengubah dokumentasi tidak memerlukan perubahan pada pengujian. Pastikan setiap perintah atau cuplikan kode yang Anda sertakan sudah benar.

### Berkas Dokumentasi

| Berkas                           | Kegunaan                               |
| -------------------------------- | -------------------------------------- |
| `README.md`                      | Dokumentasi utama proyek (Inggris)     |
| `docs/i18n/README.zh-CN.md`       | Terjemahan bahasa Tionghoa             |
| `docs/i18n/README.ja-JP.md`       | Terjemahan bahasa Jepang               |
| `docs/i18n/README.ko-KR.md`       | Terjemahan bahasa Korea                |
| `docs/i18n/README.ru-RU.md`       | Terjemahan bahasa Rusia                |
| `docs/i18n/README.tr-TR.md`       | Terjemahan bahasa Turki                |
| `docs/i18n/README.fr-FR.md`       | Terjemahan bahasa Prancis              |
| `docs/i18n/README.vi-VN.md`       | Terjemahan bahasa Vietnam              |
| `docs/i18n/README.id-ID.md`       | Terjemahan bahasa Indonesia            |
| `docs/i18n/README.pt-BR.md`       | Terjemahan bahasa Portugis Brasil      |
| `CONTRIBUTING.md`                | Panduan kontribusi (Inggris)           |
| `docs/i18n/CONTRIBUTING.zh-CN.md` | Panduan kontribusi (Tionghoa)          |
| `docs/i18n/CONTRIBUTING.ja-JP.md` | Panduan kontribusi (Jepang)            |
| `docs/i18n/CONTRIBUTING.ko-KR.md` | Panduan kontribusi (Korea)             |
| `docs/i18n/CONTRIBUTING.ru-RU.md` | Panduan kontribusi (Rusia)             |
| `docs/i18n/CONTRIBUTING.tr-TR.md` | Panduan kontribusi (Turki)             |
| `docs/i18n/CONTRIBUTING.vi-VN.md` | Panduan kontribusi (Vietnam)           |
| `docs/i18n/CONTRIBUTING.id-ID.md` | Panduan kontribusi (Indonesia)         |
| `docs/i18n/CONTRIBUTING.pt-BR.md` | Panduan kontribusi (Portugis Brasil)   |

## Mengajukan Perubahan

### Membuka Issue

Sebelum mulai mengerjakan perubahan besar, buka issue untuk mendiskusikan pendekatannya. Langkah ini mencegah pekerjaan ganda dan membantu memastikan kontribusi Anda sejalan dengan arah proyek.

Saat melaporkan bug, sertakan informasi berikut.

1. Versi OpenCodeReview (`ocr version`)
2. Sistem operasi dan arsitektur
3. Langkah untuk mereproduksi bug
4. Perilaku yang diharapkan dan yang benar-benar terjadi
5. Log atau pesan kesalahan yang relevan

### Proses Pull Request

1. **Jaga agar PR tetap fokus** — Batasi setiap PR pada satu perubahan yang utuh. Jika ada beberapa perubahan yang berdiri sendiri, ajukan PR terpisah.
2. **Tulis pengujian** — Tambahkan atau perbarui pengujian untuk setiap perubahan perilaku.
3. **Perbarui dokumentasi** — Jika perubahan memengaruhi perilaku yang terlihat oleh pengguna, perbarui dokumentasi yang relevan.
4. **Tanda tangani CLA** — Semua kontributor wajib menandatangani Contributor License Agreement sebelum PR dapat digabungkan. Lihat bagian CLA di bawah.
5. **Isi templat PR** — Jelaskan apa yang diubah dan alasannya.

### Format Judul PR

Gunakan format Conventional Commits yang sama seperti pada pesan commit.

```
feat(viewer): add session search
```

### Proses Peninjauan

- Maintainer akan meninjau PR Anda, biasanya dalam beberapa hari kerja.
- Kami mungkin meminta perubahan. Ini bagian wajar dari proses kolaborasi.
- Setelah PR disetujui, maintainer akan menggabungkannya.

## Cara Mempercepat Peninjauan PR

Langkah-langkah berikut membantu agar PR Anda dapat ditinjau dan digabungkan lebih cepat.

- **Tanda tangani CLA sejak awal** — Banyak kontributor baru terkendala karena melewatkan komentar bot CLA. Tanda tangani Contributor License Agreement segera setelah diminta oleh bot. PR Anda baru bisa digabungkan setelah CLA ditandatangani.
- **Pastikan semua pemeriksaan CI berhasil** — PR dengan pemeriksaan yang gagal tidak akan ditinjau. Jalankan `make test` dan `make build` secara lokal sebelum melakukan push agar masalah bisa ditemukan lebih awal.
- **Jaga perubahan tetap kecil dan fokus** — PR yang menuntaskan satu perubahan jauh lebih mudah ditinjau daripada PR yang mencampur perubahan yang tidak berkaitan. PR yang lebih kecil lebih cepat ditinjau dan cenderung memerlukan lebih sedikit putaran revisi.
- **Tulis deskripsi yang jelas dan akurat** — Jelaskan *apa* yang berubah dan *mengapa*. Deskripsi harus sesuai dengan diff yang sebenarnya. Ketidaksesuaian mengurangi kepercayaan peninjau. Jika cakupan berubah selama pengembangan, perbarui deskripsi sebelum meminta peninjauan.
- **Sertakan pengujian untuk perubahan perilaku** — Fitur baru atau perbaikan bug tanpa pengujian akan menimbulkan pertanyaan. Pengujian menunjukkan bahwa perubahan bekerja dengan benar dan membantu peninjau memahami perilaku yang diharapkan.
- **Ikuti pola kode yang ada** — Sesuaikan gaya, konvensi penamaan, dan arsitektur dengan kode di sekitarnya. Konsistensi meringankan pekerjaan peninjau dan menghindari komentar yang hanya membahas gaya.
- **Segera tanggapi masukan** — Jika peninjau meminta perubahan, segera tindak lanjuti agar siklus peninjauan tetap singkat. Jika tidak setuju, jelaskan alasan Anda dan tanggapi komentarnya.

## Contributor License Agreement (CLA)

Semua kontributor wajib menandatangani Alibaba Open Source Contributor License Agreement sebelum kami dapat menggabungkan kontribusi Anda. Perjanjian ini memastikan proyek dapat didistribusikan sesuai ketentuan lisensinya.

Saat membuka PR pertama, bot CLA akan mengirim komentar berisi petunjuk. Ikuti tautan yang diberikan untuk menandatangani perjanjian secara elektronik. Prosesnya hanya sekitar satu menit.

## Kontributor Baru

Jika baru mengenal proyek ini, cari issue dengan label berikut.

- [`good first issue`](https://github.com/alibaba/open-code-review/labels/good%20first%20issue) — Tugas kecil dengan cakupan jelas yang cocok untuk memulai.
- [`help wanted`](https://github.com/alibaba/open-code-review/labels/help%20wanted) — Issue yang membutuhkan bantuan komunitas.

Beberapa pekerjaan yang cocok untuk memulai.

- Memperbaiki pesan kesalahan dan keluaran CLI
- Menulis pengujian untuk jalur kode yang belum diuji
- Memperbaiki dokumentasi

## Komunitas

- **Laporan bug** — [GitHub Issues](https://github.com/alibaba/open-code-review/issues)
- **Usulan fitur** — [GitHub Discussions (Ideas)](https://github.com/alibaba/open-code-review/discussions/categories/ideas) atau [issue permintaan fitur](https://github.com/alibaba/open-code-review/issues/new?template=feature_request.yml)
- **Pertanyaan dan bantuan** — Jika memiliki pertanyaan tentang cara menggunakan OpenCodeReview, tanyakan di [GitHub Discussions](https://github.com/alibaba/open-code-review/discussions)

## Lisensi

Dengan berkontribusi pada OpenCodeReview, Anda menyetujui bahwa kontribusi Anda akan dilisensikan berdasarkan [Apache License 2.0](../../LICENSE).
