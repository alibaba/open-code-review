---
title: Penampil Sesi
---

```bash
ocr viewer
```

Jika peramban tidak terbuka, buka URL yang ditampilkan (bawaan `http://localhost:5483`). Pilih repositori dan ID sesi, periksa cabang, berkas, dan penggunaan token. Tekan `Ctrl+C` untuk berhenti.

## Komentar tinjauan {#review-comments}

![Komentar tinjauan](/images/viewer-finding.png)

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

## Bandingkan dua tinjauan {#compare}

Pilih **Check** di samping sesi untuk membandingkannya dengan proses sebelumnya. Bandingkan cakupan yang sama.

Jika pemindaian berkas penuh tidak memiliki manifes eksekusi yang dikenali, cakupan berasal dari checkpoint yang selesai atau digunakan kembali dan belum dibatalkan oleh kegagalan dengan sidik jari yang sama. Tinjauan yang selesai tetap dihitung meski tidak menghasilkan temuan, begitu pula hasil yang digunakan kembali. Dalam sesi lama yang selesai tanpa catatan cakupan, temuan tanpa pasangan masuk ke Resolved. Dalam sesi yang belum selesai tanpa catatan cakupan, temuan itu masuk ke Not reviewed.

| Kelompok | Arti |
|---|---|
| New | Hanya peninjauan yang lebih baru yang melaporkannya. |
| Persisting | Kedua peninjauan melaporkannya. |
| Resolved | Hanya tinjauan sebelumnya yang melaporkannya, dan tinjauan yang lebih baru telah menuntaskan peninjauan berkas itu atau menggunakan kembali hasil sebelumnya. |
| Not reviewed | Hanya tinjauan sebelumnya yang melaporkannya, dan pada tinjauan yang lebih baru peninjauan berkas itu gagal, belum selesai, atau berada di luar cakupan. |

## Privasi {#privacy}

Rekaman sesi lokal bisa memuat kode, prompt, dan respons. Batasi akses ke direktori penyimpanan dan gunakan localhost kecuali jika ingin membagikan riwayat.

## Membuka browser {#opening-the-browser}

```bash
ocr viewer --open=never
```

`--open=auto` · `--open=always` · `--open=never`

> **Perlindungan terhadap DNS rebinding.** Penampil sesi memeriksa header `Host` berdasarkan daftar izin alamat loopback (`localhost`, `127.0.0.1`, `::1`). Alamat host spesifik tempat server mendengarkan (misalnya `--addr 192.168.1.10:5483`) otomatis masuk daftar. Alamat **wildcard** (`:3000`, `0.0.0.0`, `::`) tidak dimasukkan. Dalam kasus ini, mengakses antarmuka dari IP LAN atau nama host akan menghasilkan `forbidden host`. Agar server yang mendengarkan pada alamat wildcard dapat diakses, atur `OCR_VIEWER_ALLOWED_HOSTS` ke daftar nama host yang diizinkan, dengan pemisah koma (misalnya `OCR_VIEWER_ALLOWED_HOSTS=box.local,192.168.1.10`).

[Konfigurasi Lanjutan](../advanced-configuration/) · [Referensi CLI](../cli-reference/)
