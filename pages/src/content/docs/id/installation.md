---
title: Instalasi
sidebar:
  order: 4
---

Ada lima cara yang didukung untuk memasang CLI `ocr`.

## NPM (disarankan) {#npm-recommended}

#### Memasang {#install}

```bash
npm install -g @alibaba-group/open-code-review
```

Untuk memasang versi tertentu:

```bash
npm install -g @alibaba-group/open-code-review@<version>
```

#### Memperbarui {#updating}

Jika dipasang melalui NPM, `ocr` secara default memperbarui dirinya secara otomatis. Biner statis tidak menggunakan mekanisme ini. Setiap kali `ocr` dijalankan, skrip pembungkus diam-diam memeriksa versi terbaru di registry di latar belakang. Jika ada pembaruan, versi baru dipasang secara otomatis tanpa mengganggu peninjauan yang sedang berjalan. Secara default, pemeriksaan dilakukan dengan jeda 18 menit. Ubah jeda ini melalui `OCR_UPDATE_INTERVAL` dalam satuan menit.

Untuk memperbarui sesuai permintaan dan memverifikasi hasilnya, jalankan `ocr update`. Perintah ini hanya meningkatkan salinan npm tempat perintah `ocr` yang dipanggil berada; `OCR_NO_UPDATE` dan `OCR_UPDATE_INTERVAL` tetap hanya mengatur pemeriksaan latar belakang.

Untuk mematikan pembaruan otomatis, isi `OCR_NO_UPDATE` dengan nilai apa pun selain nilai kosong:

```bash
export OCR_NO_UPDATE=1
```

Pengaturan ini hanya menonaktifkan pemeriksaan pembaruan di latar belakang. Jika petunjuk pembaruan sudah tersimpan dalam cache, petunjuk itu masih dapat muncul.

#### Menghapus instalasi {#uninstalling}

```bash
npm uninstall -g @alibaba-group/open-code-review
```

## Homebrew (macOS / Linux)

```bash
brew install open-code-review
```

Formula ini memasang biner `ocr` yang dibangun dari kode sumber.

Untuk memperbaruinya:

```bash
brew upgrade open-code-review
```

Anda juga dapat menjalankan `ocr update`. Perintah ini meningkatkan instalasi Homebrew tempat perintah `ocr` yang dipanggil berada dan memverifikasi versi barunya melalui titik masuk yang sama.

## Skrip pemasangan (curl | sh) {#install-script-curl-sh}

Skrip ini mempermudah pengunduhan biner dari GitHub Releases dan memverifikasi checksum. Gunakan, misalnya, untuk image dasar CI atau mesin tanpa antarmuka grafis:

```bash
curl -fsSL https://open-codereview.ai/install.sh | sh
```

Skrip ini menggunakan tiga variabel lingkungan:

| Variabel | Default | Kegunaan |
|---|---|---|
| `OCR_INSTALL_DIR` | `/usr/local/bin` | Direktori tempat biner `ocr` dipasang. |
| `OCR_VERSION` | rilis terbaru | Tetapkan tag rilis tertentu, misalnya `v1.2.3`. |
| `OCR_GITHUB_MIRROR` | *(belum disetel)* | Unduh biner rilis dan checksum melalui domain mirror GitHub, misalnya `gh-proxy.com`. |

Skrip mendukung `darwin` dan `linux` pada `amd64` atau `arm64`.

#### Menggunakan mirror GitHub {#using-a-github-mirror}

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

Di Windows (PowerShell 5.1+), gunakan skrip pemasangan PowerShell:

```powershell
irm https://open-codereview.ai/install.ps1 | iex
```

Skrip ini menggunakan variabel `OCR_INSTALL_DIR`, `OCR_VERSION`, dan `OCR_GITHUB_MIRROR` yang sama. Setel melalui `$env:OCR_INSTALL_DIR`, `$env:OCR_VERSION`, atau `$env:OCR_GITHUB_MIRROR`. Lokasi pemasangan default adalah `%LOCALAPPDATA%\Programs\ocr`.

## Biner dari GitHub Releases {#github-release-binary}

Jika tidak ingin memasang Node.js, ambil biner statis langsung dari [halaman rilis](https://github.com/alibaba/open-code-review/releases):

```bash
# macOS (Apple Silicon)
curl -Lo ocr https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-darwin-arm64
chmod +x ocr && sudo mv ocr /usr/local/bin/ocr

# macOS (Intel)
curl -Lo ocr https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-darwin-amd64
chmod +x ocr && sudo mv ocr /usr/local/bin/ocr

# Linux x86_64
curl -Lo ocr https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-linux-amd64
chmod +x ocr && sudo mv ocr /usr/local/bin/ocr

# Linux ARM64
curl -Lo ocr https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-linux-arm64
chmod +x ocr && sudo mv ocr /usr/local/bin/ocr

# Windows (AMD64)
curl -Lo ocr.exe https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-windows-amd64.exe

# Windows (ARM64)
curl -Lo ocr.exe https://github.com/alibaba/open-code-review/releases/latest/download/opencodereview-windows-arm64.exe
```

Setiap rilis juga menyertakan `sha256sum.txt` di samping biner agar Anda dapat memeriksa integritasnya:

```bash
curl -LO https://github.com/alibaba/open-code-review/releases/latest/download/sha256sum.txt
shasum -a 256 -c sha256sum.txt --ignore-missing
```

## Membangun dari kode sumber {#build-from-source}

Cara ini hanya diperlukan jika Anda mengembangkan OCR atau menggunakan platform yang belum memiliki biner siap pakai.

#### Prasyarat {#prerequisites}

- [Go ≥ 1.26.10](https://go.dev/dl/)
- [Git](https://git-scm.com/)
- [Make](https://www.gnu.org/software/make/)

#### Membangun biner {#build}

```bash
git clone https://github.com/alibaba/open-code-review.git
cd open-code-review
make build              # writes dist/opencodereview (dist/opencodereview.exe on Windows)
sudo cp dist/opencodereview /usr/local/bin/ocr
```

#### Membangun untuk platform lain {#build-for-another-platform}

```bash
make build-linux-amd64
make build-linux-arm64
make build-darwin-amd64
make build-darwin-arm64
make build-windows-amd64   # Windows (x86_64)
make build-windows-arm64   # Windows (ARM64)
make build-all          # all six at once
make sha256sum          # also produce sha256sum.txt
```

`make dist` menjalankan `clean → build-all → sha256sum` dan menulis berkas `VERSION` di samping biner. Pipeline rilis menjalankan urutan yang sama.

#### Menjalankan pengujian {#run-tests}

```bash
make test               # LC_ALL=C go test -v -race -count=1 ./...
```

## Memeriksa pemasangan {#verifying-the-install}

Apa pun cara pemasangannya, jalankan:

```bash
ocr version             # prints version + git commit + build date
ocr --help              # top-level usage
ocr review --help       # full review-command flag list
```

Jika muncul kesalahan “command not found”, pastikan lokasi pemasangan tercantum di `$PATH`:

```bash
which ocr
echo $PATH
```

## Mengaktifkan pelengkapan otomatis shell (opsional) {#enable-shell-completion-optional}

`ocr` mendukung pelengkapan dengan Tab untuk bash, zsh, fish, dan PowerShell.

```bash
# bash
source <(ocr completion bash)

# zsh
ocr completion zsh > "${fpath[1]}/_ocr"
```

Lihat [Referensi CLI](../cli-reference/#ocr-completion) untuk petunjuk penyiapan fish dan PowerShell serta cara mengaktifkannya secara permanen.


## Lokasi penyimpanan status OCR {#where-ocr-stores-state}

CLI menggunakan `~/.opencodereview` jika `OCR_HOME` kosong atau belum disetel. Untuk menggunakan direktori lain, isi `OCR_HOME` dengan path absolut sebelum menjalankan OCR. Di macOS atau Linux, misalnya, jalankan `export OCR_HOME=/data/ocr`. Pada tabel, `<storage>` adalah direktori CLI yang dipilih. Status pembaruan npm dan aturan proyek tetap berada di lokasi masing-masing.

Data yang sudah ada tidak dipindahkan secara otomatis. Agar data tetap tersedia, salin konfigurasi dan sesi ke direktori baru sebelum beralih.

| Path | Isi |
|---|---|
| `<storage>/config.json` | Endpoint LLM, bahasa, dan konfigurasi telemetri (dikelola dengan `ocr config set`). |
| `<storage>/rule.json` | Aturan peninjauan global opsional. |
| `<storage>/sessions/<encoded-repo-path>/<session-id>.jsonl` | Transkrip JSONL yang ditulis secara streaming untuk setiap sesi peninjauan dan digunakan oleh `ocr viewer`. |
| `~/.opencodereview/{last-update-check,update.lock,update-available}` | Status pemeriksaan pembaruan di latar belakang oleh skrip pembungkus NPM. Skrip ini memeriksa rilis yang lebih baru, secara default sekitar setiap 18 menit, lalu menampilkan petunjuk pembaruan. Matikan pemeriksaan di latar belakang dengan `OCR_NO_UPDATE=1` atau atur jedanya melalui `OCR_UPDATE_INTERVAL` dalam satuan menit. Biner statis tidak menulis status ini. |
| `<repo>/.opencodereview/rule.json` | Aturan peninjauan opsional per proyek. Berkas ini aman disertakan dalam commit. |

## Lihat Juga {#see-also}

- [Mulai Cepat](../quickstart/) — konfigurasikan LLM dan jalankan peninjauan pertama.
- [Konfigurasi](../configuration/) — semua variabel lingkungan dan kunci konfigurasi yang digunakan OCR.
- [Kontribusi](../contributing/) — bangun dari kode sumber, jalankan pengujian, dan kembangkan OCR.
