---
title: Model yapılandırma
---

CLI veya yerleşik beceri için bir kez ayarlayın. İncelemeyi ajana devrediyorsanız bu adımı atlayın. [Görev devri modu](../integrations/delegate/)

## Model yapılandırma {#configuring-a-model}

```bash
ocr config provider
```

Sağlayıcıyı seçin, kimliğinizi doğrulayın ve modeli seçin. OCR bağlantıyı sınar. Daha sonra model değiştirmek için:

```bash
ocr config model
```

## Bağlantıyı doğrulama {#verify-connectivity}

```bash
ocr llm test
```

[Sık sorulan sorular](../faq/) · [Gelişmiş ayarlar](../advanced-configuration/)

## ChatGPT ile giriş önizlemesi {#sign-in-with-chatgpt-preview}

Bu önizleme, herkese açık Responses API için yerleşik `chatgpt` sağlayıcısını ekler. API anahtarı ortam değişkeni yoktur. Giriş, onay ve kullanım kısıtları için [ChatGPT önizleme kılavuzuna](../chatgpt-preview/) bakın.

## İnceleme dilini ayarlama {#configuring-the-review-language}

Yapılandırma dosyasını değiştirmeden yalnızca bu incelemenin yorumlarını Japonca almak için dosyadaki `language` alanını tanımsız veya boş bırakın:

```bash
OCR_LANGUAGE=Japanese ocr review
```

Sonraki incelemelerde Türkçe yorum almak istiyorsanız bunun yerine dili dosyaya kaydedin:

```bash
ocr config set language Türkçe
```

Dosyadaki `language` değeri boş değilse `OCR_LANGUAGE` değişkeninden önce gelir. İkisi de bir dil belirtmiyorsa yorumlar İngilizce yazılır.

- GitHub Actions: Action girdisini `language: Japanese` olarak ayarlayın.
- GitLab CI, Bitbucket Pipelines, CodeUp CI, GitFlic CI ve Azure Pipelines: CI değişkenini `OCR_LANGUAGE=Japanese` olarak ayarlayın.
- Gerrit: [Jenkins örneğinde](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/Jenkinsfile) incelemeden önce `ocr config set language Japanese` çalıştırın.

## Yerleşik sağlayıcılar {#built-in-providers}

Kurulu CLI'ın sağlayıcılarını, protokollerini ve temel URL'lerini `ocr llm providers` ile listeleyin. Tabloda API anahtarları için ortam değişkenleri de yer alır.

`providers.<name>.api_key` ayarlanmamışsa OCR ilgili ortam değişkenini kontrol eder. `chatgpt` için `ocr auth login` kullanın.

<details>
<summary>Sağlayıcı ayarları ve API anahtarı ortam değişkenleri</summary>

| Ad                    | Protokol          | Temel URL                                                            | API anahtarı ortam değişkeni    |
| --------------------- | ----------------- | -------------------------------------------------------------------- | ------------------------------- |
<!-- docs:provider-rows -->

</details>

## Özel ağ geçitleri {#private-gateway}

Özel ağ geçidinin API kökünü ve model kimliğini kullanın. Örnek, araç çağrılarını destekleyen OpenAI Chat Completions içindir. Testten önce adresi ve modeli değiştirin.

```bash
ocr config set provider gateway
ocr config set custom_providers.gateway.url https://gateway.example.com/v1
ocr config set custom_providers.gateway.protocol openai
ocr config set custom_providers.gateway.model my-model
ocr config set custom_providers.gateway.api_key "$GATEWAY_API_KEY"
ocr llm test
```

[Gelişmiş ayarlar](../advanced-configuration/) · [CLI başvurusu](../cli-reference/)
