---
title: Konfigurasi
sidebar:
  order: 5
---

Lokasi default berkas konfigurasi adalah `~/.opencodereview/config.json`. Untuk deployment CLI dengan volume persisten, setel `OCR_HOME` ke path mount absolut, misalnya `/data/ocr`. Gunakan root penyimpanan yang sama untuk `ocr config`, `ocr review`, dan `ocr viewer` agar penampil sesi dapat membaca sesi yang tersimpan. Penyimpanan kustom tersedia melalui CLI.

Perintah bawaan seperti `ocr review`, `ocr scan`, dan `ocr viewer` mendukung `OCR_HOME` untuk penyimpanan yang di-mount. Utilitas bantu PR GitHub mensyaratkan `OCR_HOME` kosong atau belum disetel. Dengan penyimpanan kustom, `ocr review` meninjau perubahan lokal atau revisi eksplisit dan tidak menerima nomor PR.

Ada tiga cara mengubah konfigurasi:

- **TUI interaktif** — jalankan `ocr config provider` atau `ocr config model` dan ikuti petunjuk menu.
- **Baris perintah** — gunakan `ocr config set <key> <value>` dan `ocr config unset <key>` untuk skrip dan CI.
- **Penyuntingan manual (tidak disarankan)** — ubah berkas JSON langsung. Formatnya akan ditata ulang ketika `ocr config set` berikutnya menulis ke berkas.

## Mengonfigurasi model {#configuring-a-model}

### Penyiapan interaktif (disarankan) {#recommended-interactive-setup}

```bash
ocr config provider
```

Perintah ini memungkinkan Anda memilih penyedia bawaan atau kustom, memasukkan kunci API, dan memilih model. Konfigurasi disimpan ke berkas, lalu `ocr llm test` dijalankan sekali untuk memeriksa endpoint. Untuk mengganti model nanti:

```bash
ocr config model
```

### Penyiapan noninteraktif (CI atau lingkungan tanpa TUI) {#non-interactive-setup-ci-no-tui-environments}

Tulis ke konfigurasi yang sama dengan `ocr config set`:

```bash
ocr config set provider                    anthropic
ocr config set model                       claude-opus-5-5
ocr config set providers.anthropic.api_key sk-ant-xxxxxxxxxx
```

### Penyedia bawaan {#built-in-providers}

OCR menyertakan penyedia berikut dengan URL dasar dan protokol yang sudah ditetapkan. Sebagian besar penyedia memerlukan kunci API. Jika `providers.<name>.api_key` belum disetel, OCR menggunakan variabel lingkungan yang sesuai sebagai cadangan. Penyedia `chatgpt` menggunakan kredensial ChatGPT yang dibuat oleh `ocr auth login`.

| Nama                  | Protokol          | URL dasar                                                             | Variabel lingkungan kunci API                       |
| --------------------- | ----------------- | -------------------------------------------------------------------- | ------------------------------------- |
| `anthropic`           | anthropic         | `https://api.anthropic.com`                                          | `ANTHROPIC_API_KEY`                   |
| `bedrock`             | anthropic-bedrock | ditentukan oleh `aws_region`                                            | — (rantai kredensial AWS)              |
| `chatgpt`             | openai-responses  | `https://api.openai.com/v1`                                          | tidak berlaku (Masuk dengan ChatGPT) |
| `openai`              | openai            | `https://api.openai.com/v1`                                          | `OPENAI_API_KEY`                      |
| `openai-responses`    | openai-responses  | `https://api.openai.com/v1`                                          | `OPENAI_RESPONSES_API_KEY`            |
| `openrouter`          | openai            | `https://openrouter.ai/api/v1`                                       | `OPENROUTER_API_KEY`                  |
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
| `mimo`                | openai            | `https://api.xiaomimimo.com/v1`                                      | `MIMO_API_KEY`                        |
| `minimax`             | openai            | `https://api.minimax.io/v1`                                          | `MINIMAX_GLOBAL_API_KEY`              |
| `minimax-cn`          | openai            | `https://api.minimaxi.com/v1`                                        | `MINIMAX_API_KEY`                     |
| `baidu-qianfan`       | openai            | `https://qianfan.baidubce.com/v2`                                    | `QIANFAN_API_KEY`                     |
| `siliconflow`         | openai            | `https://api.siliconflow.com/v1`                                     | `SILICONFLOW_GLOBAL_API_KEY`          |
| `siliconflow-cn`      | openai            | `https://api.siliconflow.cn/v1`                                      | `SILICONFLOW_API_KEY`                 |
| `novita`              | openai            | `https://api.novita.ai/openai`                                       | `NOVITA_API_KEY`                      |
| `xai`                 | openai            | `https://api.x.ai/v1`                                                | `XAI_API_KEY`                         |

Untuk langganan Alibaba Cloud Model Studio Token Plan di Beijing, pilih `dashscope-tokenplan`. Untuk langganan QwenCloud Token Plan di Singapura, pilih `qwen-cloud`. Kedua preset menampilkan `qwen4-max` sebagai saran pertama. Anda tetap dapat memilih `qwen3.6-flash` untuk kedua paket atau `qwen3.7-max` untuk `qwen-cloud` dengan meneruskan ID model ke `--model`.

Pemilih model menampilkan beberapa pilihan terkini untuk setiap penyedia bawaan. Gunakan `openai-responses` untuk peninjauan dengan GPT-6 yang memanggil alat.
[Daftar periksa deployment OpenAI API](https://developers.openai.com/api/docs/guides/deployment-checklist)

Daftar model penyedia bawaan berisi saran untuk `ocr config model`. `--model` dapat menerima model di luar daftar tersebut. Jika model pengganti tidak ada di daftar bawaan maupun `providers.<name>.models`, OCR menampilkan peringatan di stderr. Penyedia memvalidasi model saat menerima permintaan. Aturan validasi `--model` untuk penyedia kustom tetap berlaku.

Untuk `minimax` dan `minimax-cn`, pemilih model menampilkan `MiniMax-M4` sebagai saran pertama, diikuti `MiniMax-M3` dan `MiniMax-M3.1-Flash`. OCR tetap menerima model yang sudah tersimpan, serta ID model lama atau kustom yang ditentukan secara eksplisit. Preset gateway menggunakan ID model masing-masing. Ketersediaan ID model di layanan MiniMax langsung belum menjamin ketersediaannya di gateway.

Secara default, permintaan MiniMax tidak menyertakan `thinking` dan `reasoning_effort` sehingga [pengaturan default API MiniMax](https://platform.minimax.io/docs/api-reference/text-openai-api) berlaku. M4 dan Flash memerlukan mode berpikir adaptif dan menggunakan tingkat upaya `max` secara default. Dalam `extra_body`, Anda dapat menetapkan `thinking: {"type":"adaptive"}` dan mengatur `reasoning_effort` ke `low`, `medium`, `high`, `xhigh`, atau `max`. M3 juga mendukung `thinking: {"type":"disabled"}`. Pengaturan `extra_body` yang telah disimpan tetap digunakan. Hapus penggantian `thinking: {"type":"disabled"}` jika beralih ke M4 atau Flash.

## Masuk dengan ChatGPT (Pratinjau) {#sign-in-with-chatgpt-preview}

Pratinjau ini menambahkan penyedia bawaan `chatgpt` untuk Responses API publik. Penyedia ini tidak memiliki variabel lingkungan untuk kunci API. Lihat [panduan pratinjau ChatGPT](../chatgpt-preview/) untuk proses masuk, persetujuan, dan batasan penggunaan.

Gunakan `ocr config set` untuk mengonfigurasi penyedia beserta kolom permintaan opsional yang didukung. Pilih model dari `ocr llm models` atau tetapkan slug model secara eksplisit:

```bash
ocr auth login --provider chatgpt
ocr config set provider chatgpt
ocr config set providers.chatgpt.model <model-slug>
ocr config set providers.chatgpt.extra_body '{"reasoning":{"effort":"low"}}'
ocr llm test
```

Penyedia menerima model yang ditetapkan secara eksplisit meski tidak tercantum di katalog akun. Kolom `extra_body` yang diterima adalah `reasoning`, `text`, dan `prompt_cache_key`. Penggantian endpoint, protokol, dan kredensial ditolak.

### Mengganti URL dasar penyedia bawaan {#overriding-a-built-in-provider-s-base-url}

Setiap penyedia bawaan memiliki URL dasar yang sudah ditetapkan dan tercantum di tabel di atas. Untuk mengarahkan penyedia bawaan ke endpoint lain, misalnya gateway LiteLLM yang Anda kelola sendiri dan jarang berada di alamat default `http://localhost:4000/v1`, setel `providers.<name>.url`:

Pratinjau `chatgpt` merupakan pengecualian karena endpoint publiknya tetap dan setiap penggantian URL ditolak.

```bash
ocr config set provider                   litellm
ocr config set model                      openai/gpt-5.5
ocr config set providers.litellm.api_key  "$LITELLM_API_KEY"
ocr config set providers.litellm.url      https://gateway.internal:8000/v1
```

Nilai `url` dalam konfigurasi diutamakan daripada URL dasar preset. Jika `providers.<name>.url` belum disetel atau telah dikosongkan, OCR kembali menggunakan URL default preset. Anda cukup mengaturnya jika endpoint yang digunakan berbeda.

### AWS Bedrock

Dengan protokol default `anthropic-bedrock`, `bedrock` menggunakan Messages API yang sama seperti `anthropic`. Permintaan ditandatangani dengan SigV4 menggunakan rantai kredensial AWS standar, dan wilayah menentukan host. `api_key` tidak tersedia dan tidak diterima untuk menggantikan tanda tangan:

```bash
ocr config set provider                      bedrock
ocr config set model                         us.anthropic.claude-sonnet-5-5
ocr config set providers.bedrock.aws_region  us-west-2
ocr config set providers.bedrock.aws_profile example-profile
```

Jika `providers.bedrock.protocol` diatur ke `openai` untuk gateway yang kompatibel dengan OpenAI, atur URL gateway di `providers.bedrock.url` dan berikan kunci API melalui `providers.bedrock.api_key` atau `providers.bedrock.api_key_cmd`. Memilih model lain di `ocr config provider` tetap mempertahankan kunci API yang tersimpan.

| Kolom | Arti |
| ------------------------------- | --------------------------------------------------------------------------------------------------------- |
| `providers.bedrock.aws_region`  | Wilayah host `bedrock-runtime` yang melayani permintaan. Jika kosong, gunakan `AWS_REGION` atau profil aktif. |
| `providers.bedrock.aws_profile` | Nama profil yang digunakan untuk mencari kredensial. Jika kosong, gunakan `AWS_PROFILE` atau rantai kredensial dari lingkungan saat ini. |

Kedua kolom bersifat opsional. Jika tidak disetel, rantai standar menentukan nilainya, seperti pada alat AWS lain. Menetapkan keduanya membuat hasil dapat direproduksi tanpa perlu mengekspor `AWS_PROFILE` terlebih dahulu, terutama pada runner CI yang memiliki default berbeda.

Pengenal model terkait dengan akun **dan** wilayah. Daftar bawaan OCR hanya menyediakan pilihan awal. ID profil inferensi atau ARN profil inferensi aplikasi yang valid untuk akun Anda tetap diterima meskipun tidak tercantum. Jalankan `aws bedrock list-inference-profiles --region <region>` untuk melihat profil yang tersedia pada akun. Akhiran versi seperti `-v1:0` tidak berlaku untuk keluarga model yang lebih baru.

Dengan protokol default `anthropic-bedrock`, `ocr llm test` melaporkan wilayah dan profil sebagai pengganti URL. Wilayah menentukan host:

```
Source: provider:bedrock
Region: us-east-1
Profile: example-profile
Model:  us.anthropic.claude-sonnet-5-5
✓ Connection test successful
```

Bedrock **tidak** tersedia melalui `llm.protocol` atau `OCR_LLM_PROTOCOL`. Blok tersebut hanya mendeskripsikan satu URL dan satu token, tanpa tempat untuk wilayah atau profil. Bedrock tidak menggunakan URL maupun token tersebut, sehingga kombinasi ini ditolak secara eksplisit.

### Pencocokan nama penyedia {#provider-name-matching}

Pembacaan, pemilihan, dan penyuntingan kolom menentukan kunci tersimpan dalam bagian penyedia yang sesuai:

- Kunci yang sama persis, termasuk huruf besar/kecil, diutamakan. Jika tidak ada, satu kecocokan tanpa membedakan huruf besar/kecil menggunakan kunci tersimpan dan mempertahankan ejaannya.
- Jika tidak ada kecocokan tersimpan, aturan pembuatan atau tidak-ditemukan yang ada tetap berlaku. Pengaturan pertama penyedia bawaan memakai ejaan registri (`openai`); penyedia kustom baru mempertahankan ejaan masukan (`My-Gateway`).
- Jika ada beberapa kecocokan, gunakan ejaan tersimpan yang persis sama. Misalnya, jika entri lama `OpenAI` dan `openai` sudah ada, `OPENAI` melaporkan ambiguitas dengan nama yang diurutkan sebelum penulisan atau permintaan model. Aturan yang sama berlaku untuk penyedia kustom.

Membaca, memilih, atau menyunting entri bukanlah penggantian nama: OCR tidak pernah memigrasikan atau menggabungkan kunci secara diam-diam, dan ID model tidak berubah. Pembuatan atau penggantian nama penyedia kustom secara eksplisit menolak benturan dengan penyedia lain tanpa membedakan huruf besar/kecil; nama penyedia bawaan dicadangkan untuk kedua operasi tersebut.

Tab Official pada TUI memiliki satu baris per preset, bukan per kunci lama yang tersimpan. Gunakan `ocr config set provider <name>` dengan ejaan tersimpan yang persis sama untuk beralih di antara entri bawaan lama yang hanya berbeda huruf besar/kecil.

### Penyedia kustom {#custom-providers}

Nama seperti `mimo-v2.6-flash` dan `foo.api_key` didukung. Sebelum mengatur kolom untuk nama baru yang mengandung titik, buat dan pilih nama tersebut dengan `ocr config set provider <name>`. Langkah ini mengganti penyedia aktif. Entri yang sudah ada dan mengandung titik dapat diubah tanpa memilihnya, melalui `providers.<name>.<field>` atau `custom_providers.<name>.<field>`. Pada `ocr config set`, nama baru tidak boleh diawali atau diakhiri titik, mengandung titik berurutan, memiliki segmen kosong, atau memiliki spasi di awal atau akhir segmen. Jika kunci lama memiliki spasi seperti itu, masukkan kunci persis seperti yang tersimpan, termasuk spasinya. Nama tanpa titik tetap dapat dibuat secara implisit.

Pada `ocr config unset custom_providers.<name>`, nama tersimpan lengkap yang sama persis diutamakan, termasuk titik. Kecocokan nama lengkap tanpa membedakan huruf besar/kecil yang bersaing dengan path kolom tambahan yang valid untuk penyedia yang sudah tersimpan ditolak sebagai ambigu; preset yang belum dikonfigurasi saja bukan path kolom pesaing. `providers.<name>.<field>` selalu hanya menghapus satu kolom.

Nama penyedia yang tidak ada dalam tabel di atas diperlakukan sebagai penyedia kustom. Konfigurasinya harus mencakup setidaknya `url` dan `protocol` (nilai `protocol` adalah `anthropic`, `openai`, `openai-responses`, atau `anthropic-bedrock`):

Penyedia jarak jauh yang kompatibel dengan OpenAI dan mengimplementasikan Chat Completions menggunakan `protocol openai`. Setel `url` ke root API yang didokumentasikan, biasanya berakhiran `/v1`. OCR menambahkan `/chat/completions` ketika mengirim permintaan. Sebagai contoh, alias kustom ini menggunakan endpoint Chat Completions publik milik OpenAI:

```bash
ocr config set provider                                      openai-chat-gateway
ocr config set custom_providers.openai-chat-gateway.url      https://api.openai.com/v1
ocr config set custom_providers.openai-chat-gateway.protocol openai
ocr config set custom_providers.openai-chat-gateway.model    gpt-4.1
ocr config set custom_providers.openai-chat-gateway.api_key  "$OPENAI_API_KEY"
```

Gunakan kolom yang sama untuk layanan jarak jauh lain yang kompatibel dengan OpenAI. Ganti `url` dengan root API yang didokumentasikan dan `model` dengan ID model persis seperti yang diterima dalam katalognya. Model dan endpoint yang dipilih harus mendukung pemanggilan alat secara native karena OCR mengirim alat melalui Chat Completions. Penyedia kustom tidak menyimpulkan variabel lingkungan untuk kunci API. Setel `api_key` secara eksplisit atau konfigurasikan `api_key_cmd`. Memilih penyedia dengan `ocr config set provider <name>` menjadikannya penyedia aktif dan mengganti konfigurasi penyedia yang digunakan OCR.

Gunakan `openai-responses` jika penyedia atau model memerlukan OpenAI Responses API (`/v1/responses`):

```bash
ocr config set provider                                               openai-responses-gateway
ocr config set custom_providers.openai-responses-gateway.url          https://api.openai.com/v1
ocr config set custom_providers.openai-responses-gateway.protocol     openai-responses
ocr config set custom_providers.openai-responses-gateway.model        gpt-6.2-sol
ocr config set custom_providers.openai-responses-gateway.api_key      "$OPENAI_API_KEY"
```

Penyedia kustom dengan protokol `anthropic-bedrock` tidak memerlukan `url` karena host ditentukan oleh wilayah. Kolom AWS yang digunakan sama dengan penyedia bawaan. Dengan cara ini, wilayah atau profil kedua dapat memiliki entri sendiri:

```bash
ocr config set provider                                bedrock-eu
ocr config set custom_providers.bedrock-eu.protocol    anthropic-bedrock
ocr config set custom_providers.bedrock-eu.aws_region  eu-west-1
ocr config set custom_providers.bedrock-eu.aws_profile eu-profile
ocr config set custom_providers.bedrock-eu.model       eu.anthropic.claude-sonnet-5-5
```

`url` dapat berupa URL dasar API atau endpoint `/responses` lengkap. OCR menormalkan keduanya.

Model lokal yang dilayani Ollama dikonfigurasi sebagai penyedia kustom yang mengarah ke endpoint lokal yang kompatibel dengan OpenAI:

```bash
ocr config set provider                          ollama
ocr config set custom_providers.ollama.url       http://127.0.0.1:11434/v1
ocr config set custom_providers.ollama.protocol  openai
ocr config set custom_providers.ollama.model     qwen3:32b
ocr config set custom_providers.ollama.api_key   ollama
```

Ollama mengabaikan kunci API, tetapi penyedia kustom mensyaratkan `api_key` yang tidak kosong karena tidak ada cadangan berupa variabel lingkungan. Gunakan nilai placeholder apa pun. Modelnya sendiri harus mendukung pemanggilan alat secara native. Lihat [“No tool calls parsed” (model lokal / Ollama)](../faq/#no-tool-calls-parsed-local-models-ollama) pada FAQ sebelum memilih model.

### Batas waktu {#timeouts}

Batas waktu tugas dan batas waktu permintaan diatur secara terpisah:

- `ocr review --timeout` dan `ocr scan --timeout` menetapkan anggaran untuk setiap tugas konkuren dalam **menit** (default **15**. Nilai `0` menonaktifkan tenggat tugas). Anggaran ini mencakup semua pemanggilan LLM, pemrosesan oleh alat, dan waktu tunggu percobaan ulang untuk tugas tersebut. Peninjauan menyesuaikan anggaran berdasarkan jumlah putaran peninjauan.
- Batas waktu HTTP per permintaan menggunakan **detik** (default **300**). Menaikkan `--timeout` tidak mengubahnya. Menonaktifkan tenggat tugas juga tidak menonaktifkan batas waktu permintaan. Jika sisa anggaran tugas lebih singkat, batas yang lebih singkat berlaku.

Setiap permintaan LLM memiliki batas waktu HTTP default **300 detik**. Model lokal yang lambat atau berkas besar mungkin memerlukan waktu lebih lama. Ada tiga pengaturan, mulai dari cakupan tersempit:

- `providers.<name>.timeout_sec` atau `custom_providers.<name>.timeout_sec` — per penyedia, dalam detik.
- `llm.timeout_sec` — untuk bagian `llm` lama, dalam detik.
- Variabel lingkungan `OCR_LLM_TIMEOUT` — jumlah detik dalam bilangan bulat. Nilai ini menggantikan nilai dari berkas konfigurasi untuk semua jalur penentuan konfigurasi.

Kedua kunci `timeout_sec` dapat disetel dengan `ocr config set`:

```json
{
  "custom_providers": {
    "ollama": {
      "url": "http://127.0.0.1:11434/v1",
      "protocol": "openai",
      "timeout_sec": 900
    }
  }
}
```

Contohnya, `OCR_LLM_TIMEOUT=900 ocr review --timeout 30` memberi setiap permintaan waktu hingga 15 menit dalam anggaran tugas. Tanpa variabel lingkungan atau konfigurasi `timeout_sec`, permintaan tetap mencapai batas waktu setelah 5 menit meski memakai `--timeout 30`.

Jika tenggat per permintaan habis, pemanggilan berhenti tanpa otomatis diulang, termasuk ketika sedang membaca isi respons atau stream. Jika permintaan selalu lambat, naikkan batas waktunya sebelum mencoba lagi. Kebijakan percobaan ulang SDK tetap sama. Kegagalan koneksi dan HTTP yang dapat dicoba kembali akan diulang hingga 5 kali dengan jeda bertahap dan petunjuk `Retry-After` dari penyedia. Tenggat per percobaan SDK juga membatasi jeda percobaan ulang. Pembatalan atau habisnya tenggat tugas menghentikan permintaan dan waktu tunggu percobaan ulang.

Diagnostik membedakan `LLM request timeout` (periksa `OCR_LLM_TIMEOUT` atau `timeout_sec` penyedia) dari `caller deadline exceeded`, yaitu saat konteks operasi pemanggil telah mencapai tenggatnya. Untuk tenggat tugas peninjauan atau pemindaian, periksa `--timeout`. Operasi lain seperti kompresi memori di latar belakang dan `ocr llm test` menggunakan tenggat masing-masing.

### Mengambil kunci API dari perintah {#api-key-from-a-command}

`api_key_cmd` mengambil kunci saat program berjalan dari pengelola rahasia seperti 1Password, `pass`, atau `gopass` sehingga kunci tidak perlu disimpan di berkas konfigurasi. Satu baris stdout dari perintah tersebut digunakan sebagai kunci setelah spasi di awal dan akhir dibuang. Pada blok `llm` lama, opsi yang sama tersedia sebagai `auth_token_cmd`.

```bash
ocr config set providers.anthropic.api_key_cmd "op read op://dev/anthropic/api-key"
```

Penyimpanan kredensial bawaan sistem operasi dapat digunakan dengan cara yang sama melalui alat yang tersedia. Kunci tetap disimpan di Keychain atau Secret Service tanpa ditulis ke `config.json`:

```bash
# macOS Keychain
ocr config set providers.anthropic.api_key_cmd \
  "security find-generic-password -s ocr-anthropic -w"

# Linux (Secret Service: GNOME Keyring, KWallet, …)
ocr config set providers.anthropic.api_key_cmd \
  "secret-tool lookup service ocr-anthropic"
```

Urutan prioritas dimulai dari `api_key` statis. Jika kedua opsi disetel, OCR mengabaikan perintah dan menampilkan peringatan. Jika kunci statis tidak disetel, OCR menjalankan `api_key_cmd`. OCR baru menggunakan variabel lingkungan penyedia sebagai cadangan jika keduanya tidak disetel.

Perintah dijalankan sekali setiap kali `ocr` dipanggil dan harus berhasil. Kode keluar selain nol, keluaran kosong, keluaran lebih dari satu baris, atau keluaran melebihi 64 KiB dianggap sebagai kesalahan fatal. OCR tidak akan beralih diam-diam ke nilai cadangan. Perintah harus selesai dalam 60 detik, termasuk waktu untuk menjawab permintaan masukan. Perintah mewarisi stdin dan stderr terminal Anda sehingga prompt interaktif seperti pinentry atau Touch ID dapat tampil dan dijawab. Jika perintah meninggalkan daemon di latar belakang yang masih membuka pipa stdout (misalnya `gpg-agent` atau daemon `op` saat pertama digunakan), kredensial tetap diterima. Namun, setiap kali `ocr` dijalankan, proses menunggu tambahan 5 detik agar pipa tertutup. Alihkan keluaran daemon (`>/dev/null 2>&1`) untuk menghilangkan jeda itu.

Di Windows, perintah dijalankan melalui `cmd.exe`, sedangkan di sistem lain perintah menggunakan `sh`. Perintah yang ditulis untuk salah satunya pada umumnya tidak dapat langsung dijalankan di shell lain. `%VAR%` dan `^` adalah metakarakter `cmd.exe`. Ekspansi `$VAR` dan escape dengan `\` tidak berlaku di sana. Argumen di dalam tanda kutip diteruskan apa adanya sehingga `op read "op://Private/My Vault/api-key"` berfungsi seperti tertulis.

Karena nilainya dijalankan sebagai perintah shell, `config.json` dianggap sebagai masukan tepercaya. Pastikan berkas itu milik Anda dan hanya dapat ditulis oleh Anda. OCR menulisnya dengan izin `0600`.

### Kode status tambahan untuk percobaan ulang {#additional-retry-status-codes}

Beberapa penyedia LLM menggunakan kode status 4xx nonstandar untuk kesalahan sementara, misalnya `403` atau `400` untuk pembatasan laju. Gunakan `retry_codes` agar OCR mencoba kembali permintaan ini melalui mekanisme percobaan ulang SDK yang sudah ada.

`retry_codes` adalah array bilangan bulat. Atur melalui `llm.retry_codes` atau `custom_providers.<name>.retry_codes`. Jika menggunakan `ocr config set`, masukkan kode sebagai daftar yang dipisahkan koma:

```bash
ocr config set llm.retry_codes 403,400
ocr config set custom_providers.my-gateway.retry_codes 403,400
```

Hanya kode status HTTP 4xx yang diterima. SDK sudah mencoba kembali `408`, `409`, dan `429`. Jika dibaca dari berkas konfigurasi, kode yang sudah ditangani ini diabaikan. Jika diberikan melalui `ocr config set`, OCR juga menampilkan peringatan dan tidak menyertakannya dalam nilai yang disimpan. Semua respons 5xx sudah dicoba kembali oleh SDK sehingga tidak dapat ditambahkan ke `retry_codes`.

### Jumlah percobaan ulang {#retry-attempts}

`max_retries` membatasi jumlah percobaan ulang setelah permintaan awal untuk setiap panggilan SDK, bukan untuk seluruh peninjauan. Gunakan bilangan bulat dari `0` hingga `10` (nilai bawaan `5`). Nilai `0` menonaktifkan percobaan ulang, sedangkan `1` mengizinkan satu percobaan ulang, sehingga totalnya paling banyak dua percobaan. Batas yang sama berlaku untuk kode status di `retry_codes`. Permintaan Responses melalui paket ChatGPT tidak pernah dicoba ulang, apa pun nilai pengaturan ini.

Tetapkan batas untuk endpoint LLM lama, penyedia bawaan, atau penyedia kustom yang sudah dikonfigurasi:

```bash
ocr config set llm.max_retries 1
ocr config set providers.openai.max_retries 1
ocr config set custom_providers.my-gateway.max_retries 1
```

Untuk kembali menggunakan batas percobaan ulang bawaan OCR, hapus bidang yang tersimpan alih-alih menetapkan nilainya ke `5`. Pengaturan lain, termasuk model yang dipilih, tetap sama. Gunakan awalan `providers` untuk penyedia bawaan maupun kustom agar tidak menghapus seluruh entri secara tidak sengaja jika nama penyedia mengandung titik.

```bash
ocr config unset llm.max_retries
ocr config unset providers.openai.max_retries
ocr config unset providers.my-gateway.max_retries
```

Gunakan sintaks yang sama untuk menghapus `timeout_sec`, `retry_codes`, `extra_body`, atau `extra_headers`. Jika nilainya berupa objek atau daftar, perintah ini menghapus seluruh bidang, bukan satu elemen saja.

### Batas prompt {#prompt-limit}

`max_tokens` adalah batas **prompt** (masukan) untuk satu subtugas, yaitu satu berkas atau satu kelompok berkas terkait. Template bawaan menggunakan 200.000 token untuk `ocr review` dan 58.888 untuk `ocr scan` secara default. Untuk model dengan jendela konteks berbeda, ubah batas ini dengan menyimpan `max_tokens`:

```bash
ocr config set max_tokens 400000
```

Pengaturan ini berlaku untuk `ocr review` dan `ocr scan`. Gunakan `--max-tokens` untuk mengganti batas pada satu kali eksekusi tanpa mengubah konfigurasi tersimpan:

```bash
ocr review --max-tokens 400000
ocr scan --max-tokens 400000
```

Flag untuk satu kali eksekusi diutamakan daripada `max_tokens`. Jika keduanya tidak disetel, OCR menggunakan default dari template tugas bawaan. Batas ini terpisah dari batas **keluaran** model (`MAX_COMPLETION_TOKENS`, bernilai `16384` pada kedua template) dan dari `--max-tokens-budget` yang membatasi penggunaan token total untuk satu kali eksekusi. Pulihkan default bawaan dengan `ocr config unset max_tokens`.

### Kedalaman peninjauan {#review-effort}

`effort` menentukan jumlah putaran peninjauan untuk setiap subtugas. `low` berarti 1 putaran, `medium` (default) berarti 2, dan `high` berarti 3. Semakin banyak putaran, semakin banyak masalah yang dapat ditemukan dan semakin tinggi biayanya.

```bash
ocr config set effort high
ocr config unset effort      # back to the default medium
```

`--effort low|medium|high` menggantikan nilai tersimpan untuk satu kali eksekusi.

### Memeriksa koneksi {#verify-connectivity}

```bash
ocr llm test
```

### Menggunakan kembali variabel lingkungan yang ada {#reuse-existing-environment-variables}

Jika Anda sudah mengonfigurasi variabel lingkungan `ANTHROPIC_*` dari Claude Code atau `OCR_LLM_*` dari OCR, OCR membacanya secara otomatis tanpa perlu berkas konfigurasi.

### Menggunakan CC-Switch {#using-cc-switch}

Jika menggunakan [CC-Switch](https://github.com/farion1231/cc-switch) dengan [layanan perutean](https://www.ccswitch.io/en/docs?section=proxy&item=service) aktif, arahkan `url` penyedia ke proxy lokal. Pengaturan lain tidak diperlukan:

```bash
# Claude (Anthropic-compatible)
ocr config set providers.anthropic.url http://127.0.0.1:15721

# Codex / OpenAI-compatible — set that provider's url key instead
ocr config set providers.<name>.url http://127.0.0.1:15721/v1
```

`api_key` dapat diisi dengan nilai apa pun. `extra_body` dan kolom khusus penyedia lain tetap berlaku seperti biasa.

### Mengirim kolom khusus vendor {#send-vendor-specific-fields}

Beberapa penyedia memerlukan kolom permintaan nonstandar, misalnya `thinking` dengan format Bedrock. Gunakan `extra_body`, yang digabungkan ke setiap permintaan, untuk mengirim kolom tersebut tanpa mengubah kode sumber:

```bash
ocr config set providers.anthropic.extra_body '{"thinking":{"type":"disabled"}}'
```

### Afinitas sesi untuk cache prompt {#session-affinity-for-prompt-caching}

OCR membuat kunci afinitas cache prompt untuk setiap percakapan LLM, dengan cakupan sesi peninjauan dan tugas di dalamnya (`<session-id>-<task-type>-<scope-hash>`). Cache prompt mencocokkan awalan kunci. Kunci per percakapan menjaga agar percakapan yang terus bertambah, seperti rangkaian pemanggilan alat saat meninjau satu berkas, tetap memakai node cache yang sama tanpa membebani satu kunci dengan seluruh proses. Awalan ID sesi memungkinkan log cache di sisi penyedia dicocokkan dengan catatan `ocr session`.

Untuk mengaktifkannya, sertakan variabel template `{ocr_session_key}` pada nilai `extra_headers` atau `extra_body` di lokasi yang digunakan penyedia untuk membaca kunci. OCR menggantinya dengan kunci percakapan pada setiap permintaan. Jika variabel tidak disertakan, OCR tidak mengirimkan kunci:

```bash
# By OpenAI-style request body field (e.g. prompt_cache_key)
ocr config set providers.openai.extra_body '{"prompt_cache_key": "{ocr_session_key}"}'

# By HTTP header (e.g. x-session-affinity)
ocr config set custom_providers.my-gateway.extra_headers "x-session-affinity={ocr_session_key}"
```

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
- GitLab CI, Bitbucket Pipelines, CodeUp CI, dan GitFlic CI: setel variabel CI `OCR_LANGUAGE=Japanese`. Contoh GitLab juga menulis nilai tersebut ke berkas konfigurasi agar kompatibel dengan CLI versi lama.
- Gerrit: contoh menetapkan OCR `1.14.0`, yang tidak membaca `OCR_LANGUAGE`. Jalankan `ocr config set language Japanese` sebelum peninjauan.

## Lihat Juga {#see-also}

- [Mulai Cepat](../quickstart/) — konfigurasi minimal dan peninjauan pertama.
- [Referensi CLI](../cli-reference/) — semua flag yang diterima perintah peninjauan.
