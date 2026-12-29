---
title: Katkıda bulunma
---

Küçük bir değişiklikle başlayın, yerel olarak doğrulayın ve `main` dalına bir PR açın. Tüm kurallar için [CONTRIBUTING.md](https://github.com/alibaba/open-code-review/blob/main/docs/i18n/CONTRIBUTING.tr-TR.md) dosyasına bakın.

## Katkı yolları {#ways-to-contribute}

| Amaç | Başlangıç noktası |
|---|---|
| Hatayı tekrarlama adımlarıyla bildirin | [Issues](https://github.com/alibaba/open-code-review/issues/new/choose) |
| Geliştirmeden önce fikrinizi tartışın | [Discussions](https://github.com/alibaba/open-code-review/discussions/categories/ideas) |
| İlk görevinizi seçin | [good first issue](https://github.com/alibaba/open-code-review/labels/good%20first%20issue) |
| İnceleme akışını izleyin | [Mimari](../architecture/) · [Yerleşik araçlar](../tools/) |
| Yerleşik kural deseni ekleyin | [system_rules.json](https://github.com/alibaba/open-code-review/blob/main/internal/config/rules/system_rules.json) · [rule_docs](https://github.com/alibaba/open-code-review/tree/main/internal/config/rules/rule_docs) |
| Yerleşik araç geliştirin | [tools.json](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json) · [Go](https://github.com/alibaba/open-code-review/tree/main/internal/tool) · [Görev şablonları](https://github.com/alibaba/open-code-review/tree/main/internal/config/template) |

## Yerel geliştirme {#local-development}

[Go 1.26.10 veya üstünü](https://go.dev/dl/), Git ve Make araçlarını kurun. [Depoyu çatallayın](https://github.com/alibaba/open-code-review/fork) ve `YOUR_USERNAME` yerine GitHub kullanıcı adınızı yazın.

```bash
git clone https://github.com/YOUR_USERNAME/open-code-review.git
cd open-code-review
git remote add upstream https://github.com/alibaba/open-code-review.git
git switch -c docs/clarify-setup
make build
./dist/opencodereview review --commit HEAD --preview
```

Önizleme, modeli çağırmadan son commit'te hangi dosyaların inceleneceğini gösterir. Windows'ta `dist\opencodereview.exe` kullanın.

| Komut | İşlev |
|---|---|
| `make build` | CLI'ı `dist/` altında derler |
| `make check` | Biçimlendirme ve statik denetim |
| `make test` | Go testlerini veri yarışı algılayıcısıyla çalıştırır |
| `make coverage` | %90 kapsam eşiğini denetler |

Web sitesi için `pages/` dizininde önce `npm install`, ardından `npm run dev` çalıştırın. VS Code ve IntelliJ IDEA eklentileri `extensions/` altındadır.

## Belge yazımı {#writing-guides}

- Önce okuyucunun amacını, çalıştırabileceği bir örneği ve beklenen sonucu verin.
- OCR'ın bugün nasıl çalıştığını anlatın. Uyumluluğu bozan değişiklikleri ve geçiş adımlarını sürüm notlarına yazın. Bunlara yalnızca güncel kullanımı veya veri güvenliğini etkiliyorsa kılavuzda da yer verin.
- `pages/src/content/docs/` altındaki tüm çevirileri ve ilgili bağlantıları güncelleyin. Bağlantıları `pages/` içinde `npm test` ile doğrulayın.

## Yapay zekâ destekli geliştirme {#ai-assisted-development}

- **İlk issue veya PR açıklamasında** yapay zekâ kullanımını, araçları ve modelleri belirtin. Commit'lerde yapay zekâya atıfta bulunmayın.
- Her satırı anlayın. İnceleme istemeden önce üretilen tüm kodu ve metni kendiniz denetleyin. Tekrarlayan yapay zekâ düzeltmelerinden kaçının.
- Proje sorumlularına kendi bilginizle yanıt verin. Yanıtlarda yapay zekâyı yalnızca çeviri veya dil düzeltmesi için kullanın.

Bu şartları karşılayamıyorsanız issue veya PR'ı kapatın.

## PR gönderme {#pull-request}

1. Büyük değişiklikleri önce bir issue'da tartışın. Her PR tek amaca odaklansın. Davranış değişirse testleri ve belgeleri güncelleyin.
2. LF satır sonlarını koruyun. Yeni kaynaklara `make license-add` ile SPDX başlığı ekleyin. `make check`, `make test` ve `make build` çalıştırın.
3. Commit mesajları ve PR başlığı için `docs(cli): clarify setup` gibi kısa bir Conventional Commits ifadesi kullanın. CI atlama yönergeleri eklemeyin.
4. Dalı kendi çatalınıza gönderin, PR şablonunu doldurun ve CI sonucunu kontrol edin. İlk PR'da botun bağlantısından Alibaba Open Source CLA'yı imzalayın.
