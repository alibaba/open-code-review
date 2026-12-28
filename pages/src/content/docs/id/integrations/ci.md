---
title: CI/CD
sidebar:
  order: 4
---

Jalankan OCR pada setiap pull request atau merge request. Repositori upstream menyediakan dua pipeline siap pakai yang bisa Anda salin dan konfigurasikan, masing-masing untuk GitHub Actions dan GitLab CI. Keduanya membungkus perintah utama yang dijelaskan dalam [Referensi CLI](/docs/cli-reference#json).

## Cara kerja integrasi CI/CD {#how-ci-cd-integration-works}

Contoh GitHub Actions dan GitLab CI di bawah menerapkan pola yang sama.

1. **Picu pekerjaan dari peristiwa PR atau MR.** Pekerjaan dimulai saat pull request dibuat, merge request diperbarui, atau seseorang menulis komentar `/open-code-review` untuk menjalankannya secara manual.
2. **Pasang `ocr` di runner**, biasanya dengan `npm install -g @alibaba-group/open-code-review`. Runner bersifat sementara, jadi pemasangan dilakukan setiap kali pekerjaan dijalankan.
3. **Konfigurasikan LLM** dari secret CI dengan `ocr config set` (endpoint, token, model). Runner tidak memiliki `~/.opencodereview` yang tersimpan untuk digunakan sebagai cadangan.
4. **Jalankan peninjauan dalam mode rentang** dengan keluaran yang dapat dibaca program. Stdout hanya memuat hasil JSON.

   ```bash
   ocr review \
     --from "origin/<base-branch>" \
     --to "origin/<head-branch>" \
     --format json \
     --audience agent
   ```

   `--format json` menghasilkan data yang dapat diurai. `--audience agent`
   menyembunyikan baris progres. Lihat [Keluaran JSON](/docs/cli-reference#json) untuk mengetahui struktur yang digunakan semua contoh.
5. **Urai JSON** dan periksa setiap elemen di `comments[]`.
6. **Kirim komentar kembali** ke PR atau MR melalui API peninjauan platform. Temuan tanpa informasi baris yang valid, seperti temuan di tingkat berkas, digabungkan ke komentar ringkasan dan tidak dikirim sebagai komentar sebaris. Jika API untuk mengirim komentar sebaris secara sekaligus menolak permintaan, tahap pengiriman juga dapat menggunakan komentar ringkasan biasa.

Ada dua jenis kredensial yang selalu diperlukan. OCR memakai **kredensial LLM** untuk menghasilkan temuan. Tahap pengiriman komentar memakai **token dengan akses tulis ke PR atau MR**. Contoh GitHub memperoleh token tersebut secara otomatis melalui `GITHUB_TOKEN`. GitLab menyarankan `GITLAB_API_TOKEN` yang disetel secara eksplisit. Untuk MR dari fork, token bawaan `CI_JOB_TOKEN` digunakan sebagai cadangan dan bisa mengirim diskusi melalui `/discussions`. Gunakan token khusus agar proses lebih andal.

## GitHub Actions {#github-actions}

Alur kerja upstream tersedia di
[`examples/github_actions/ocr-review.yml`](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/ocr-review.yml).

### Cara kerja {#github-actions-what-it-does}

- Berjalan ketika ada peristiwa `pull_request_target` (`opened`, `synchronize`, `reopened`) **dan** peristiwa `issue_comment` yang isi komentarnya diawali `/open-code-review` atau `@open-code-review`. Melalui peristiwa komentar, peninjau dapat menjalankan OCR kembali saat diperlukan.
  ([`pull_request_target`](https://docs.github.com/en/actions/reference/security/securely-using-pull_request_target) digunakan sebagai pengganti `pull_request` agar secret tetap tersedia untuk PR dari fork. OCR hanya membaca diff dan tidak menjalankan kode dari PR.)
- Memasang OCR dengan `npm install -g @alibaba-group/open-code-review`, menulis konfigurasi dengan `ocr config set`, lalu menjalankan perintah utama dalam mode rentang branch.
- Mengurai hasil JSON dan mengirim tiap temuan sebagai komentar tinjauan sebaris melalui GitHub Pull Request Review API. Komentar tanpa informasi baris digabungkan ke ringkasan. Jika pengiriman sekaligus gagal, alur kerja mengirim komentar satu per satu dan mencantumkan statistik di komentar ringkasan.

### Pemasangan {#github-actions-install}

Salin alur kerja ke repositori Anda.

```bash
mkdir -p .github/workflows
curl -o .github/workflows/ocr-review.yml \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/examples/github_actions/ocr-review.yml
```

Mulai [2 Desember 2026](https://github.blog/changelog/2026-11-02-pull_request_target-blocked-by-default-december-2/), GitHub memblokir `pull_request_target` secara default pada repositori publik yang dihostingnya, kecuali ada kebijakan peristiwa Actions yang secara eksplisit mengizinkannya. Agar OCR tetap berjalan otomatis saat PR dibuka, diperbarui, atau dibuka kembali, buka **Settings → Actions → Policies** di repositori dan [buat atau perbarui kebijakan untuk alur kerja tersebut](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution#creating-a-workflow-execution-policy).

- Untuk kebijakan baru, klik **Add target** di bawah **Target workflows**, lalu tentukan `.github/workflows/ocr-review.yml`.
- Di **Restrict events**, izinkan `pull_request_target` untuk peninjauan otomatis dan `issue_comment` untuk peninjauan ulang melalui komentar.
- Atur **Enforcement status** ke **Active** dan simpan kebijakannya.
- Catatan. Sebelum memperbarui kebijakan yang sudah ada, pastikan cakupannya hanya `.github/workflows/ocr-review.yml`.

### Secret dan variabel yang diperlukan {#required-secrets}

Di **Settings → Secrets and variables → Actions**, buka tab **Secrets** dan tambahkan dua secret berikut.

| Secret | Wajib | Keterangan |
|---|---|---|
| `OCR_LLM_URL` | Ya | Endpoint API LLM (misalnya `https://api.openai.com/v1/chat/completions`). |
| `OCR_LLM_AUTH_TOKEN` | Ya | Token autentikasi untuk API LLM. Action meneruskannya ke OCR melalui variabel lingkungan `OCR_LLM_TOKEN`. |

Di tab **Variables**, tambahkan dua variabel berikut. Alur kerja membaca keduanya dari `vars`, bukan `secrets`.

| Variabel | Wajib | Keterangan |
|---|---|---|
| `OCR_LLM_MODEL` | Ya | Nama model. Tidak ada nilai default. |
| `OCR_LLM_USE_ANTHROPIC` | Ya | Atur ke `true` untuk API Anthropic atau `false` untuk API yang kompatibel dengan OpenAI. |

`GITHUB_TOKEN` tersedia secara otomatis. Alur kerja mendeklarasikan izin `pull-requests: write` agar dapat mengirim komentar tinjauan.

> Saat mulai, alur kerja juga menjalankan
> `ocr config set llm.extra_body '{"thinking": {"type": "disabled"}}'`
> untuk menonaktifkan permintaan mode berpikir agar kompatibel dengan penyedia LLM yang tidak mendukung kolom tersebut.
> Hapus baris itu jika penyedia Anda memerlukan mode berpikir tetap aktif.

### Input action {#action-inputs}

Alur kerja upstream mendelegasikan peninjauan ke composite action yang dapat digunakan kembali
([`action.yml`](https://github.com/alibaba/open-code-review/blob/main/action.yml))
melalui `uses: alibaba/open-code-review@main`. Selain kredensial di atas, masukkan pengaturan peninjauan berikut di bawah `with:` pada langkah yang menjalankan action.

| Input | Default | Keterangan |
|---|---|---|
| `effort` | `''` | Tingkat kedalaman peninjauan untuk `ocr review --effort`, yaitu `low`, `medium`, atau `high` (huruf besar dan kecil dianggap sama). Jika kosong, CLI menggunakan nilai yang dikonfigurasi atau medium sebagai default. Memerlukan OCR v1.10.0 atau lebih baru. Action langsung berhenti dengan pesan error yang jelas pada versi lama. |
| `max_tokens_budget` | `''` | Batas total token (masukan + keluaran) untuk `ocr review --max-tokens-budget`. Nilai kosong atau `'0'` berarti tanpa batas. Batas diperiksa sebelum setiap putaran LLM. Subtugas yang sudah melampaui batas mendapat satu putaran terakhir untuk menyerahkan temuan, dan tidak ada subtugas lain yang dimulai. Berkas yang melampaui anggaran dan yang dilewati dilaporkan sebagai `failed(budget)`. Peninjauan parsial yang hanya terkendala anggaran dan masih memiliki cakupan yang dapat digunakan keluar dengan kode 0. Kegagalan operasional (seperti batas waktu atau error penyedia) dan peninjauan yang gagal sepenuhnya (meski hanya karena anggaran) keluar dengan kode bukan nol. CLI mengeluarkan hasil yang tersedia. Action mencoba menerbitkan laporan sebelum mengembalikan kode keluar yang sama. |
| `llm_reasoning_effort` | `''` | Kedalaman penalaran untuk model dengan kolom permintaan `reasoning_effort` yang dapat diatur (misalnya GLM-5.x dan model penalaran OpenAI). Nilainya `minimal`, `low`, `medium`, `high`, atau `max` (huruf besar dan kecil dianggap sama). Nilai ini digabungkan ke isi permintaan melalui `llm_extra_body`, sehingga berfungsi pada setiap versi CLI yang telah diterbitkan. Kunci `reasoning_effort` yang didefinisikan langsung dalam `llm_extra_body` didahulukan. Jika kosong (default), nilai ini tidak dikirim. Hanya berlaku pada protokol yang kompatibel dengan OpenAI. API Anthropic menolak kolom yang tidak dikenal dalam isi permintaan, sehingga action langsung berhenti pada protokol tersebut. Untuk mengatur mode berpikir Anthropic, gunakan kunci eksplisit di `llm_extra_body`. |
| `stream_progress` | `'false'` | `'true'` menampilkan progres `[ocr]` secara langsung di log alur kerja (mode audiens manusia di stderr). Jika tidak aktif, progres tidak ditampilkan sampai proses selesai. Opsi ini hanya mengatur tampilan. Stderr tetap disimpan ke berkas untuk keperluan artefak dan pengiriman komentar. |

```yaml
- uses: alibaba/open-code-review@main
  with:
    llm_url: ${{ secrets.OCR_LLM_URL }}
    llm_auth_token: ${{ secrets.OCR_LLM_AUTH_TOKEN }}
    llm_model: ${{ vars.OCR_LLM_MODEL }}
    llm_use_anthropic: ${{ vars.OCR_LLM_USE_ANTHROPIC }}
    effort: high
    max_tokens_budget: '10000000'
    llm_reasoning_effort: low
    stream_progress: 'true'
```

Lihat [`action.yml`](https://github.com/alibaba/open-code-review/blob/main/action.yml)
untuk daftar input lengkap, termasuk mode pengiriman (`sticky_summary`, `incremental`), penyaluran temuan menurut tingkat keparahan atau kategori, serta checkpoint yang digunakan lintas push.

### Penyesuaian {#github-actions-customization}

Ubah berkas alur kerja yang baru Anda salin (`.github/workflows/ocr-review.yml`) untuk menerapkan penyesuaian di bagian ini.

#### Konteks peninjauan {#github-actions-background-context}

`--background` adalah flag yang paling berpengaruh. Lihat
[Tips dan catatan penting](/docs/cli-reference#tips-gotchas).
Teruskan judul PR, terutama jika mengikuti konvensi semantik seperti `feat(auth): add OAuth2 support`.

```yaml
- name: Run OCR review
  env:
    PR_TITLE: ${{ github.event.pull_request.title }}
    BASE_REF: ${{ github.base_ref }}
    HEAD_REF: ${{ github.head_ref }}
  run: |
    ocr review \
      --background "$PR_TITLE" \
      --from "origin/$BASE_REF" \
      --to "origin/$HEAD_REF" \
      --format json --audience agent
```

Teruskan nilai yang berasal dari PR melalui `env:` dan hindari interpolasi `${{ }}` langsung ke `run:`. GitHub mengganti `${{ }}` dengan teks *sebelum* shell mengurai baris. Akibatnya, karakter khusus shell pada judul PR atau nama branch dapat membuat perintah dijalankan di runner Anda.

#### Aturan kustom {#custom-rules}

Teruskan berkas aturan khusus proyek dengan `--rule`.

```yaml
- name: Run OCR review
  env:
    BASE_REF: ${{ github.base_ref }}
    HEAD_REF: ${{ github.head_ref }}
  run: |
    ocr review --rule ./my-rules.json \
      --from "origin/$BASE_REF" \
      --to "origin/$HEAD_REF"
```

Lihat [Aturan Peninjauan](../../review-rules/) untuk skemanya.

#### Konkurensi {#concurrency}

Secara default, delapan subagen berjalan secara paralel, satu per subtugas. Kurangi jumlahnya pada PR besar agar tidak melampaui batas laju penyedia LLM Anda.

```yaml
- name: Run OCR review
  env:
    BASE_REF: ${{ github.base_ref }}
    HEAD_REF: ${{ github.head_ref }}
  run: |
    ocr review --concurrency 5 \
      --from "origin/$BASE_REF" \
      --to "origin/$HEAD_REF"
```

#### Pola pemicu {#trigger-pattern}

Secara default, alur kerja meninjau PR saat dibuka, saat ada commit baru yang di-push, dan saat PR dibuka kembali. Agar peninjauan juga berjalan saat draf PR ditandai siap ditinjau, tambahkan `ready_for_review` ke `on.pull_request_target.types`.

```yaml
on:
  pull_request_target:
    types: [opened, synchronize, reopened, ready_for_review]
  issue_comment:
    types: [created]
```

Untuk mengganti pemicu komentar dari `/open-code-review` menjadi `/review`, ubah kata kunci tersebut di `concurrency.group` dan `jobs.code-review.if`. Pertahankan pemeriksaan jenis pengguna, hubungan penulis komentar dengan repositori, dan `github.event.issue.pull_request` agar hanya pengguna yang berwenang yang dapat memicu peninjauan ulang melalui komentar pada PR.

#### Mengunci versi OCR {#github-actions-pin-the-ocr-version}

Secara default, alur kerja memasang versi terbaru yang sudah diterbitkan. Gunakan contoh berikut untuk mengunci versinya.

```yaml
- name: Install OpenCodeReview
  run: npm install -g @alibaba-group/open-code-review@1.0.0
```

#### Mengirim komentar dengan identitas GitHub App {#post-under-a-github-app-identity}

Secara default, komentar tinjauan dikirim dari `github-actions[bot]`. Untuk mengirimnya dengan nama bot seperti `OpenCodeReview Bot`, ganti `GITHUB_TOKEN` dengan token instalasi GitHub App.

1. **Buat aplikasi** di *Settings → Developer settings → GitHub
   Apps → New GitHub App*. Nonaktifkan webhook karena tidak diperlukan untuk keperluan ini. Di *Repository permissions*, berikan izin berikut.
   - **Pull requests** — baca dan tulis
   - **Contents** — baca saja (untuk mengambil diff)
   - **Metadata** — baca saja (wajib)

2. **Buat kunci privat** dari halaman pengaturan aplikasi dan unduh berkas `.pem`. Catat **App ID** dari halaman yang sama.

3. **Pasang aplikasi** pada repositori yang ingin ditinjau dengan OCR.
   Installation ID muncul dalam URL setelah pemasangan. Misalnya, pada `https://github.com/settings/installations/12345`, ID-nya adalah `12345`.

4. **Tambahkan tiga secret** di *Settings → Secrets and variables →
   Actions*.

   | Secret | Nilai |
   |---|---|
   | `GITHUB_APP_ID` | App ID. |
   | `GITHUB_APP_PRIVATE_KEY` | Seluruh isi berkas `.pem`, termasuk baris `-----BEGIN RSA PRIVATE KEY-----` dan `-----END RSA PRIVATE KEY-----`. |
   | `GITHUB_APP_INSTALLATION_ID` | Installation ID. |

5. **Buat token dan gunakan** pada langkah pengiriman komentar.

   ```yaml
   - name: Get GitHub App Token
     id: app-token
     uses: actions/create-github-app-token@v1
     with:
       app-id: ${{ secrets.GITHUB_APP_ID }}
       private-key: ${{ secrets.GITHUB_APP_PRIVATE_KEY }}

   - name: Post review comments to PR
     uses: actions/github-script@v7
     with:
       github-token: ${{ steps.app-token.outputs.token }}
       script: |
         # ...existing post script...
   ```

Komentar tinjauan sekarang akan tampil atas nama aplikasi Anda, menggantikan identitas `github-actions[bot]`.

#### Mengunggah temuan ke GitHub Code Scanning (SARIF) {#upload-findings-to-github-code-scanning-sarif}

`--format sarif` menulis laporan
[SARIF 2.1.0](https://docs.oasis-open.org/sarif/sarif/v2.1.0/sarif-v2.1.0.html)
ke stdout. Arahkan keluaran ke berkas dan unggah dengan action CodeQL
`upload-sarif` agar temuan muncul di **Security → Code scanning**.

```yaml
- name: Run OCR review
  env:
    BASE_REF: ${{ github.base_ref }}
    HEAD_REF: ${{ github.head_ref }}
  run: |
    ocr review \
      --from "origin/$BASE_REF" \
      --to "origin/$HEAD_REF" \
      --format sarif --audience agent > results.sarif

- uses: github/codeql-action/upload-sarif@v3
  with:
    sarif_file: results.sarif
```

SARIF dapat dibaca program, sehingga OCR menyembunyikan baris progres pada stdout dan `results.sarif` hanya memuat laporan. `--preview` tidak mendukung `--format sarif`. Jalankan peninjauan penuh (atau `ocr scan`) untuk menghasilkan laporan.

### Pemecahan masalah {#github-actions-troubleshooting}

| Gejala | Penyebab atau solusi |
|---|---|
| `Cannot find merge-base` | Langkah checkout menggunakan clone dangkal, sedangkan peninjauan mode rentang membutuhkan riwayat lengkap. Alur kerja upstream mengatur `fetch-depth: 0` pada `actions/checkout`. Pertahankan pengaturan ini jika Anda mengedit berkas. |
| `Failed to parse OCR output` | `OCR_LLM_URL` atau `OCR_LLM_AUTH_TOKEN` belum diatur atau salah. Periksa kembali nilainya di *Settings → Secrets and variables → Actions*. |
| Komentar tinjauan muncul di baris yang keliru | Biasanya diff berubah antara saat peninjauan dimulai dan saat komentar dikirim. Skrip pengiriman akan menggunakan komentar issue biasa sebagai cadangan. Anda tidak perlu melakukan apa pun. |

> **Catatan.** Variabel lingkungan `OCR_DEBUG` **belum diimplementasikan** di OCR, jadi pengaturan `OCR_DEBUG: "1"` tidak berpengaruh. Variabel ini disebutkan di sini jika fiturnya ditambahkan nanti. Untuk mendapatkan laporan mentah dan stderr, unduh artefak alur kerja atau jalankan `ocr review` secara lokal.

## GitLab CI {#gitlab-ci}

Pipeline upstream tersedia di
[`examples/gitlab_ci/.gitlab-ci.yml`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/.gitlab-ci.yml).

### Cara kerja {#gitlab-ci-what-it-does}

- Berjalan pada peristiwa `merge_requests` (semua peristiwa MR, termasuk pembuatan, pembaruan, dan pembukaan kembali).
- Berjalan pada image `node:24.22.1-trixie`, memasang OCR, mengonfigurasikannya lewat `ocr config set`, lalu menjalankan perintah utama dalam mode diff MR.
- Mengurai hasil JSON dengan skrip Python yang tertanam dalam pipeline dan mengirim setiap temuan sebagai GitLab Discussion sebaris pada diff. Skrip memakai endpoint `versions` MR untuk menentukan `base_sha` / `start_sha` / `head_sha` agar penempatan komentar akurat. Komentar yang tidak dapat dikirim sebaris dikirim sebagai catatan MR biasa, dan pekerjaan diakhiri dengan catatan ringkasan.

### Pemasangan {#gitlab-ci-install}

Salin pipeline ke root repositori.

```bash
curl -o .gitlab-ci.yml \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/examples/gitlab_ci/.gitlab-ci.yml
```

Jika sudah memiliki `.gitlab-ci.yml` dan ingin tetap memakainya, salin contoh pipeline ke path lain dan muat dengan `include:`.

```yaml
include:
  - local: 'ci/ocr-review.gitlab-ci.yml'
```

### Variabel CI/CD yang diperlukan {#required-ci-cd-variables}

Atur di **Settings → CI/CD → Variables**.

| Variabel | Wajib | Disamarkan | Keterangan |
|---|---|---|---|
| `OCR_LLM_URL` | Ya | Tidak | URL endpoint API LLM. |
| `OCR_LLM_AUTH_TOKEN` | Ya | Ya | Token autentikasi API. Variabel CI ini diteruskan ke `ocr config set llm.auth_token`. (Variabel lingkungan yang dibaca langsung oleh OCR adalah `OCR_LLM_TOKEN`, bukan `OCR_LLM_AUTH_TOKEN`.) |
| `OCR_LLM_MODEL` | Ya | Tidak | Nama model. Pipeline berhenti jika variabel ini tidak diisi. |
| `GITLAB_API_TOKEN` | Tidak | Ya | Token akses proyek, pribadi, atau grup dengan cakupan `api`. Jika tidak tersedia, misalnya untuk MR dari fork, pipeline memakai `CI_JOB_TOKEN` bawaan sebagai cadangan. Gunakan `GITLAB_API_TOKEN` khusus agar proses lebih andal. |

> GitLab menolak variabel yang lebih pendek dari 8 karakter, sehingga
> `llm.use_anthropic` ditetapkan ke `false` langsung di dalam pipeline. Untuk menggunakan model Anthropic Claude, edit skripnya secara langsung.

> Saat mulai, pipeline juga menjalankan
> `ocr config set llm.extra_body '{"thinking": {"type": "disabled"}}'`
> untuk menonaktifkan permintaan mode berpikir agar kompatibel dengan penyedia LLM yang tidak mendukung kolom tersebut.
> Hapus baris itu jika penyedia Anda memerlukan mode berpikir tetap aktif.

> **Kiat memberi nama bot.** Untuk Project Access Token dan Group Access Token, **nama** tokenlah yang muncul di samping diskusi MR. Menamai token `OpenCodeReview Bot` adalah cara cepat untuk memberi peninjau identitas khusus tanpa pengaturan tambahan. Ini praktis jika Anda tidak memerlukan akun layanan yang lebih permanen seperti yang dijelaskan di [Mengirim komentar dengan identitas akun layanan](#post-under-a-service-account-identity).

### Penyesuaian {#gitlab-ci-customization}

Ubah `.gitlab-ci.yml` yang baru Anda salin untuk menerapkan penyesuaian di bagian ini.

#### Konteks peninjauan {#gitlab-ci-background-context}

Teruskan judul MR ke `--background`, terutama jika mengikuti konvensi semantik seperti `feat(auth): add OAuth2 support`.

```yaml
script:
  - |
    ocr review \
      --background "$CI_MERGE_REQUEST_TITLE" \
      --from "origin/$CI_MERGE_REQUEST_TARGET_BRANCH_NAME" \
      --to "${CI_COMMIT_SHA}" \
      --format json --audience agent
```

#### Aturan kustom dan konkurensi {#custom-rules-and-concurrency}

Gunakan flag yang sama dengan contoh GitHub Actions. Teruskan `--rule` untuk berkas aturan khusus proyek, dan `--concurrency` untuk membatasi jumlah subagen paralel (default 8, satu per subtugas).

```yaml
script:
  - |
    ocr review --rule ./my-rules.json --concurrency 5 \
      --from "origin/$CI_MERGE_REQUEST_TARGET_BRANCH_NAME" \
      --to "${CI_COMMIT_SHA}"
```

Lihat [Aturan Peninjauan](../../review-rules/) untuk skema aturan.

#### Mengunci versi OCR {#gitlab-ci-pin-the-ocr-version}

```yaml
script:
  - npm install -g @alibaba-group/open-code-review@1.0.0
```

#### Menghindari peninjauan ulang setiap kali ada push {#avoid-re-reviewing-on-every-push}

`only: [merge_requests]` memicu pekerjaan pada **setiap** pembaruan MR. Pada MR yang berlangsung lama, ini dapat menghabiskan banyak token LLM. GitLab tidak menyediakan peristiwa khusus untuk pembuatan MR saja. Cara yang disarankan adalah memeriksa apakah sudah ada catatan OCR sebelum menjalankan peninjauan dan melewatinya jika catatan ditemukan. Ganti pemanggilan `ocr review` dengan pembungkus Python.

```python
import json, os, sys, urllib.request

GITLAB_URL = os.environ.get("CI_SERVER_URL", "https://gitlab.com")
PROJECT_ID = os.environ["CI_PROJECT_ID"]
MR_IID     = os.environ["CI_MERGE_REQUEST_IID"]
API_TOKEN  = os.environ["GITLAB_API_TOKEN"]

url = (
    f"{GITLAB_URL}/api/v4/projects/{PROJECT_ID}"
    f"/merge_requests/{MR_IID}/notes?per_page=100"
)
req = urllib.request.Request(url, headers={"PRIVATE-TOKEN": API_TOKEN})
with urllib.request.urlopen(req) as resp:
    notes = json.loads(resp.read().decode())

if any("OpenCodeReview" in n.get("body", "") for n in notes):
    print("OCR already reviewed this MR. Skipping to save tokens.")
    sys.exit(0)

# ...otherwise call `ocr review ...` as usual, write the JSON, then run post_review.py.
# Exit with the review's non-zero status, or the poster's status when it passed.
```

Jalankan `post_review.py` dari pembungkus setelah peninjauan, lalu hapus langkah pengiriman terpisah dari template. Peninjauan yang dilewati tidak menulis hasil. `post_review.py` keluar dengan kode bukan nol jika hasil tidak ditemukan, jadi langkah pengiriman terpisah akan gagal pada setiap push ke MR yang sudah ditinjau. Pertahankan kedua status. Gunakan kode keluar peninjauan jika bukan nol, atau kode keluar dari langkah pengiriman jika peninjauan berhasil. Jika peninjauan dilewati, laporan dotenv tidak dibuat. Pekerjaan berikutnya tidak boleh mengasumsikan bahwa variabel `OCR_COMMENTS_*` atau `OCR_SUMMARY_URL` tersedia.

Untuk memaksa peninjauan ulang, hapus catatan OCR sebelumnya dari MR. Pipeline berikutnya akan berjalan karena tidak menemukan catatan OCR.

#### GitLab yang dihosting sendiri {#self-hosted-gitlab}

Tidak perlu mengubah kode. Skrip pengiriman membaca `CI_SERVER_URL`, yang otomatis disetel GitLab pada setiap runner, sehingga dapat langsung terhubung ke instans Anda sendiri. Pastikan `GITLAB_API_TOKEN` diterbitkan oleh instans yang Anda host sendiri, bukan `gitlab.com`.

#### Mengirim komentar dengan identitas akun layanan {#post-under-a-service-account-identity}

Secara default, diskusi tinjauan muncul atas nama pengguna pemilik `GITLAB_API_TOKEN`. Untuk menggunakan nama bot seperti `OpenCodeReview Bot`, gunakan akun layanan dengan cakupan proyek.

1. **Buat akun layanan** di *Project → Settings → Service
   Accounts → New service account*. Nama yang Anda pilih (misalnya `OpenCodeReview Bot`) tampil di samping diskusi MR.

2. **Undang akun ke proyek** di *Settings → Members → Invite
   member*. Cari nama akun layanan, lalu beri peran `Developer` atau `Maintainer`. Keduanya memiliki izin yang diperlukan untuk mengirim diskusi.

3. **Buat token akses** di *Settings → Service Accounts → (akun) → Add new token*. Cakupan yang diperlukan adalah `api`. Segera salin token karena GitLab hanya menampilkannya sekali.

4. **Ganti nilai token** di *Settings → CI/CD → Variables*. Ganti nilai `GITLAB_API_TOKEN` dengan token akun layanan dan pertahankan nama variabelnya.

Diskusi sekarang dikirim atas nama akun layanan, bukan atas nama pengguna yang awalnya membuat token.

### Pemecahan masalah {#gitlab-ci-troubleshooting}

| Gejala | Penyebab atau solusi |
|---|---|
| `Cannot find merge-base` | Runner menggunakan clone dangkal. Pipeline upstream mengatur `GIT_DEPTH: 0` agar clone mencakup riwayat lengkap. Pertahankan pengaturan ini jika Anda mengedit berkas. |
| `API error 403` saat mengirim komentar | `GITLAB_API_TOKEN` tidak memiliki cakupan `api`, pemilik token bukan anggota proyek, atau pada GitLab yang dihosting sendiri, token diterbitkan oleh instans lain. Buat ulang token dengan cakupan `api` dan tambahkan kembali di *Settings → CI/CD → Variables*. |
| `Failed to parse OCR output` | `OCR_LLM_URL` atau `OCR_LLM_AUTH_TOKEN` salah. Periksa kembali nilainya di *Settings → CI/CD → Variables*. |
| Komentar sebaris muncul di baris yang keliru | GitLab mengharuskan SHA benar-benar cocok untuk diskusi sebaris. Skrip pengiriman mengambil metadata `versions` untuk mendapatkan `base_sha` / `start_sha` / `head_sha` yang tepat. Jika temuan tetap tidak dapat ditautkan ke baris, komentar dikirim sebagai catatan MR biasa. |

Pipeline menulis JSON mentah hasil peninjauan ke `/tmp/ocr-result.json` dan stderr ke `/tmp/ocr-stderr.log`. Tampilkan isi keduanya dalam langkah debug untuk memeriksa keluaran OCR.

```yaml
script:
  - cat /tmp/ocr-result.json
  - cat /tmp/ocr-stderr.log
```

## Lihat juga {#see-also}

- [Referensi CLI](/docs/cli-reference#json) — struktur keluaran JSON yang dibaca kedua pipeline, berguna jika Anda menulis skrip CI sendiri.
- [Konfigurasi](../../configuration/) — semua variabel lingkungan dan kunci konfigurasi yang dikenali OCR.
