---
title: Konfigurasi Model
---

Siapkan sekali untuk CLI atau skill native. Lewati langkah ini jika tinjauan dilakukan oleh agen Anda. [Mode Delegasi](../integrations/delegate/)

## Mengonfigurasi model {#configuring-a-model}

```bash
ocr config provider
```

Pilih penyedia, lakukan autentikasi dan pilih model. OCR memeriksa koneksi. Untuk mengganti model nanti:

```bash
ocr config model
```

## Memeriksa koneksi {#verify-connectivity}

```bash
ocr llm test
```

[FAQ](../faq/) · [Konfigurasi Lanjutan](../advanced-configuration/)

## Masuk dengan ChatGPT (Pratinjau) {#sign-in-with-chatgpt-preview}

Pratinjau ini menambahkan penyedia bawaan `chatgpt` untuk Responses API publik. Penyedia ini tidak memiliki variabel lingkungan untuk kunci API. Lihat [panduan pratinjau ChatGPT](../chatgpt-preview/) untuk proses masuk, persetujuan, dan batasan penggunaan.

## Mengatur bahasa peninjauan {#configuring-the-review-language}

Untuk meminta bahasa Jepang pada satu peninjauan tanpa mengubah berkas konfigurasi, biarkan `language` kosong atau belum disetel pada berkas tersebut:

```bash
OCR_LANGUAGE=Japanese ocr review
```

Anda juga dapat menyimpan bahasa untuk peninjauan berikutnya:

```bash
ocr config set language Chinese
```

Nilai `language` yang tersimpan dan tidak kosong diutamakan daripada `OCR_LANGUAGE`. Jika keduanya tidak memberikan nilai, bahasa default komentar tinjauan adalah bahasa Inggris.

- GitHub Actions: atur masukan Action `language: Japanese`.
- GitLab CI, Bitbucket Pipelines, CodeUp CI, GitFlic CI, dan Azure Pipelines: atur variabel CI `OCR_LANGUAGE=Japanese`.
- Gerrit: pada [contoh Jenkins](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/Jenkinsfile), jalankan `ocr config set language Japanese` sebelum tinjauan.

## Penyedia bawaan {#built-in-providers}

Jalankan `ocr llm providers` untuk melihat penyedia, protokol, dan URL dasar pada CLI yang terpasang. Tabel juga mencantumkan variabel lingkungan untuk kunci API.

Jika `providers.<name>.api_key` tidak diatur, OCR memeriksa variabel lingkungan terkait. Untuk `chatgpt`, gunakan `ocr auth login`.

<details>
<summary>Pengaturan penyedia dan variabel lingkungan kunci API</summary>

| Nama                  | Protokol          | URL dasar                                                             | Variabel lingkungan kunci API                       |
| --------------------- | ----------------- | -------------------------------------------------------------------- | ------------------------------------- |
| `anthropic`           | anthropic         | `https://api.anthropic.com`                                          | `ANTHROPIC_API_KEY`                   |
| `bedrock`             | anthropic-bedrock | ditentukan oleh `aws_region`                                            | — (rantai kredensial AWS)              |
| `chatgpt`             | openai-responses  | `https://api.openai.com/v1`                                          | tidak berlaku (Masuk dengan ChatGPT) |
| `openai`              | openai            | `https://api.openai.com/v1`                                          | `OPENAI_API_KEY`                      |
| `openai-responses`    | openai-responses  | `https://api.openai.com/v1`                                          | `OPENAI_RESPONSES_API_KEY`            |
| `openrouter`          | openai            | `https://openrouter.ai/api/v1`                                       | `OPENROUTER_API_KEY`                  |
| `edenai`              | openai            | `https://api.edenai.run/v3`                                          | `EDENAI_API_KEY`                      |
| `gemini`              | openai            | `https://generativelanguage.googleapis.com/v1beta/openai`            | `GEMINI_API_KEY`                      |
| `dashscope`           | openai            | `https://dashscope.aliyuncs.com/compatible-mode/v1`                  | `DASHSCOPE_API_KEY`                   |
| `dashscope-tokenplan` | openai            | `https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1` | `DASHSCOPE_TOKENPLAN_KEY`             |
| `qwen-cloud`          | openai            | `https://token-plan.maas.qwencloudapi.com/compatible-mode/v1`        | `QWEN_CLOUD_API_KEY`                  |
| `volcengine`          | openai            | `https://ark.cn-beijing.volces.com/api/v3`                           | `ARK_API_KEY`                         |
| `deepseek`            | openai            | `https://api.deepseek.com`                                           | `DEEPSEEK_API_KEY`                    |
| `tencent-tokenhub`    | openai            | `https://tokenhub.tencentmaas.com/v1`                                | `TENCENT_TOKENHUB_API_KEY`            |
| `hy-tokenplan`        | openai            | `https://tokenhub.tencentmaas.com/plan/v3`                           | `TENCENT_HUNYUAN_TOKENPLAN_KEY`       |
| `iflytek`             | openai            | `https://spark-api-open.xf-yun.com/v1`                               | `SPARK_API_KEY`                       |
| `kimi`                | openai            | `https://api.moonshot.cn/v1`                                         | `MOONSHOT_API_KEY`                    |
| `kimi-global`         | openai            | `https://api.moonshot.ai/v1`                                         | `MOONSHOT_GLOBAL_API_KEY`             |
| `z-ai`                | openai            | `https://open.bigmodel.cn/api/paas/v4`                               | `Z_AI_API_KEY`                        |
| `z-ai-coding`         | openai            | `https://open.bigmodel.cn/api/coding/paas/v4`                        | `Z_AI_CODING_API_KEY`                 |
| `mimo`                | openai            | `https://api.xiaomimimo.com/v1`                                      | `MIMO_API_KEY`                        |
| `minimax`             | openai            | `https://api.minimax.io/v1`                                          | `MINIMAX_GLOBAL_API_KEY`              |
| `minimax-cn`          | openai            | `https://api.minimaxi.com/v1`                                        | `MINIMAX_API_KEY`                     |
| `baidu-qianfan`       | openai            | `https://qianfan.baidubce.com/v2`                                    | `QIANFAN_API_KEY`                     |
| `ollama-cloud`        | openai            | `https://ollama.com/v1`                                              | `OLLAMA_API_KEY`                      |
| `siliconflow`         | openai            | `https://api.siliconflow.com/v1`                                     | `SILICONFLOW_GLOBAL_API_KEY`          |
| `siliconflow-cn`      | openai            | `https://api.siliconflow.cn/v1`                                      | `SILICONFLOW_API_KEY`                 |
| `mistral`             | openai            | `https://api.mistral.ai/v1`                                          | `MISTRAL_API_KEY`                     |
| `novita`              | openai            | `https://api.novita.ai/openai`                                       | `NOVITA_API_KEY`                      |
| `xai`                 | openai            | `https://api.x.ai/v1`                                                | `XAI_API_KEY`                         |
| `litellm`             | openai            | `http://localhost:4000/v1`                                           | `LITELLM_API_KEY`                     |

</details>

## Gateway pribadi {#private-gateway}

Gunakan alamat dasar API dan ID model dari gateway pribadi. Contoh ini memakai OpenAI Chat Completions dengan pemanggilan alat. Ganti URL dan model sebelum menguji.

```bash
ocr config set provider gateway
ocr config set custom_providers.gateway.url https://gateway.example.com/v1
ocr config set custom_providers.gateway.protocol openai
ocr config set custom_providers.gateway.model my-model
ocr config set custom_providers.gateway.api_key "$GATEWAY_API_KEY"
ocr llm test
```

[Konfigurasi Lanjutan](../advanced-configuration/) · [Referensi CLI](../cli-reference/)
