---
title: CI/CD
---

Gunakan OCR untuk meninjau perubahan dalam pull request (PR) atau merge request (MR) dan menambahkan komentar pada baris terkait. Pilih platform Anda:

[GitHub Actions](#github-actions) · [GitLab CI](#gitlab-ci) · [Platform lain](#other-platforms)

## GitHub Actions {#github-actions}

### Memasang alur kerja {#github-setup}

Simpan [ocr-review.yml](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/ocr-review.yml) sebagai `.github/workflows/ocr-review.yml` di cabang bawaan. Pertahankan izin `contents: read` dan `pull-requests: write` agar alur kerja bisa membaca perubahan dan mengirim komentar.

Alur kerja berjalan pada peristiwa `pull_request_target` (`opened`, `synchronize`, `reopened`). Anggota, pemilik, atau kolaborator dapat memulai komentar PR dengan `/open-code-review` atau `@open-code-review` untuk menjalankannya kembali.

> `pull_request_target` dapat mengakses rahasia repositori bahkan untuk PR dari fork. Pertahankan checkout cabang dasar tepercaya serta pemeriksaan penulis komentar. Jangan jalankan kode PR yang tidak tepercaya dalam tugas ini.

### Konfigurasi model {#required-secrets}

**Settings → Secrets and variables → Actions**

| Lokasi | Nama | Nilai |
|---|---|---|
| Secrets | `OCR_LLM_URL` | Endpoint API model |
| Secrets | `OCR_LLM_AUTH_TOKEN` | Token API |
| Variables | `OCR_LLM_MODEL` | ID model |
| Variables | `OCR_LLM_USE_ANTHROPIC` | `true`: Anthropic Messages · `false`: OpenAI Chat Completions |

Buka PR berisi sedikit perubahan kode. Periksa hasil **OpenCodeReview PR Review** di Actions, lalu lihat ringkasan dan komentar pada baris kode di PR.

### Input Action {#action-inputs}

Tambahkan input yang dibutuhkan ke blok `with:` yang ada di `alibaba/open-code-review@main`. Pertahankan konfigurasi model, `base_ref`, dan `head_sha` agar tinjauan dari komentar memakai commit yang benar.

```yaml
language: English
effort: medium
review_concurrency: '4'
stream_progress: 'true'
```

| Input | Kegunaan |
|---|---|
| `ocr_version` | Versi CLI, bukan referensi Action. Bawaan `latest`. Gunakan rilis stabil ≥ 1.9.6. |
| `effort` | Tingkat tinjauan: `low` / `medium` / `high` · CLI ≥ 1.10.0 |
| `max_tokens_budget` | Batas lunak total token masukan dan keluaran. `0` berarti tak terbatas. Periksa cakupan jika anggaran habis. |
| `stream_progress` | Tampilkan progres di log tugas. `true` → CLI ≥ 1.9.8 |
| `background` | [Konteks tinjauan ini](../../reviewing-requirements/) |
| `rule` | [Jalur berkas aturan](../../review-rules/) |
| `llm_protocol` | `anthropic` / `openai` / `openai-responses` (menggantikan `llm_use_anthropic`) |
| `llm_reasoning_effort` | `minimal` / `low` / `medium` / `high` / `max` · Hanya protokol yang kompatibel dengan OpenAI. `reasoning_effort` dalam `llm_extra_body` diutamakan. |
| `github_token` | Secara bawaan, komentar dikirim dengan `GITHUB_TOKEN`. Lihat [contoh GitHub App](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/README.md#customize-the-review-comment-author-with-github-app). |

[action.yml](https://github.com/alibaba/open-code-review/blob/main/action.yml) · [JSON / SARIF](../../cli-reference/#output) · [Contoh lainnya](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/README.md)

### Pemecahan masalah {#github-troubleshooting}

- **Tidak berjalan?** Periksa [kebijakan alur kerja](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution#creating-a-workflow-execution-policy) di **Settings → Actions → Policies**. Untuk repositori publik, izinkan `pull_request_target` secara eksplisit pada alur ini. Pemicu komentar memerlukan `issue_comment`.
- **Tinjauan tidak lengkap?** Unduh artefak dan periksa `ocr-stderr.log` serta `manifest.coverage` di `ocr-result.json`. Tinjauan parsial akibat batas anggaran dapat berakhir dengan status berhasil.

## GitLab CI {#gitlab-ci}

### Pasang kedua berkas {#gitlab-setup}

Salin kedua berkas ke akar repositori. [`.gitlab-ci.yml`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/.gitlab-ci.yml) menjalankan OCR untuk MR, sedangkan [`post_review.py`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/post_review.py) mengirim ringkasan dan diskusi pada baris kode.

Jika sudah ada pipeline, simpan templat sebagai `ci/ocr-review.yml` dan sertakan dalam konfigurasi yang ada. Tambahkan `review` ke `stages`. Biarkan skrip di akar repositori atau sesuaikan jalurnya di tugas.

```yaml
include:
  - local: 'ci/ocr-review.yml'
```

### Variabel CI/CD {#gitlab-variables}

**Settings → CI/CD → Variables**

Atur `OCR_LLM_URL`, `OCR_LLM_AUTH_TOKEN`, dan `OCR_LLM_MODEL`. Samarkan token. Templat menggunakan OpenAI Chat Completions dan menonaktifkan mode berpikir melalui `llm.extra_body`. Periksa `llm.use_anthropic` dan `llm.extra_body` sesuai kebutuhan penyedia.

Untuk mengirim komentar, gunakan `GITLAB_API_TOKEN` dengan cakupan `api`. Jika tidak ada, skrip mencoba `CI_JOB_TOKEN`, yang mungkin tidak berizin mengirim komentar. Berikan kredensial hanya ke tugas tepercaya.

| Variabel opsional | Kegunaan |
|---|---|
| `OCR_VERSION` | Tetapkan versi CLI · Bawaan: `latest` |
| `OCR_LANGUAGE` | Bahasa tinjauan |
| `OCR_BACKGROUND` | `--background` |
| `OCR_RULE` | `--rule` |
| `OCR_REVIEW_CONCURRENCY` | `--concurrency` |

### Memeriksa hasil {#gitlab-results}

Buka MR dan periksa tugas `code-review`. Meski tinjauan gagal, tugas tetap mencoba mengirim hasil yang tersedia. Unduh artefak dan periksa `.ocr/ocr-result.json` serta `.ocr/ocr-stderr.log`.

- `Cannot find merge-base` → Pertahankan `GIT_DEPTH: 0` agar Git dapat menemukan leluhur bersama.
- `403` → Periksa keanggotaan proyek, cakupan token, dan instans GitLab.

[Contoh dan pengaturan lanjutan GitLab](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/README.md)

## Platform lain {#other-platforms}

[Bitbucket Pipelines](https://github.com/alibaba/open-code-review/blob/main/examples/bitbucket_pipelines/README.md) · [CodeUp](https://github.com/alibaba/open-code-review/blob/main/examples/codeup_ci/README.md) · [GitFlic](https://github.com/alibaba/open-code-review/blob/main/examples/gitflic_ci/README.md) · [Gerrit](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/README.md) · [Azure Pipelines](https://github.com/alibaba/open-code-review/blob/main/examples/azure_pipelines/README.md)

[Referensi CLI](../../cli-reference/) · [Konfigurasi Model](../../configuration/) · [Konfigurasi Lanjutan](../../advanced-configuration/)
