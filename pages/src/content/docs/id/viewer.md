---
title: Penampil Sesi
sidebar:
  order: 10
---

`ocr viewer` adalah server HTTP kecil yang tertanam di OCR untuk menampilkan sesi peninjauan sebelumnya melalui antarmuka web. Server ini tidak memerlukan dependensi eksternal dan membaca sesi langsung dari berkas JSONL yang ditulis OCR ke disk selama peninjauan.

## Menjalankan penampil sesi {#launching}

```bash
ocr viewer                       # start and open the browser
ocr viewer --addr :3000          # bind to all interfaces on port 3000
ocr viewer --addr 0.0.0.0:8080   # bind on all interfaces
ocr viewer --open=never          # just print the URL
ocr viewer --open=always         # force it when auto declines (piped output, WSL)
```

Alamat default-nya `localhost:5483`. Server berjalan di latar depan. Tekan `Ctrl+C` untuk menghentikannya. Sesi dipindai dari `~/.opencodereview/sessions/` setiap kali ada permintaan, sehingga peninjauan yang berjalan di terminal lain langsung tampil saat berkas JSONL-nya tersedia.

> **Perlindungan terhadap DNS rebinding.** Penampil sesi memeriksa header `Host` berdasarkan daftar izin alamat loopback (`localhost`, `127.0.0.1`, `::1`). Alamat host spesifik tempat server mendengarkan (misalnya `--addr 192.168.1.10:5483`) otomatis masuk daftar. Alamat **wildcard** (`:3000`, `0.0.0.0`, `::`) tidak dimasukkan. Dalam kasus ini, mengakses antarmuka dari IP LAN atau nama host akan menghasilkan `forbidden host`. Agar server yang mendengarkan pada alamat wildcard dapat diakses, atur `OCR_VIEWER_ALLOWED_HOSTS` ke daftar nama host yang diizinkan, dengan pemisah koma (misalnya `OCR_VIEWER_ALLOWED_HOSTS=box.local,192.168.1.10`).

## Membuka browser {#opening-the-browser}

`ocr viewer` membuka URL di browser default Anda segera setelah server siap menerima koneksi. Flag `--open` mengatur perilaku ini dan menerima tiga nilai yang sama dengan flag global `--color`.

| Nilai | Perilaku |
|---|---|
| `auto` (default) | Buka hanya jika browser kemungkinan dapat dijalankan. Lihat penjelasan di bawah. |
| `always` | Selalu buka. Gunakan jika `auto` tidak mencoba membuka browser padahal browser dapat dijalankan, misalnya saat keluaran diteruskan lewat pipe atau pada WSL tanpa display. |
| `never` | Tampilkan URL saja. |

Dalam mode `auto`, browser **tidak** dibuka jika:

- stdout bukan terminal, misalnya keluaran diteruskan lewat pipe atau dialihkan;
- `SSH_CONNECTION` diatur **dan** tidak ada display yang diteruskan, sehingga tidak ada tempat untuk membuka browser di host jarak jauh. `ssh -X` dan `ssh -Y` mengatur `DISPLAY`, sehingga browser masih bisa dibuka;
- pada Linux, `DISPLAY` dan `WAYLAND_DISPLAY` sama-sama kosong, yang berarti tidak ada server display.

Alasannya ditambahkan pada baris yang menyatakan server siap, sehingga browser yang sengaja tidak dibuka tidak terlihat seperti kegagalan.

```
Viewer ready: http://localhost:5483 (browser not opened: no DISPLAY or WAYLAND_DISPLAY)
```

Pada Unix, pilihan pertama adalah `$BROWSER`, yaitu daftar perintah yang dipisahkan titik dua. Setiap perintah memuat placeholder `%s` untuk URL atau menerima URL sebagai argumen terakhir. Jika tidak, perintah default platform dijalankan, yaitu `open` di macOS, `xdg-open` di Linux dan BSD, atau `rundll32` di Windows. Gagal membuka browser hanya memunculkan peringatan di stderr. Server tetap melayani permintaan.

## Empat halaman {#four-pages}

Penampil sesi memiliki empat URL.

| URL | Isi halaman |
|---|---|
| `/` | Daftar semua repositori yang sesinya tersimpan di disk. |
| `/r/{repo}` | Daftar sesi untuk satu repositori, dimulai dari yang terbaru. |
| `/r/{repo}/{sessionID}` | Detail lengkap satu sesi. |
| `/r/{repo}/compare` | Perbandingan dua sesi dari satu repositori. |

`{repo}` adalah string yang dibentuk dari path. Pemisah `/` dan `\` diganti dengan `-`, sedangkan titik dua diganti dengan `_`. Pengodean yang sama diterapkan pada nama direktori di disk. Biasanya Anda tidak perlu mengetiknya karena tautan sudah tersedia.

### `/` — Daftar repositori {#repository-list}

Untuk setiap repositori yang memiliki minimal satu sesi, halaman menampilkan path repositori, jumlah sesi, waktu aktivitas terakhir, dan tautan `Check` ke daftar sesinya. Kotak pencarian menyaring daftar berdasarkan path repositori. Satu halaman memuat sepuluh repositori, dan kontrol di kanan bawah digunakan untuk berpindah halaman.

### `/r/{repo}` — Daftar sesi suatu repositori {#r-repo-session-list-for-one-repo}

Setiap sesi menampilkan ID (UUID), nama branch jika berhasil dideteksi OCR, mode peninjauan, model, jumlah berkas, durasi, waktu mulai, serta tautan `Check` ke sesi yang tepat sebelumnya. Satu halaman memuat sepuluh sesi, dan kontrol di kanan bawah digunakan untuk berpindah halaman.

### `/r/{repo}/{sessionID}` — Detail sesi {#r-repo-sessionid-session-detail}

Halaman detail menampilkan bagian-bagian berikut.

1. **Header** — direktori kerja, branch, mode peninjauan, rentang diff atau commit, serta model. Jika sesi mencakup Analysis, konteks ini tetap berada di atas tab **Review** dan **Analysis**. Status peninjauan, jumlah berkas, dan durasi ditampilkan di bagian atas **Review**.
2. **Kelompok berkas** — satu blok per kelompok yang ditinjau. Berkas dikelompokkan berdasarkan keterkaitan sebelum peninjauan. Satu blok bisa mencakup beberapa berkas, dan judulnya memuat path berkas tersebut. Setiap kelompok memiliki lima jalur berdasarkan jenis tugas.

| Jenis tugas | Kapan ditampilkan |
|---|---|
| `plan_task` | OCR menjalankan perencanaan untuk grup ini. Meskipun `--plan` digunakan, `plan_task` tidak muncul pada grup yang melewati tahap perencanaan. |
| `main_task` | Tampil di setiap kelompok. Siklus utama peninjauan, dengan satu kali pemrosesan per putaran. |
| `review_filter_task` | Penyaringan komentar setelah peninjauan dijalankan untuk kelompok ini. |
| `memory_compression_task` | Zona aktif dan kompresi melampaui 60% atau 80% dari anggaran. |
| `re_location_task` | `code_comment` tidak bisa ditempatkan di baris yang sesuai, sehingga mekanisme cadangan untuk mencari posisi dijalankan. |

Setiap jalur berisi deretan **kartu tugas** horizontal. Satu kartu mewakili satu putaran permintaan dan respons LLM. Warna kartu menunjukkan jenis tugas agar tahap yang paling banyak muncul mudah terlihat.

Daftar yang lebih panjang pada halaman ini, yaitu **File breakdown**, **Files Reviewed**, **Session Tasks**, dan **Conversations**, menampilkan dua puluh entri per halaman. Kontrol halaman hanya muncul jika isinya melebihi kapasitas satu halaman.

### `/r/{repo}/compare` — Membandingkan dua sesi {#r-repo-compare-compare-two-sessions}

Halaman ini menampilkan empat kelompok yang sama seperti keluaran `ocr session compare`. Kolom **Action** pada daftar sesi memuat tautan `Check`. Setiap baris membuka perbandingan dengan sesi yang tepat sebelumnya, sehingga baris terbaru memperlihatkan perubahan sejak peninjauan sebelumnya. Baris terlama menampilkan `-` karena tidak memiliki sesi sebelumnya.

Temuan dibagi ke empat kelompok.

| Kelompok | Arti |
|---|---|
| New | Hanya peninjauan yang lebih baru yang melaporkannya. |
| Persisting | Kedua peninjauan melaporkannya. |
| Resolved | Hanya peninjauan sebelumnya yang melaporkannya, dan peninjauan yang lebih baru memang memeriksa berkas itu. |
| Not reviewed | Hanya peninjauan sebelumnya yang melaporkannya, dan peninjauan yang lebih baru tidak memeriksa berkas itu. Karena belum diperiksa ulang, temuan ini belum dianggap selesai. |

CLI melewati kelompok kosong. Halaman web selalu menampilkan keempatnya. `Resolved (0)` tetap memberi informasi, sedangkan bagian yang tiba-tiba hilang bisa membuat halaman terkesan rusak.

Setiap kelompok menampilkan dua puluh temuan per halaman. Kontrol halaman hanya muncul jika kelompok tidak muat dalam satu halaman.

Sesi lama dari sebelum manifes peninjauan tersedia tidak mencatat cakupan. Akibatnya, setiap temuannya yang tidak memiliki pasangan masuk ke Resolved, meski berkasnya mungkin tidak ditinjau kembali.

Untuk membandingkan pasangan lain, edit string kueri berikut.
`/r/{repo}/compare?before=<older session id>&after=<newer session id>`.
Kedua ID harus berasal dari repositori yang disebutkan dalam URL.

Jika kedua sesi menggunakan mode peninjauan berbeda, halaman menampilkan peringatan yang sama seperti `ocr session compare`. Berkas yang diperiksa mungkin berbeda, sehingga kelompok temuan tidak dapat dibandingkan secara langsung.

## Isi kartu tugas {#what-s-in-a-task-card}

Klik kartu tugas untuk membukanya. Setiap kartu berisi:

- **Baris header** — nomor permintaan, lencana model, lencana token (`P:` untuk prompt dan `C:` untuk completion, ditambah `CR:`/`CW:` untuk baca dan tulis cache jika ada), lencana durasi, serta lencana error jika putaran gagal;
- **Response** — respons mentah asisten, termasuk blok penalaran atau `thinking` jika ada;
- **Tool calls** — setiap pemanggilan alat beserta argumen dan hasilnya. Bagian ini bisa diciutkan.

Daftar lengkap pesan yang dikirim ke model dan definisi alat yang tersedia **tidak** ditampilkan dalam kartu. Jika membutuhkannya, lihat transkrip JSONL secara langsung, pada kolom `messages` di entri `llm_request` tugas grouping; tugas lainnya menggunakan `message_refs` + entri `message_blob`.

## Komentar tinjauan {#review-comments}

Di bawah jalur tugas, halaman sesi menampilkan semua temuan sebagai **kartu komentar** yang dikelompokkan menurut berkas. Setiap kartu menampilkan teks komentar, kode saat ini dan usulan kode jika tersedia, serta lencana tingkat keparahan dan kategori. Gunakan filter untuk menyaring daftar menurut tingkat keparahan atau kategori.
Satu halaman memuat dua puluh komentar. Kontrol halaman hanya muncul jika ada lebih dari satu halaman. Mengubah filter tingkat keparahan atau kategori mengembalikan daftar ke halaman pertama. Menandai temuan, mengubah **Hide marked**, atau menghapus tanda mempertahankan halaman saat ini selama halaman tersebut masih tersedia.

### Menandai temuan saat menanganinya {#marking-findings-as-you-fix-them}

Setiap kartu memiliki tiga tombol penanda komentar, yaitu **Fixed**, **Ignored**, dan **Clear**.

- Hanya satu tanda dapat aktif. Memilih satu tanda menggantikan tanda lainnya, dan **Clear** menghapus tanda. Status saat ini ditampilkan sebagai label berwarna pada kartu.
- **Hide marked** (aktif secara default dan diingat oleh masing-masing browser) menyembunyikan kartu yang sudah ditandai saat Anda menangani sisanya. Bilah alat menampilkan jumlah kartu bertanda dan tersembunyi. Nonaktifkan opsi kapan saja untuk menampilkan semuanya.
- **Clear all marks** menghapus semua tanda dalam sesi sekaligus.

Tanda merupakan status penampil sesi. Data peninjauan sendiri hanya dapat dibaca.

- Tanda disimpan di `localStorage` browser untuk halaman sesi tersebut. OCR tidak menulis apa pun di samping JSONL sesi, dan penampil sesi tidak menyediakan API untuk menulis.
- Tanda berlaku untuk satu sesi **dan satu browser**. Browser atau perangkat lain akan menampilkan sesi tanpa tanda. Menghapus penyimpanan browser untuk situs ini juga menghapus tanda.
- Meninjau ulang perubahan yang sama menghasilkan sesi baru yang dimulai tanpa tanda.

## Contoh penggunaan {#use-cases}

Penampil sesi mendukung tiga alur kerja berikut.

### “Mengapa model menyampaikan temuan ini?” {#why-did-the-model-say-that}

Buka komentar di keluaran terminal, cari kelompok yang memuat berkas itu di penampil sesi, lalu telusuri jalur `main_task`. Putaran yang menghasilkan komentar tersebut dapat ditemukan pada kartu yang bagian **Tool calls**-nya memuat `code_comment` terkait. Bagian Response menampilkan penalaran model. Untuk melihat persis prompt dan konteks yang dikirim, buka entri `llm_request` dengan nomor permintaan yang sama di transkrip JSONL: entri tugas grouping memuat pesan secara inline di kolom `messages`, sedangkan tipe tugas lainnya merujuknya melalui `message_refs` — selesaikan setiap ID terhadap entri `message_blob` di berkas yang sama.

### “Mengapa tidak ada komentar untuk berkas ini?” {#why-was-this-file-silent}

Berkas **tanpa komentar** hanya berarti peninjauan berhasil jika model *sengaja* memanggil `task_done`. Jika model memanggil `task_done` dan jalur tugas tidak memuat `code_comment`, peninjauan selesai tanpa temuan. Jika jalur berakhir dengan kartu error, artinya peninjauan gagal tanpa menghasilkan komentar. Laporkan sebagai peringatan.

### “Apa yang dipertahankan atau dibuang saat kompresi?” {#what-did-compression-keep-drop}

Jalur `memory_compression_task` menampilkan setiap putaran kompresi. Panel Response memuat ringkasannya. XML yang dirender dari zona kompresi yang menjadi masukan tersedia pada kolom `messages` di entri `llm_request` untuk putaran itu (untuk tugas non-grouping: `message_refs` + entri `message_blob`) dalam transkrip JSONL. Ini berguna saat menyelidiki laporan bahwa model melupakan konteks sebelumnya, karena Anda dapat melihat apakah detail tersebut terbuang saat kompresi.

## Tata letak penyimpanan di disk {#storage-layout-on-disk}

Penampil sesi membaca sesi dari lokasi berikut.

```
~/.opencodereview/sessions/
└── <path-encoded-repo-path>/
    └── <session-id>.jsonl
```

Setiap baris dalam berkas JSONL adalah satu peristiwa.

```json
{"type": "llm_request", "filePath": "src/foo.go", "taskType": "main_task", "request_no": 1, "messages": [{"role": "user", "content": "Review this diff…"}], "timestamp": "2026-06-02T10:15:23Z"}
{"type": "llm_response", "filePath": "src/foo.go", "taskType": "main_task", "model": "claude-sonnet-4-6", "content": "Found 2 issues…", "duration_ms": 8421, "usage": {"prompt_tokens": 12450, "completion_tokens": 320}}
{"type": "tool_call", "filePath": "src/foo.go", "tool_name": "file_read", "arguments": "{\"file_path\":\"src/foo.go\",\"start_line\":1,\"end_line\":50}", "result": "File: src/foo.go (Total lines: 220)\nIS_TRUNCATED: false\nLINE_RANGE: 1-50\n1|package foo…", "ok": true, "duration_ms": 14}
```

Agar berkas transkrip tetap kecil, sebagian besar entri `llm_request` tidak
mengulang daftar pesan lengkap, melainkan membawa `message_refs` — daftar ID
blob yang berurutan. Setiap pesan unik disimpan satu kali per sesi sebagai
entri `message_blob`:

```json
{"type": "message_blob", "uuid": "…", "parentUuid": "…", "sessionId": "…", "id": "a1b2c3d4e5f60718", "message": {"role": "user", "content": "Review this diff…"}}
{"type": "llm_request", "filePath": "src/foo.go", "taskType": "main_task", "request_no": 2, "message_refs": ["a1b2c3d4e5f60718", "9f8e7d6c5b4a3210"], "timestamp": "2026-06-02T10:16:01Z"}
```

Rekonstruksi permintaan dengan menyelesaikan setiap ID dalam `message_refs`
terhadap entri `message_blob` dengan `id` yang sama. Entri `llm_request` tugas
grouping (yang `taskType`-nya `grouping_task`) menyimpan pesannya secara inline
di `messages`.

`filePath` menyimpan **kunci kelompok**, yaitu satu path untuk kelompok dengan satu berkas, atau path berkas yang diurutkan dan digabung dengan koma jika beberapa berkas ditinjau bersama.

Baris hanya ditambahkan di akhir berkas. JSONL yang tidak lengkap berarti sesi terhenti saat berjalan, dan penampil sesi tetap menampilkan data yang tersedia.

Untuk mengosongkan ruang disk, hapus seluruh berkas sesi yang dipilih. Penampil sesi membuat ulang indeks saat menerima permintaan berikutnya.

## Privasi {#privacy}

Transkrip JSONL memuat **semua** data yang dikirim ke LLM dan diterima darinya, termasuk kode apa pun di dalam diff. Berkas ini sepenuhnya berada di perangkat Anda, di dalam `~/.opencodereview/`. OCR tidak mengunggahnya ke mana pun.

Jika peninjauan berisi kode yang sebaiknya tidak disimpan dalam jangka panjang, Anda dapat melakukan salah satu hal berikut.

- Hapus berkas sesi secara berkala, atau
- alihkan keluaran `--audience agent --format json` ke pipe sementara di CI dan jalankan OCR dengan `HOME` sementara agar JSONL tidak tersimpan permanen.

Eksportir OpenTelemetry beroperasi secara terpisah. Lihat [Telemetri](../telemetry/) untuk mengetahui cara agar isi prompt tidak masuk dalam trace yang diekspor.

## Kapan menggunakan alat lain {#when-the-viewer-is-not-the-right-tool}

- Untuk pemrosesan otomatis (CI atau dasbor), gunakan
  `ocr review --format json --audience agent`. Tampilan penampil sesi dibuat untuk dibaca manusia.
- Untuk mencari di banyak sesi, gunakan `jq` langsung pada berkas JSONL.
  Antarmuka penampil sesi belum menyediakan pencarian lintas sesi.

## Lihat juga {#see-also}

- [Arsitektur](../architecture/) — cara kerja kelima jenis tugas tersebut.
- [Alat](../tools/) — pemanggilan alat yang terlihat pada kartu `main_task`.
