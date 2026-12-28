---
title: Instalasi
---

Git 2.41+ · macOS / Linux / Windows

## NPM (disarankan) {#npm-recommended}

```bash
npm install -g @alibaba-group/open-code-review
```

Untuk memasang versi tertentu:

```bash
npm install -g @alibaba-group/open-code-review@<version>
```

## Homebrew (macOS / Linux)

```bash
brew install open-code-review
```

## Skrip pemasangan (curl | sh) {#install-script-curl-sh}

macOS / Linux (amd64, arm64)

```bash
curl -fsSL https://open-codereview.ai/install.sh | sh
```

Di Windows (PowerShell 5.1+), gunakan skrip pemasangan PowerShell:

```powershell
irm https://open-codereview.ai/install.ps1 | iex
```

Skrip ini menggunakan variabel `OCR_INSTALL_DIR`, `OCR_VERSION`, dan `OCR_GITHUB_MIRROR` yang sama. Setel melalui `$env:OCR_INSTALL_DIR`, `$env:OCR_VERSION`, atau `$env:OCR_GITHUB_MIRROR`. Lokasi pemasangan default adalah `%LOCALAPPDATA%\Programs\ocr`.

<details>
<summary>Menggunakan mirror GitHub</summary>

| Variabel | Default | Kegunaan |
|---|---|---|
| `OCR_INSTALL_DIR` | `/usr/local/bin` | Direktori tempat biner `ocr` dipasang. |
| `OCR_VERSION` | rilis terbaru | Tetapkan tag rilis tertentu, misalnya `v1.2.3`. |
| `OCR_GITHUB_MIRROR` | *(belum disetel)* | Unduh biner rilis dan checksum melalui domain mirror GitHub, misalnya `gh-proxy.com`. |

Di wilayah dengan koneksi lambat ke GitHub, isi `OCR_GITHUB_MIRROR` dengan domain mirror untuk mengunduh biner rilis dan checksum melalui domain tersebut:

```bash
export OCR_GITHUB_MIRROR='YOUR_MIRROR_DOMAIN'
```

Gunakan nama domain saja, tanpa skema `https://` atau garis miring di akhir (gunakan `gh-proxy.com`, hindari `https://gh-proxy.com/`). Mirror ini ditambahkan sebagai *awalan path*, sehingga biner diambil dari `https://<mirror>/github.com/alibaba/open-code-review/releases/download/<version>/…`. Mirror yang mengganti domain, misalnya mengubah `github.com` menjadi `hub.example.org`, tidak cocok dengan format ini. Gunakan mirror dengan awalan path.

Mirror melayani biner rilis dan checksum `sha256sum.txt`. Penentuan versi saat `OCR_VERSION` belum disetel tetap memakai API GitHub secara langsung. Tetapkan versi untuk melewati penentuan versi sepenuhnya:

```bash
export OCR_VERSION='v1.2.3'
```

> **Catatan keamanan:** Mirror adalah layanan pihak ketiga. Ketika `OCR_GITHUB_MIRROR` disetel, biner dan `sha256sum.txt` sama-sama diunduh dari sana. Mirror berbahaya dapat menyajikan biner yang sudah diubah beserta checksum yang cocok, sehingga jaminan integritas tidak berlaku dalam mode mirror. Jika mirror tidak dapat dipercaya, verifikasi berkas unduhan dengan `sha256sum.txt` resmi pada [halaman rilis](https://github.com/alibaba/open-code-review/releases).

</details>

## Biner dari GitHub Releases {#github-release-binary}

[GitHub Releases](https://github.com/alibaba/open-code-review/releases) — Unduh biner sesuai OS dan CPU beserta `sha256sum.txt`. Verifikasi checksum dengan nama asli, lalu ubah menjadi `ocr` (`ocr.exe` di Windows). Di macOS dan Linux, beri izin eksekusi dan letakkan di `PATH`.

## Memeriksa pemasangan {#verifying-the-install}

```bash
ocr version
ocr review --help
```

[Mengaktifkan pelengkapan otomatis shell (opsional)](../cli-reference/#ocr-completion)

## Membangun dari kode sumber {#build-from-source}

[Panduan Kontribusi](../contributing/)

## Memperbarui {#updating}

Jika dipasang melalui NPM, `ocr` secara default memperbarui dirinya secara otomatis. Biner statis tidak menggunakan mekanisme ini. Setiap kali `ocr` dijalankan, skrip pembungkus diam-diam memeriksa versi terbaru di registry di latar belakang. Jika ada pembaruan, versi baru dipasang secara otomatis tanpa mengganggu peninjauan yang sedang berjalan. Secara default, pemeriksaan dilakukan dengan jeda 18 menit. Ubah jeda ini melalui `OCR_UPDATE_INTERVAL` dalam satuan menit.

Untuk mematikan pembaruan otomatis, isi `OCR_NO_UPDATE` dengan nilai apa pun selain nilai kosong:

```bash
export OCR_NO_UPDATE=1
```

Pengaturan ini hanya menonaktifkan pemeriksaan pembaruan di latar belakang. Jika petunjuk pembaruan sudah tersimpan dalam cache, petunjuk itu masih dapat muncul.

```bash
brew upgrade open-code-review
```

## Menghapus instalasi {#uninstalling}

```bash
npm uninstall -g @alibaba-group/open-code-review
```

```bash
brew uninstall open-code-review
```

[Mulai Cepat](../quickstart/) · [Konfigurasi Model](../configuration/) · [Konfigurasi Lanjutan](../advanced-configuration/) · [FAQ](../faq/)
