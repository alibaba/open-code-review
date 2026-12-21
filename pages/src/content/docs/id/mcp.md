---
title: Server MCP
sidebar:
  order: 10
---

OCR dapat bertindak sebagai **klien Model Context Protocol (MCP)** saat meninjau satu commit (`--commit`) atau rentang commit (`--from`/`--to`). Agen peninjau dapat memakai alat dari server MCP yang sudah dikonfigurasi bersama [alat bawaan](../tools/) seperti `file_read` dan `code_search`.

Secara default, `ocr review` meninjau snapshot ruang kerja. Karena OCR tidak bisa memastikan alat eksternal membaca snapshot tersebut, OCR tidak memulai server MCP lokal, menjalankan perintah `setup`-nya, atau menyambungkan diri ke server MCP jarak jauh. `ocr scan` juga tidak menggunakan MCP.

MCP menambahkan konteks bisnis eksternal bagi agen peninjau khusus. MCP tidak dapat menimpa nama atau definisi alat bawaan. Hasil benchmark berlaku untuk konfigurasi agen yang diuji, sehingga tidak bisa digeneralisasi ke sembarang kombinasi server MCP.

Utamakan alat konteks dengan akses baca saja dan batasi daftar izin `tools`. OCR tidak memberlakukan akses baca saja pada alat MCP. Periksa izin dan akses data setiap server sebelum mengaktifkannya.

## Kapan menggunakan MCP {#when-to-use-it}

Gunakan server MCP jika peninjau membutuhkan konteks dari luar diff.

- **Pencarian issue atau tiket** — agen dapat mengambil issue Jira atau GitHub yang ditautkan untuk memeriksa apakah perubahan memenuhi kebutuhan yang tercantum.
- **Dokumentasi atau basis pengetahuan** — ambil dokumentasi API internal atau standar pengodean agar komentar merujuk pada aturan yang benar-benar berlaku.
- **Analisis kustom** — sediakan linter, validator skema, atau pemeriksa dependensi sebagai alat yang dapat dipanggil peninjau saat diperlukan.

Untuk membaca isi repositori saja, alat bawaan sudah memadai. Gunakan MCP untuk mengakses konteks dari luar checkout.

## Konfigurasi {#configuration}

#### Menambahkan server MCP lokal {#adding-a-local-mcp-server}

Perintah `ocr config set` mengisi kolom berikut secara noninteraktif. Kolom array (`args`, `env`, `tools`) menerima string array JSON.

```bash
# Minimal: just a command
ocr config set mcp_servers.docs.command npx

# Arguments
ocr config set mcp_servers.docs.args '["-y", "@acme/docs-mcp-server"]'

# Restrict which tools are exposed to the reviewer
ocr config set mcp_servers.docs.tools '["search_docs", "get_page"]'

# A setup command to run before the server starts
ocr config set mcp_servers.docs.setup "npm install -g @acme/docs-mcp-server"

# Environment variables (KEY=VALUE entries)
ocr config set mcp_servers.docs.env '["DOCS_TOKEN=secret", "DOCS_REGION=eu"]'
```

#### Menambahkan server MCP jarak jauh {#adding-a-remote-mcp-server}

Untuk server yang mendukung **Streamable HTTP**, atur `type` ke `remote` dan isi `url` sebagai ganti perintah lokal. Mengisi `url` saja belum cukup karena tipe default adalah `stdio`.

Gunakan nama server baru agar perintah ini tidak menimpa pengaturan koneksi yang sudah ada.

```bash
ocr config set mcp_servers.search.type remote
ocr config set mcp_servers.search.url https://mcp.example.com/mcp
ocr config set mcp_servers.search.tools '["search", "fetch"]'
```

Perintah ini menyimpan pengaturan server tanpa membuat koneksi. Untuk memakai server itu, jalankan peninjauan satu commit atau rentang commit, misalnya `ocr review --commit HEAD`.
Setelah tersambung, OCR menyediakan `search` dan `fetch` untuk agen. Daftar izin alat mencegah alat tambahan ikut digunakan dalam peninjauan. Pengaturan peninjauan dan server lain tetap sama.

Setelah dikonfigurasi, agen dapat memanggil alat ini saat meninjau tanpa meminta izin setiap kali. Argumen alat, seperti kueri pencarian, URL yang diminta, dan konteks yang disertakan agen, dikirim dari perangkat Anda ke pengelola endpoint. Karena berlaku di tingkat pengguna, konfigurasi ini berlaku lintas repositori. Aktifkan hanya di tempat yang mengizinkan permintaan eksternal dan jangan sertakan rahasia, kode privat, atau URL internal dalam permintaan. Tinjau kebijakan privasi dan ketentuan pengelola sebelum menyambungkan layanan pihak ketiga.

#### Menghapus server MCP {#removing-an-mcp-server}

Hapus server menggunakan `unset`.

```bash
ocr config unset mcp_servers.docs
```

Konfigurasi server MCP tersimpan di bawah kunci `mcp_servers` pada berkas konfigurasi pengguna (`~/.opencodereview/config.json`).

| Kolom | Tipe | Wajib | Keterangan |
|---|---|---|---|
| `type` | string | | `stdio` (default) untuk subproses lokal, atau `remote` untuk Streamable HTTP. |
| `command` | string | Untuk `stdio` | Program yang dijalankan untuk memulai server MCP, misalnya `npx`, `uvx`, atau path absolut. |
| `args` | array string | | Argumen yang diteruskan ke `command` (khusus `stdio`). |
| `url` | string | Untuk `remote` | Endpoint MCP dengan HTTP atau HTTPS. |
| `headers` | objek | | Nama header HTTP dan nilai string (khusus `remote`). Saat menyambung, OCR mengganti `$VAR` atau `${VAR}` pada nilai header dengan nilai variabel lingkungan. Jika hasilnya kosong, **koneksi gagal**. OCR tidak mengirim nilai kosong atau mengabaikan header itu. Lewati kolom ini jika aksesnya anonim. |
| `tools` | array string | | Daftar izin berisi nama alat yang akan didaftarkan. Jika kosong, semua alat yang ditawarkan server didaftarkan. |
| `setup` | string | | Perintah shell yang dijalankan sekali sebelum server dimulai (khusus `stdio`, misalnya untuk memasang dependensi). Dijalankan di root repositori dengan batas waktu 5 menit. |
| `env` | array string | | Variabel lingkungan tambahan untuk subproses, dalam bentuk `KEY=VALUE` (khusus `stdio`). |

Untuk server jarak jauh yang memerlukan autentikasi, ikuti petunjuk server tersebut untuk `headers`. Apit JSON yang diteruskan ke `ocr config set` dengan tanda kutip tunggal jika memuat referensi ke variabel lingkungan. Dengan begitu, shell tidak akan lebih dulu menggantinya sebelum OCR menyimpan konfigurasi. Server yang mengizinkan akses anonim tidak memerlukan `headers`.

## Menyaring alat {#filtering-tools}

Secara default, semua alat yang ditawarkan server akan didaftarkan. Isi `tools` dengan daftar izin apabila server menawarkan lebih banyak alat daripada yang dibutuhkan peninjau. Membatasi alat yang tersedia membantu agen tetap fokus dan menekan biaya token. Nama dalam daftar yang tidak ditawarkan server akan dilewati dan peringatan ditampilkan di stderr agar kesalahan ketik mudah diketahui.

## Konflik nama {#name-conflicts}

Nama alat MCP berada dalam ruang nama yang sama dengan alat bawaan. Jika server menawarkan alat yang namanya sama dengan nama **alat bawaan atau nama yang dicadangkan** (`file_read`, `code_search`, `task_done`, …), atau sama dengan alat yang sudah didaftarkan oleh server MCP lain, OCR **melewati** alat tersebut dan mencatat peringatan. Pendaftaran pertama yang berlaku. Gunakan nama alat yang berbeda pada setiap server agar semua alat yang diperlukan dapat didaftarkan.

## Perintah `setup` {#the-setup-command}

Saat meninjau satu commit atau rentang commit, OCR menjalankan `setup` sekali dari root repositori sebelum memulai server lokal. Gunakan perintah ini untuk memasang atau membangun server saat diperlukan.

```json
"setup": "npm install -g @acme/docs-mcp-server"
```

Perintah ini memiliki **batas waktu 5 menit**. Jika kode keluarnya bukan nol, OCR mencatat perintah, direktori kerja, dan keluarannya, lalu melewati server tersebut dan melanjutkan peninjauan.

## Pemecahan masalah {#troubleshooting}

Semua diagnostik MCP dikirim ke **stderr** dengan awalan `[ocr]` agar keluaran `--format json` di stdout tetap bersih.

- `MCP tools are unavailable for workspace snapshots` — wajar jika MCP dikonfigurasi saat meninjau ruang kerja. Pesan ini tidak menandakan kegagalan koneksi.
- `Running setup for MCP server "x": …` — perintah penyiapan sedang berjalan.
- `failed to start MCP server "x": …` — subproses belum tersambung dalam batas waktu inisialisasi 30 detik, atau `command` tidak tersedia di `PATH`.
- `remote MCP server "x" has no URL configured, skipping` — `type` diatur ke `remote` tanpa mengisi `url`. Ini kebalikan dari mengisi `url` tanpa menentukan `type`.
- `failed to connect to remote MCP server "x": …` — endpoint belum tersambung atau belum mengembalikan daftar alat dalam batas waktu inisialisasi 30 detik. Periksa URL, akses jaringan, dan header yang diperlukan.
- `MCP server "x" header "h" expanded to empty value` — `$VAR` di `headers` belum diatur di lingkungan OCR. Koneksi gagal. OCR tidak menganggap header yang nilainya menjadi kosong itu sebagai header yang tidak dikonfigurasi.
- `remote MCP server "x" returned HTTP 401 Unauthorized` — periksa token atau konfigurasi header.
- `remote MCP server "x" returned HTTP 403 Forbidden` — kredensial sudah diterima server, tetapi tidak memiliki izin yang diperlukan.
- `tool "y" conflicts with built-in tool, skipping` — ganti nama alat server atau keluarkan alat tersebut dari `tools`.
- `allowed tool "y" not found in server's tool list` — nama dalam `tools` tidak cocok dengan alat yang ditawarkan server. Periksa ejaannya.

Jika server gagal dimulai atau gagal tersambung, OCR melewatinya dan melanjutkan peninjauan tanpa alat dari server tersebut.

## Lihat juga {#see-also}

- [Alat](../tools/) — enam alat bawaan yang tersedia bersama alat MCP.
- [Konfigurasi](../configuration/) — berkas konfigurasi lengkap dengan semua kuncinya.
- [Referensi CLI](../cli-reference/) — `ocr config` dan flag peninjauan.
