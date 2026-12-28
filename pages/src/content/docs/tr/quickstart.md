---
title: Hızlı başlangıç
---

İlk kod incelemenizi bir Git deposunda çalıştırın. İki yöntem de Git 2.41+ ve `ocr` CLI gerektirir.

<!-- agent -->

## 1. Becerileri yükleyin {#install-skills}

Projenizde komutu çalıştırıp ajanınızı (Claude Code, Codex, Cursor vb.) ve aşağıdaki becerileri seçin.

```bash
npx skills add alibaba/open-code-review
```

`ocr` eksikse ajan izinle yükleyebilir. Elle kurulum: [Yükleme](../installation/).

## 2. İncelemeyi kimin yapacağını seçin {#choose-mode}

- **Yerel OCR modu (önerilen)** `open-code-review` — OCR’nin özel inceleme ajanı, sorunların yerini belirleme ve bulguları yeniden kontrol etme dahil tüm incelemeyi yürütür. İlk kullanımdan önce terminalde `ocr config provider` ile modeli ayarlayın.
- **Görev devri modu** `open-code-review-delegate` — Ajanınızın modelini ve kotasını kullanır. Ayrı OCR kimlik bilgisi gerekmez.

## 3. Ajanınızdan inceleme isteyin {#ask-agent}

Ajanınıza aşağıdaki isteklerden birini gönderin. Görev devri modunda `open-code-review` yerine `open-code-review-delegate` kullanın.

**Yerel değişiklikleri inceleyin**

```text
Yerel değişikliklerimi open-code-review ile incele.
```

**GitHub PR incelemesi**

Örnekteki adresi incelemek istediğiniz PR’ın tam bağlantısıyla değiştirin. PR incelemek için GitHub CLI (`gh`) ile oturum açın. Yerel OCR modu ayrıca Python 3 gerektirir.

```text
Bu PR’ı open-code-review ile incele: https://github.com/alibaba/open-code-review/pull/2471
```

Ajanın raporunda incelenen dosyaları, bulguları ve doğrulanamayan noktaları kontrol edin.

[Kodlama ajanları](../integrations/coding-agents/) · [Görev devri modu](../integrations/delegate/) · [Sık sorulan sorular](../faq/)

<!-- cli -->

## 1. CLI aracını yükleyin {#step-1-install-the-cli}

```bash
npm install -g @alibaba-group/open-code-review
```

Bu komut Node.js gerektirir. Diğer seçenekler: [Yükleme](../installation/).

## 2. Model bağlayın {#step-2-configure-an-llm}

```bash
ocr config provider
```

Sağlayıcıyı seçin, kimliğinizi doğrulayın ve modeli seçin. OCR bağlantıyı otomatik olarak sınar.

## 3. İncelemeyi başlatın {#step-4-run-your-first-review}

İncelemek istediğiniz kapsama göre bir komut seçin. OCR değişiklikleri ve ilgili kodu sağlayıcıya gönderir.

```bash
ocr review  # Henüz commit edilmemiş değişiklikleri incele
```

```bash
ocr review --commit HEAD  # Son commit’i incele
```

```bash
ocr review --from main  # Geçerli dalın main’den ayrıldıktan sonraki commit’lerini incele
```

Modeli çağırmadan kapsamı görmek için seçtiğiniz komuta `--preview` ekleyin. Örneğin: `ocr review --preview`.

Dosya adlarına, satır numaralarına ve özete bakın. Örnek:

```text
─── src/checkout.ts:24 ───
An empty cart passes this check.
[ocr] Summary: 1 file(s) reviewed, 1 comment(s), ...
```

[Kod incelemesi](../review/) · [Dosya taraması](../scan/) · [Oturum görüntüleyicisi](../viewer/) · [Sık sorulan sorular](../faq/)
