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

- Tanda disimpan di `localStorage` browser untuk halaman sesi tersebut. Penampil sesi tidak pernah menulis ulang JSONL sesi dan tidak menyediakan API untuk menulis; berkas yang ditulisnya di server hanyalah berkas cache turunan daftar sesi yang dijelaskan di bawah.
- Tanda berlaku untuk satu sesi **dan satu browser**. Browser atau perangkat lain akan menampilkan sesi tanpa tanda. Menghapus penyimpanan browser untuk situs ini juga menghapus tanda.
- Meninjau ulang perubahan yang sama menghasilkan sesi baru yang dimulai tanpa tanda.

### Cache daftar sesi {#session-list-cache}

Membuka daftar sesi sebuah repositori dapat menulis berkas cache turunan ke direktori
sesi repositori tersebut (`<OCR_HOME>/sessions/<repositori>/`). Berkas itu menyimpan
ringkasan yang seharusnya dihitung ulang oleh daftar dengan mengurai jurnal, dan bukan
data peninjauan:

- `.ocr-viewer-v1.cache` adalah cuplikan ringkasan, dan
  `.ocr-viewer-v1.cache.guard` adalah berkas kunci kosong yang mengurutkan penerbitan
  cuplikan baru. Berkas `.ocr-viewer-v1.cache.tmp` hanya ada selama cuplikan baru
  ditulis. Menghapus salah satunya tidak menghilangkan peninjauan.
- Hanya jurnal yang stabil, sudah selesai, dan berukuran minimal 64 KiB yang memenuhi
  syarat. Jurnal yang masih ditulis, proses yang terhenti, atau berkas yang lebih kecil
  diurai ulang setiap kali daftar dibuka.
- Pembatalan cache berlaku sebisanya. Entri dipakai ulang selama sidik jari jurnalnya
  masih sama — perangkat dan identitas berkas, ukuran, waktu modifikasi dan waktu
  perubahan, serta checksum 512 bita pertama dan terakhir — lalu diurai ulang bila
  tidak. Suntingan yang hanya menyentuh bagian tengah jurnal besar hanya terdeteksi
  saat metadatanya berubah.
- Direktori sesi yang hanya-baca tetap berfungsi: daftar mengurai jurnal dan melewati
  penulisan cache.
- Untuk membangun ulang daftar yang kedaluwarsa, hapus hanya `.ocr-viewer-v1.cache`
  lalu buka kembali daftarnya. Biarkan `.ocr-viewer-v1.cache.guard`, jurnal `*.jsonl`,
  dan cache CLI terpisah `.ocr-list-v1.cache` tetap ada.

## Bandingkan dua tinjauan {#compare}

Pilih **Check** di samping sesi untuk membandingkannya dengan proses sebelumnya. Bandingkan cakupan yang sama. Jika proses kedua tidak memiliki catatan cakupan, temuan yang belum diperiksa ulang dapat terlihat sudah terselesaikan.

| Kelompok | Arti |
|---|---|
| New | Hanya peninjauan yang lebih baru yang melaporkannya. |
| Persisting | Kedua peninjauan melaporkannya. |
| Resolved | Hanya peninjauan sebelumnya yang melaporkannya, dan peninjauan yang lebih baru memang memeriksa berkas itu. |
| Not reviewed | Hanya peninjauan sebelumnya yang melaporkannya, dan peninjauan yang lebih baru tidak memeriksa berkas itu. Karena belum diperiksa ulang, temuan ini belum dianggap selesai. |

## Privasi {#privacy}

Rekaman sesi lokal bisa memuat kode, prompt, dan respons. Batasi akses ke direktori penyimpanan dan gunakan localhost kecuali jika ingin membagikan riwayat.

## Membuka browser {#opening-the-browser}

```bash
ocr viewer --open=never
```

`--open=auto` · `--open=always` · `--open=never`

> **Perlindungan terhadap DNS rebinding.** Penampil sesi memeriksa header `Host` berdasarkan daftar izin alamat loopback (`localhost`, `127.0.0.1`, `::1`). Alamat host spesifik tempat server mendengarkan (misalnya `--addr 192.168.1.10:5483`) otomatis masuk daftar. Alamat **wildcard** (`:3000`, `0.0.0.0`, `::`) tidak dimasukkan. Dalam kasus ini, mengakses antarmuka dari IP LAN atau nama host akan menghasilkan `forbidden host`. Agar server yang mendengarkan pada alamat wildcard dapat diakses, atur `OCR_VIEWER_ALLOWED_HOSTS` ke daftar nama host yang diizinkan, dengan pemisah koma (misalnya `OCR_VIEWER_ALLOWED_HOSTS=box.local,192.168.1.10`).

[Konfigurasi Lanjutan](../advanced-configuration/) · [Referensi CLI](../cli-reference/)
