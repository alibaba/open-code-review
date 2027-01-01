---
title: Gelişmiş ayarlar
---

Etkileşimli kurulum: [Model yapılandırma](../configuration/) · [Ortak seçenekler](../cli-reference/#shared-options)

## Yapılandırma dosyası ve öncelik {#configuration-file}

`ocr config set` varsayılan olarak `~/.opencodereview/config.json` dosyasına yazar. `--provider` ve `--model` yalnızca bu işlemde geçerlidir.

`--provider` önceliklidir. Yoksa kayıtlı ayarlar, `OCR_LLM_*`, Claude Code ortam değişkenleri ve kabuk ayarları sırayla kontrol edilir. Kaynağı `ocr llm test` ile görün.

`ocr config set effort low` ile kaydedin, `ocr config unset effort` ile sıfırlayın.

## Etkileşimsiz kurulum (CI / terminal arayüzü olmayan ortamlar) {#non-interactive-setup-ci-no-tui-environments}

Kayıtlı ayar olmayan CI ortamında adres, token ve modeli birlikte belirtin. Token için CI sırrı kullanın. Uç noktaya uygun protokolü seçin.

```bash
export OCR_LLM_URL="https://api.openai.com/v1/chat/completions"
export OCR_LLM_TOKEN="$OPENAI_API_KEY"
export OCR_LLM_MODEL="gpt-4.1"
export OCR_LLM_PROTOCOL=openai
ocr llm test
```

### Mevcut ortam değişkenlerini kullanma {#reuse-existing-environment-variables}

| Alan | Açıklama |
| --- | --- |
| `OCR_LLM_URL` | API uç noktası |
| `OCR_LLM_TOKEN` | API key |
| `OCR_LLM_MODEL` | Model kimliği |
| `OCR_LLM_PROTOCOL` | `anthropic` / `openai` / `openai-responses` · `OCR_USE_ANTHROPIC` yerine geçer. |
| `OCR_LLM_AUTH_HEADER` | Anthropic: `x-api-key` / `Authorization` |
| `OCR_LLM_EXTRA_HEADERS` | `key=value,key2=value2` |
| `OCR_LLM_TIMEOUT` | İstek süresi (saniye), `timeout_sec` yerine geçer. |
| `OCR_LANGUAGE` | `language` boşsa yorum dili. |
| `OCR_HOME` | `~/.opencodereview` · OCR durum verilerini nerede saklar? |

Claude Code: `ANTHROPIC_BASE_URL` + `ANTHROPIC_AUTH_TOKEN` + `ANTHROPIC_MODEL`.

## Sağlayıcı ayarları {#provider-options}

Hazır sağlayıcılar için `providers.<name>`, özel ağ geçitleri için `custom_providers.<name>` kullanın. Adında nokta varsa önce sağlayıcıyı seçin.

### Sağlayıcı adı eşleştirme {#provider-name-matching}

`ocr config`, etkileşimli seçim menüleri ve `review` ile `scan` komutlarındaki `--provider`, kayıtlı sağlayıcıyı bulmak için aynı kuralları kullanır.

- Büyük/küçük harf dahil tam eşleşen anahtar önceliklidir. Tam eşleşme yoksa büyük/küçük harfe duyarsız tek eşleşme, kayıtlı anahtarı ve yazımını korur.
- Kayıtlı eşleşme yoksa mevcut oluşturma/bulunamadı kuralları geçerlidir. Yerleşik sağlayıcının ilk kayıtlı ayarlarında kayıt defterindeki yazım (`openai`), yeni özel sağlayıcıda girilen yazım (`My-Gateway`) kullanılır.
- Birden fazla eşleşme varsa kayıtlı yazımı tam olarak kullanın. Örneğin eski `OpenAI` ve `openai` girdileri birlikte varsa `OPENAI`, herhangi bir yazma veya model isteğinden önce adları sıralayarak belirsizlik bildirir. Aynı kural özel sağlayıcılar için de geçerlidir.

Bir girdiyi okumak, seçmek veya düzenlemek adını değiştirmek değildir: OCR anahtarları sessizce taşımaz veya birleştirmez; model kimlikleri değişmez. Açıkça özel sağlayıcı oluşturma veya yeniden adlandırma, büyük/küçük harfe duyarsız biçimde başka bir sağlayıcıyla çakışmayı reddeder; yerleşik adlar her iki işlem için de ayrılmıştır.

TUI'nin Official sekmesinde her ön ayar için bir satır vardır; her eski kayıtlı anahtar için ayrı satır yoktur. Yalnızca büyük/küçük harfle ayrılan eski yerleşik girdiler arasında geçiş yapmak için `ocr config set provider <name>` komutunda kayıtlı yazımı tam olarak kullanın.

### Yerleşik sağlayıcının temel URL'sini değiştirme {#overriding-a-built-in-provider-s-base-url}

Ağ geçidine kimlik bilgileri ve kod gönderilir. Yalnızca güvenilir geçit kullanın. ChatGPT adresi değiştirilemez. [ChatGPT ile giriş önizlemesi](../chatgpt-preview/)

```bash
ocr config set providers.openai.url https://gateway.example.com/v1
```

### Özel sağlayıcılar {#custom-providers}

| `protocol` | API | `url` |
| --- | --- | --- |
| `openai` | Chat Completions | `https://api.openai.com/v1` |
| `openai-responses` | Responses | `https://api.openai.com/v1` |
| `anthropic` | Messages | `https://api.anthropic.com` |
| `anthropic-bedrock` | Amazon Bedrock | `aws_region` |

İstek yolu yerine API kök adresini girin. Araç çağrısı destekleyen Ollama örneği:

```bash
ocr config set provider ollama
ocr config set custom_providers.ollama.protocol openai
ocr config set custom_providers.ollama.url http://127.0.0.1:11434/v1
ocr config set custom_providers.ollama.model qwen3:32b
ocr config set custom_providers.ollama.api_key ollama
ocr llm test
```

### AWS Bedrock {#aws-bedrock}

Varsayılan `anthropic-bedrock` API anahtarı yerine AWS kimlik bilgilerini kullanır. Bölgenizde geçerli bir model veya çıkarım profili seçin.

| Alan | Anlamı |
| --- | --- |
| `providers.bedrock.aws_region` | İsteği karşılayan `bedrock-runtime` sunucusunun bölgesi. Ayarlanmamışsa `AWS_REGION` veya etkin profil kullanılır. |
| `providers.bedrock.aws_profile` | Kimlik bilgilerini sağlayan adlandırılmış profil. Ayarlanmamışsa `AWS_PROFILE` veya mevcut zincir kullanılır. |

<details>
<summary>AWS CLI · Bedrock</summary>

```bash
aws bedrock list-inference-profiles --region us-west-2
```

`BEDROCK_MODEL_ID` için seçilen profil kimliğini girin.

```bash
ocr config set provider bedrock
ocr config set providers.bedrock.aws_region us-west-2
ocr config set model "$BEDROCK_MODEL_ID"
```

</details>

### CC-Switch kullanımı {#using-cc-switch}

- Anthropic: `ocr config set providers.anthropic.url http://127.0.0.1:15721`
- OpenAI: `ocr config set providers.openai.url http://127.0.0.1:15721/v1`

## API anahtarını komuttan alma {#api-key-from-a-command}

Anahtar önceliği: `api_key` → `api_key_cmd` → hazır sağlayıcının ortam değişkeni. Özel sağlayıcılarda otomatik ortam değişkeni yoktur.

Komut kabukta çalışır. Yalnızca güvenilir ayar dosyaları kullanın. 60 saniyede başarıyla tamamlanıp boş olmayan bir satır (en fazla 64 KiB) yazmalıdır. Hata olursa başka anahtar denenmez.

```bash
ocr config set providers.anthropic.api_key_cmd "op read op://dev/anthropic/api-key"
```

<details>
<summary>macOS · Linux</summary>

macOS

```bash
ocr config set providers.anthropic.api_key_cmd "security find-generic-password -s ocr-anthropic -w"
```

Linux

```bash
ocr config set providers.anthropic.api_key_cmd "secret-tool lookup service ocr-anthropic"
```

</details>

## Zaman aşımları {#timeouts}

Kısa süre önceliklidir. `LLM request timeout` için yalnızca `--timeout` değerini artırmak yetmez.

| Seçenek | Varsayılan | Açıklama |
| --- | --- | --- |
| `--timeout` | 15 dakika | Yeniden deneme dahil görev başına. İncelemede seviyeye göre 15/30/45 dakika. `0` sınırsız. |
| `timeout_sec` | 300 saniye | Tek model isteği. `0` varsayılan. |
| `OCR_LLM_TIMEOUT` | — | Sağlayıcı süresini saniye olarak geçersiz kılar. |

```bash
ocr config set providers.openai.timeout_sec 600
```

### Yeniden deneme sayısı {#retry-attempts}

`max_retries` istek başına yeniden deneme sayısıdır (0–10, varsayılan 5). `0` kapatır. ChatGPT aboneliği ve zaman aşımına uğrayan istekler tekrar denenmez. Yavaş modellerde `timeout_sec` değerini artırın.

```bash
ocr config set providers.openai.max_retries 1
```

### Ek yeniden deneme durum kodları {#additional-retry-status-codes}

408, 409, 429 ve 5xx zaten yeniden denenir. Diğer 4xx kodlarını yalnızca sağlayıcı geçici hatalar için kullanıyorsa ekleyin.

`ocr config set custom_providers.gateway.retry_codes 400,403`

## İstem sınırı {#prompt-limit}

`max_tokens` alt görev girdisini sınırlar, çıktıyı veya toplam maliyeti değil. CLI seçeneği yalnızca o işlem için geçerlidir.

Varsayılan: `review` 200.000, `scan` 58.888 token.

İnceleme ve analizin esnek bütçeleri ayrıdır. `0` sınırsızdır. Sonuçların tam olduğunu doğrulayın.

```bash
ocr review --analysis --max-tokens-budget 100000 --analysis-max-tokens-budget 30000
```

### İnceleme çabası {#review-effort}

`low` / `medium` / `high` · [Kod incelemesi](../review/#effort)

```bash
ocr review --effort high
```

## Sağlayıcıya özgü alanları gönderme {#send-vendor-specific-fields}

`extra_body` bir JSON nesnesi, `extra_headers` virgülle ayrılmış `anahtar=değer` çiftleri alır. Yalnız desteklenen alanları kullanın.

### İstem önbelleği için oturum yakınlığı {#session-affinity-for-prompt-caching}

Her iki alanda da `{ocr_session_key}` konuşmaya özgü sabit bir anahtar sağlar.

```bash
ocr config set providers.openai.extra_body '{"prompt_cache_key":"{ocr_session_key}"}'
```

```bash
ocr config set custom_providers.gateway.extra_headers "x-session-affinity={ocr_session_key}"
```

## `ocr config unset` {#reset-settings}

Tek alan için özel sağlayıcıda da `providers.<name>.<field>` kullanın. `unset custom_providers.<name>` kaydı siler. `unset provider` sağlayıcı ve model seçimini kaldırır.

`ocr config unset custom_providers.<name>` için, noktalar dahil kayıtlı adın tamamıyla tam eşleşme önceliklidir. Adın tamamına büyük/küçük harfe duyarsız eşleşme, mevcut kayıtlı sağlayıcının geçerli bir yardımcı alan yoluyla çakışırsa belirsiz olarak reddedilir; henüz yapılandırılmamış bir ön ayar tek başına çakışan alan yolu sayılmaz.

`timeout_sec` · `max_retries` · `retry_codes` · `extra_body` · `extra_headers`

```bash
ocr config unset providers.openai.timeout_sec
```

## OCR durum verilerini nerede saklar? {#where-ocr-stores-state}

Ayar, inceleme ve görüntüleyici için `OCR_HOME` değişkenine aynı mutlak yolu verin. Veriler otomatik taşınmaz. GitHub PR yardımcısında `OCR_HOME` boş veya tanımsız olmalıdır.

| Alan | Açıklama |
| --- | --- |
| `config.json` | [Model yapılandırma](../configuration/) |
| `rule.json` | [İnceleme kuralları](../review-rules/) |
| `sessions/` | [Oturum görüntüleyicisi](../viewer/) |
| `raw/` | [`OCR_RAW_LOGGING`](../telemetry/#content-logging) |

`OCR_HOME` proje kurallarını ve npm güncelleme dosyalarını taşımaz. [Yükleme](../installation/)
