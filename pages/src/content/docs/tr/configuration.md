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
- GitLab CI, Bitbucket Pipelines, CodeUp CI ve GitFlic CI: `OCR_LANGUAGE=Japanese` CI değişkenini ayarlayın. GitLab örneği, eski CLI sürümleriyle uyumluluk için bu değeri yapılandırma dosyasına da yazar.
- Gerrit: örnekte sabitlenen OCR `1.14.0` sürümü `OCR_LANGUAGE` değişkenini okumaz. İncelemeden önce `ocr config set language Japanese` komutunu çalıştırın.

## Yerleşik sağlayıcılar {#built-in-providers}

Aşağıdaki sağlayıcılar, temel URL ve protokol önceden ayarlanmış olarak gelir. Çoğu API anahtarı gerektirir. `providers.<name>.api_key` ayarlanmamışsa ilgili ortam değişkeni kullanılır. `chatgpt` sağlayıcısı ise `ocr auth login` ile oluşturulan ChatGPT kimlik bilgilerini kullanır.

| Ad                    | Protokol          | Temel URL                                                            | API anahtarı ortam değişkeni    |
| --------------------- | ----------------- | -------------------------------------------------------------------- | ------------------------------- |
| `anthropic`           | anthropic         | `https://api.anthropic.com`                                          | `ANTHROPIC_API_KEY`             |
| `bedrock`             | anthropic-bedrock | `aws_region` değerinden türetilir                                    | — (AWS kimlik bilgisi zinciri)  |
| `chatgpt`             | openai-responses  | `https://api.openai.com/v1`                                          | uygulanmaz (ChatGPT ile giriş)  |
| `openai`              | openai            | `https://api.openai.com/v1`                                          | `OPENAI_API_KEY`                |
| `openai-responses`    | openai-responses  | `https://api.openai.com/v1`                                          | `OPENAI_RESPONSES_API_KEY`      |
| `openrouter`          | openai            | `https://openrouter.ai/api/v1`                                       | `OPENROUTER_API_KEY`            |
| `gemini`              | openai            | `https://generativelanguage.googleapis.com/v1beta/openai`            | `GEMINI_API_KEY`                |
| `dashscope`           | openai            | `https://dashscope.aliyuncs.com/compatible-mode/v1`                  | `DASHSCOPE_API_KEY`             |
| `dashscope-tokenplan` | openai            | `https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1` | `DASHSCOPE_TOKENPLAN_KEY`       |
| `qwen-cloud`          | openai            | `https://token-plan.maas.qwencloudapi.com/compatible-mode/v1`        | `QWEN_CLOUD_API_KEY`            |
| `volcengine`          | openai            | `https://ark.cn-beijing.volces.com/api/v3`                           | `ARK_API_KEY`                   |
| `deepseek`            | openai            | `https://api.deepseek.com`                                           | `DEEPSEEK_API_KEY`              |
| `tencent-tokenhub`    | openai            | `https://tokenhub.tencentmaas.com/v1`                                | `TENCENT_TOKENHUB_API_KEY`      |
| `hy-tokenplan`        | openai            | `https://tokenhub.tencentmaas.com/plan/v3`                           | `TENCENT_HUNYUAN_TOKENPLAN_KEY` |
| `iflytek`             | openai            | `https://spark-api-open.xf-yun.com/v1`                               | `SPARK_API_KEY`                 |
| `kimi`                | openai            | `https://api.moonshot.cn/v1`                                         | `MOONSHOT_API_KEY`              |
| `kimi-global`         | openai            | `https://api.moonshot.ai/v1`                                         | `MOONSHOT_GLOBAL_API_KEY`       |
| `z-ai`                | openai            | `https://open.bigmodel.cn/api/paas/v4`                               | `Z_AI_API_KEY`                  |
| `mimo`                | openai            | `https://api.xiaomimimo.com/v1`                                      | `MIMO_API_KEY`                  |
| `minimax`             | openai            | `https://api.minimax.io/v1`                                          | `MINIMAX_GLOBAL_API_KEY`        |
| `minimax-cn`          | openai            | `https://api.minimaxi.com/v1`                                        | `MINIMAX_API_KEY`               |
| `baidu-qianfan`       | openai            | `https://qianfan.baidubce.com/v2`                                    | `QIANFAN_API_KEY`               |
| `siliconflow`         | openai            | `https://api.siliconflow.com/v1`                                     | `SILICONFLOW_GLOBAL_API_KEY`    |
| `siliconflow-cn`      | openai            | `https://api.siliconflow.cn/v1`                                      | `SILICONFLOW_API_KEY`           |
| `novita`              | openai            | `https://api.novita.ai/openai`                                       | `NOVITA_API_KEY`                |
| `xai`                 | openai            | `https://api.x.ai/v1`                                                | `XAI_API_KEY`                   |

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
