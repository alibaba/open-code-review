---
title: Masuk dengan ChatGPT (Pratinjau)
---

OpenCodeReview dapat menggunakan kuota paket ChatGPT yang memenuhi syarat melalui Responses API publik OpenAI. Pratinjau opsional ini tersedia di CLI sumber terbuka. OpenCodeReview tidak mengenakan biaya langganan terpisah untuk fitur ini. OpenAI menentukan kelayakan akun, ruang kerja, wilayah, dan model.

Penyedia `chatgpt` menggunakan alur Masuk dengan ChatGPT yang didokumentasikan. Alur ini menjadi default untuk `ocr auth login`, `status`, dan `logout`. Anda tetap dapat menentukan `--provider chatgpt` secara eksplisit.

## Masuk dan pilih model {#sign-in-and-select-a-model}

```bash
ocr auth login --provider chatgpt
ocr config set provider chatgpt
ocr llm test
```

<details>
<summary>ocr llm models · extra_body</summary>

```bash
ocr llm models
ocr config set providers.chatgpt.model <model-slug>
```

Penyedia menerima model yang ditetapkan secara eksplisit meski tidak tercantum di katalog akun. Kolom `extra_body` yang diterima adalah `reasoning`, `text`, dan `prompt_cache_key`. Penggantian endpoint, protokol, dan kredensial ditolak.

</details>

Perintah katalog menampilkan saran model dan nama tampilannya untuk akun Anda, sesuai urutan dari server. Jika Anda belum mengonfigurasi model, penyedia memilih model pertama yang tampil dalam daftar. Slug model yang ditetapkan dalam konfigurasi atau melalui `--model` dikirim apa adanya ke OpenAI, sekalipun tidak tercantum dalam katalog. OpenAI menentukan apakah akun yang dipilih dapat menggunakan model tersebut. OpenCodeReview tidak menanamkan batasan model atau alias untuk penyedia ini.

Upaya penalaran di `extra_body` adalah parameter API. Flag `--effort` untuk peninjauan mengatur anggaran putaran peninjauan dan pemanggilan alat di OpenCodeReview.

Proses masuk membuka browser sistem dan hanya menerima koneksi di `127.0.0.1`. Gunakan `--no-browser` untuk mencetak URL lokal sekali pakai. CLI tidak pernah mencetak URL otorisasi yang memuat petunjuk dari token ID yang tersimpan. Pratinjau ini tidak mendukung autentikasi kode perangkat.

Pratinjau ini ditujukan untuk penggunaan lokal oleh satu orang dengan akun ChatGPT yang memenuhi syarat. Jangan gunakan untuk menjual kembali akses gabungan atau terkelola, menjalankan CI bersama dengan kredensial pribadi, atau sebagai cadangan untuk penagihan API. OpenAI menentukan kelayakan akun dan penggunaan. Dokumentasi ini tidak menjanjikan penghematan atau ketersediaan.

Jika Anda berhasil masuk tanpa mendapat izin penggunaan paket ChatGPT, OpenCodeReview menyimpan identitas akun dan melaporkan bahwa penggunaan paket dinonaktifkan. Untuk meminta tampilan persetujuan bagi pendaftaran aktif yang tersimpan, jalankan:

```bash
ocr auth login --provider chatgpt --enable-plan
# For another retained registration:
ocr auth login --provider chatgpt --enable-plan --account <saved-client-id>
```

Tindakan eksplisit ini mengirimkan `prompt=consent`, seluruh cakupan dan sumber daya yang diminta, serta ID klien dan host yang tersimpan. Tindakan ini tidak dapat digabungkan dengan `--new-account`. Masuk kembali seperti biasa tidak memaksa munculnya tampilan persetujuan. Inferensi tetap dinonaktifkan sampai izin yang dikembalikan mencakup penggunaan paket. Sebagai alternatif, Anda dapat mengonfigurasi penyedia berbasis kunci API. OpenCodeReview tidak berpindah jalur penagihan secara otomatis.

## Akun dan proses keluar {#accounts-and-sign-out}

```bash
ocr auth login --provider chatgpt --new-account
ocr auth status --provider chatgpt
ocr auth select <saved-client-id> --provider chatgpt
ocr auth login --provider chatgpt --account <saved-client-id>
ocr auth logout --provider chatgpt --account <saved-client-id>
```

Setiap ID klien yang diterbitkan tetap terhubung dengan penerbit dan subjek yang telah diverifikasi, meskipun beberapa pendaftaran menggunakan alamat email yang sama. Saat Anda masuk kembali, ID klien itu digunakan lagi. Jika pertukaran kode mengembalikan `invalid_grant`, proses masuk mengulang otorisasi satu kali menggunakan ID klien dari callback serta state, nonce, dan PKCE yang baru. Pendaftaran yang masih tertunda ini baru diaktifkan setelah identitas bertanda tangan tervalidasi. Jika percobaan kedua gagal, proses masuk berhenti dan kredensial lama tetap tersimpan.

Basis data kredensial berada di `~/.opencodereview/auth/chatgpt/accounts.json`. Berkas `host.json` terpisah menyimpan ID host yang stabil untuk instalasi ini. Penggantian berkas kredensial dilakukan secara atomik.

Di Unix, berkas kredensial menggunakan izin `0600` dan direktori penyimpanan menggunakan `0700` agar akses terbatas pada pemilik. Di Windows, akses mengikuti ACL yang diwariskan dari profil pengguna lokal. OpenCodeReview tidak menetapkan atau memverifikasi DACL. Di Windows, [`os.Chmod`](https://pkg.go.dev/os#Chmod) dari Go hanya mengubah atribut hanya-baca. Gunakan profil pengguna dengan ACL yang membatasi akses ke akun Anda, periksa izin sebelum masuk, dan hindari lokasi penyimpanan bersama atau yang bisa diakses banyak orang. Lokasi di bawah direktori profil pengguna belum menjamin akses privat.

Perubahan penyimpanan dan rotasi token penyegaran memakai kunci berkas sistem operasi yang sama. Otorisasi di browser berlangsung di luar kunci itu agar akun lain tetap dapat digunakan. Saat proses selesai, penyimpanan dimuat ulang dan revisi pendaftaran yang tersimpan diperiksa. Jika proses keluar, penyegaran, atau proses masuk lain selesai pada pendaftaran tersebut, hasil yang tertunda menjadi tidak berlaku. Perubahan pada akun lain tetap disimpan. Token akses diperbarui sebelum kedaluwarsa dengan token penyegaran yang dirotasi.

Jika proses penyegaran mengembalikan token baru tetapi verifikasi terhenti karena pembatalan atau kegagalan sementara saat mengambil kunci publik untuk verifikasi token ID, OCR menyimpan token yang sudah diterima. Jalankan kembali perintah semula. Permintaan berikutnya melanjutkan verifikasi, sekalipun CLI sempat dijalankan ulang.

Jika tanda tangan atau identitas pada token ID yang diperbarui tidak lolos validasi, OCR berhenti mencoba dan meminta Anda masuk lagi. Jalankan perintah yang ditampilkan pada pesan kesalahan menggunakan ID klien yang tersimpan:

```bash
ocr auth login --provider chatgpt --account <saved-client-id>
```

Kredensial yang ditolak diganti setelah Anda berhasil masuk.

Saat keluar, aplikasi mencoba mencabut sesi yang dapat diperbarui menggunakan token penyegaran terbaru, termasuk token pengganti yang masih menunggu verifikasi token ID. Proses ini menghapus token akses, token penyegaran, dan token ID serta mempertahankan pendaftaran akun dan ID host. Saat masuk lagi setelah keluar, aplikasi tidak menyertakan `id_token_hint`. Jika pencabutan di server tidak dapat dikonfirmasi, CLI melaporkan bahwa token lokal telah dihapus dan mengarahkan Anda untuk memutuskan koneksi aplikasi di pengaturan ChatGPT.

## Transport dan penggunaan {#transport-and-usage}

Penyedia ini hanya mengirim data ke `https://api.openai.com/v1/responses`. Penggantian endpoint, protokol, dan kredensial ditolak. Penyedia menggunakan streaming dengan `store: false`, mengirim riwayat lengkap, mengelompokkan fungsi lokal dalam namespace `ocr`, dan mempertahankan ID pemanggilan serta penalaran terenkripsi untuk giliran berikutnya. Hanya `response.completed` yang dianggap berhasil. Stream yang gagal, tidak lengkap, atau terputus akan menghentikan permintaan, termasuk jika kesalahan batas penggunaan diterima setelah keluaran mulai dikirim.

Kolom permintaan pratinjau dibatasi pada yang didukung OpenAI. `extra_body` menerima `reasoning`, `text`, dan `prompt_cache_key`. Kolom ini tidak dapat mengganti model, riwayat, alat, mode streaming, atau kebijakan penyimpanan. Data penggunaan mentah dari penyedia tetap tersedia dalam respons. Fitur perekaman mentah peninjauan yang sudah ada dapat diaktifkan untuk merekam stream tanpa menyertakan header kredensial.

**Menggunakan paket ChatGPT:** permintaan yang memenuhi syarat menggunakan paket ChatGPT akun yang dipilih. [Kelola penggunaan di pengaturan ChatGPT](https://chatgpt.com/settings/usage). Kesalahan batas penggunaan dapat menunjukkan batas paket secara keseluruhan atau batas khusus aplikasi. CLI tidak menebak kapan batas tersebut akan direset.

Lihat [ikhtisar SIWC untuk sumber terbuka](https://developers.openai.com/siwc/token-sharing-open-source), [kontrak proses masuk](https://developers.openai.com/siwc/token-sharing-open-source/sign-in), dan [batasan pratinjau](https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations) dari OpenAI untuk mengetahui persyaratan terbaru.

Lihat [Referensi CLI](../cli-reference/) untuk perintah `ocr auth` dan `ocr llm models` serta [Konfigurasi](../configuration/) untuk pengaturan penyedia.

<details>
<summary>OAuth / OpenID Connect</summary>

Alur OAuth meminta seluruh cakupan izin yang didokumentasikan oleh OpenID Connect dan OpenAI. `openid` memverifikasi identitas. `profile` dan `email` menyediakan klaim akun. `offline_access` memungkinkan penggunaan token penyegaran untuk memperbarui token akses saat Anda tidak aktif. `resource.invoke` mengizinkan pemanggilan sumber daya, sedangkan `chatgpt.tokens.use.direct` mengizinkan penggunaan langsung kuota paket ChatGPT. Pendaftaran dinamis pertama menyertakan `agent_name_hint=OpenCodeReview`. Alur ini tidak meminta izin konektor dan tidak menggunakan kembali pendaftaran klien Codex CLI. Cakupan yang diminta terbatas pada daftar resmi tersebut.

OpenAI menerbitkan pendaftaran klien saat Anda pertama kali masuk. OpenCodeReview menyimpan pendaftaran itu secara lokal untuk akun tersebut. Aplikasi mengirimkan nama aslinya sebagai petunjuk saat pendaftaran awal, menggunakan nama yang sama di setiap instalasi, dan tidak mengirimkan petunjuk itu saat Anda masuk kembali. Setiap kali Anda masuk, aplikasi juga mengirimkan `ext_agent_host_id` yang stabil dan tidak mengungkap detail instalasi lokal. Instalasi yang sama selalu menggunakan ID host yang sama.

Otorisasi menggunakan nilai state, nonce, dan PKCE yang baru. Nilai state pada callback diperiksa sebelum kode ditukarkan. Tanda tangan token ID diverifikasi dengan JWKS RSA milik penerbit. Penerbit, audiens, subjek, masa berlaku, dan nonce divalidasi sebelum identitas atau cakupan izin yang dikembalikan digunakan.

</details>
