---
title: Sık sorulan sorular
---

## Yapılandırma ve başlangıç {#configuration-startup}

### `no valid LLM endpoint configured` {#no-valid-llm-endpoint-configured}

Terminalde `ocr config provider` çalıştırın. Ajanın modeli için görev devri modunu seçin. [Model yapılandırma](../configuration/) · [Görev devri modu](../integrations/delegate/)

### `ocr llm test` yanlış kaynağı gösteriyor {#ocr-llm-test-shows-the-wrong-source}

`Source` satırına bakın. Kayıtlı sağlayıcı ortam adresinden önceliklidir. Tek seferlik değişiklik için `--provider` kullanın. [Gelişmiş ayarlar](../advanced-configuration/#configuration-file)

### `ocr llm test` 401 / 403 veriyor {#401-403-from-ocr-llm-test}

Anahtarın seçili sağlayıcıya ait olduğunu, süresini ve model erişimini kontrol edin. Bilgileri ajan sohbetinde değil yerel olarak ayarlayın.

```bash
ocr llm test
```

### `not a git repository` {#not-a-git-repository}

Git deposunda çalıştırın veya `--repo /path/to/repo` belirtin.

### “No tool calls parsed” (yerel modeller / Ollama) {#no-tool-calls-parsed-local-models-ollama}

Model ve uç noktanın araç çağrılarını desteklediğini doğrulayın. Yavaş yerel modeller için zaman aşımını kontrol edin. [Gelişmiş ayarlar](../advanced-configuration/#timeouts)

## Filtreleme ve kurallar {#filtering-rules}

### Dosyam incelenmiyor {#my-file-isn-t-being-reviewed}

Aynı komuta `--preview` ekleyerek modeli çağırmadan dışlama nedenlerini görün. Son commit için:

```bash
ocr review --commit HEAD --preview
```

[İnceleme kuralları](../review-rules/#how-files-are-filtered)

### Özel kuralım uygulanmıyor {#my-custom-rule-isn-t-firing}

`Source` ve `Pattern` değerlerine bakın. İlk eşleşme geçerlidir; özel yolu önce yazın.

```bash
ocr rules check src/api/user.go
```

## İncelemeler {#reviews}

### Dosyada sıfır yorum var; gerçekten incelendi mi? {#a-file-shows-zero-comments-was-it-actually-reviewed}

`ocr viewer` içindeki **Files Reviewed** listesine bakın. İncelenen dosyada yorum olmayabilir. [Oturum görüntüleyicisi](../viewer/)

### Token eşiği aşıldı {#token-threshold-exceeded}

Büyük değişiklikleri küçük commit’lere ayırın veya üretilen dosyaları hariç tutun. Sınırı artırmadan önce kapsamı daraltın.

### İnceleme planlamasını nasıl etkinleştiririm? {#how-do-i-enable-review-planning}

İnceleme planlaması varsayılan olarak kapalıdır. `ocr review --plan` kullanıldığında OCR, planlama gerekip gerekmediğine her grup için ayrı ayrı karar verir. Bu seçenek yalnızca geçerli çalıştırma için uygulanır.

### “Max tool requests reached” {#max-tool-requests-reached}

Araç turu sınırına ulaşıldı. `--max-tools` değerini artırmadan önce tekrarlanan hatalara bakın. [Oturum görüntüleyicisi](../viewer/)

### Bulgular varken komut neden başarısız oldu? {#some-sub-agents-fail-why-is-the-exit-code-non-zero}

Zaman aşımı veya sağlayıcı hatası bazı değişiklikleri inceleme dışında bırakabilir. Yeniden denemeden önce uyarıları ve `manifest.coverage.failed` alanını kontrol edin. [Çıkış kodları](../cli-reference/#exit-codes)

## Çıktı ve entegrasyon {#output-integration}

### `--audience agent` hâlâ ilerleme satırları gösteriyor {#audience-agent-still-has-progress-lines}

`--audience agent` ilerlemeyi gizler, stderr hatalarını değil. JSON çıktısını ayrı kaydedin:

```bash
ocr review --audience agent --format json -o review.json
```

### `comments: []` {#json-output-is-filesreviewed-0-comments}

`skipped` inceleme yapılmadığı anlamına gelir. `complete` ise seçilen dosyalar incelenmiş ve bulgu bildirilmemiştir. [JSON](../cli-reference/#json)

### Oturum JSONL dosyaları nerede? {#where-do-session-jsonls-live}

`<OCR_HOME>/sessions/` (`~/.opencodereview/sessions/`) · [Gelişmiş ayarlar](../advanced-configuration/)

## Performans ve maliyet {#performance-cost}

### Token kullanımını nasıl görebilirim? {#how-can-i-tell-what-tokens-cost-what}

`ocr viewer` → **Token Usage** · [Oturum görüntüleyicisi](../viewer/) · [Telemetri](../telemetry/)

### LLM çağrılarını nasıl azaltırım? {#how-do-i-reduce-llm-calls}

Üretilen dosyaları dışlayıp hızlı kontrol için `--effort low` kullanın. Büyük değişikliklerde token bütçesi belirleyip kapsamı kontrol edin. [Gelişmiş ayarlar](../advanced-configuration/)

```bash
ocr review --effort low --exclude '**/generated/**'
```

## Gizlilik ve güvenlik {#privacy-security}

### OCR kodumu bir yere gönderiyor mu? {#does-ocr-send-my-code-anywhere}

`review` değişiklikleri ve ilgili kodu, `scan` dosyaların tamamını sağlayıcıya gönderir. Görev devrinde ajanın modeli kullanılır. Yerel günlükler de kod içerebilir. [Telemetri](../telemetry/#content-logging)

### LLM'ye gitmeden gizli bilgileri maskeleyebilir miyim? {#can-i-redact-secrets-before-they-re-sent-to-the-llm}

OCR dosya içeriğindeki sırları otomatik gizlemez. Göndermeden önce değişikliklerden ve bağlamdan kaldırın. Hassas günlükleri herkese açık kayıtlarda paylaşmayın.

## Diğer {#misc}

### Değişiklik günlüğü nerede? {#where-s-the-changelog}

[GitHub Releases](https://github.com/alibaba/open-code-review/releases)

### Nasıl kaldırırım? {#how-do-i-uninstall}

[Yükleme](../installation/) · [Gelişmiş ayarlar](../advanced-configuration/)
