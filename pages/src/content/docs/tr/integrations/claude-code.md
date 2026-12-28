---
title: Claude Code
---

Birlikte sunulan komutu yükleyerek OCR'yi [Claude Code](https://docs.anthropic.com/en/docs/claude-code) içinde uçtan uca çalıştırın: farkı inceleyin, bulguları sınıflandırın ve uygulanmaya değer düzeltmeleri otomatik uygulayın.

## Yükleme {#install}

Bu iki komutu **Claude Code içinde** çalıştırın:

```bash
/plugin marketplace add alibaba/open-code-review
/plugin install open-code-review@open-code-review
```

Bu işlem `/open-code-review:review` komutunu kaydeder ve `/plugin` üzerinden güncellenebilmesini sağlar.

## İncelemeyi çalıştırma {#usage}

`/open-code-review:review` → [Model yapılandırma](../configuration/)

`/open-code-review:delegate-review` → [Görev devri modu](../integrations/delegate/)

```
/open-code-review:review
/open-code-review:review review this PR against main
/open-code-review:review focus on race conditions in commit abc123
```

<details>
<summary>Komut ne yapar?</summary>

Komut istemi üç adımdan oluşur:

1. **İncelemeyi çalıştırma.** İsteğinizden çıkarılan seçeneklerle `ocr review --audience agent` çağırır. Gereksinim bağlamı verdiyseniz isteğe bağlı `--background` ekler. Çıktı 5 dakikalık zaman aşımıyla alınır.
2. **Filtreleme ve değerlendirme.** Her yorumu **High** / **Medium** / **Low** olarak sınıflandırır. Güveni düşük yorumlar (olası yanlış pozitifler, önemsiz ayrıntılar, bağlamı eksik bulgular) sessizce elenir; kalanlar gösterilir.
3. **Düzeltme.** Uygulanmaya değer High/Medium bulgularını otomatik düzeltir. [Ajan becerisi](../agent-skill/)nden farklı olarak bu komut **varsayılan olarak otomatik düzeltir**; “incele ve düzenle” iş akışı için uygundur, yalnızca farkı göstermek için değil.

Kod değiştirilmeden önce sorulmasını veya değerlendirme ölçütlerinin değiştirilmesini istiyorsanız istemin yerel kopyasını düzenleyin. Claude Code komutları her çağrıda yeniden okur; yeniden başlatma gerekmez.

</details>

<details>
<summary>Komut dosyasını doğrudan kopyalama</summary>

Eklenti mağazasını kullanmak istemiyorsanız komut dosyasını doğrudan `.claude/commands/` dizinine yerleştirin. Komut `/open-code-review` adıyla kaydedilir (`:review` son eki olmadan).

**Proje düzeyinde** (ekibin paylaşması için depoyla birlikte commit'e ekleyin):

```bash
mkdir -p .claude/commands
curl -o .claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

**Kullanıcı düzeyinde** (makinedeki tüm projelerde kullanılabilir):

```bash
mkdir -p ~/.claude/commands
curl -o ~/.claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

</details>

[Sık sorulan sorular](../faq/)
