---
title: Komut (Claude Code eklentisi)
sidebar:
  order: 2
---

Birlikte sunulan komutu yüklediğinizde [Claude Code](https://docs.anthropic.com/en/docs/claude-code) içinde OCR ile değişiklikleri inceleyebilirsiniz. Komut, OCR bulgularını doğrular ve güvenli, uygun düzeltmeleri varsayılan olarak uygular.

## Depoda neler var? {#what-ships-in-the-repo}

Depo, [`plugins/open-code-review/claude-code/`](https://github.com/alibaba/open-code-review/tree/main/plugins/open-code-review/claude-code) altında bir Claude Code eklentisi içerir. Komut istemi [`plugins/open-code-review/claude-code/commands/review.md`](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/claude-code/commands/review.md) dosyasındadır ve aşağıdaki iş akışının esas kaynağıdır.

## Yükleme {#install}

### Seçenek 1: Eklenti mağazası (önerilen) {#option-1-plugin-marketplace-recommended}

Bu iki komutu **Claude Code içinde** çalıştırın:

```bash
/plugin marketplace add alibaba/open-code-review
/plugin install open-code-review@open-code-review
```

Bu işlem `/open-code-review:review` komutunu kaydeder ve `/plugin` üzerinden güncellenebilmesini sağlar.

### Seçenek 2: Komut dosyasını doğrudan kopyalama {#option-2-copy-the-command-file-directly}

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

### Komut desteği olan diğer ajanlar {#other-agents-with-command-support}

Komut dosyası tek bir ön bilgi alanı içeren düz Markdown'dır; Claude Code'a özgü değildir. Ajanınız benzer bir **komut** düzenini destekliyorsa (bir dizindeki Markdown istemlerini çağrılabilir komutlar olarak yüklüyorsa), yukarıdaki kopyalama yöntemiyle yükleyin: `open-code-review.md` dosyasını ajanın komut okuduğu dizine yerleştirip kendi çağırma yöntemiyle çalıştırın. İstem gövdesi ajandan bağımsızdır; modele hangi `ocr` seçeneklerini kullanacağını ve çıktıyı nasıl değerlendireceğini anlatır.

> **İpucu:** Ayrı bir LLM yapılandırmak istemiyorsanız [görev devri modunu](../delegate/) deneyin. Modeli ana ajan (Claude Code) sağlar; ek LLM kurulumu gerekmez.

## Kullanım {#use}

Claude Code'da komutu adıyla çağırın. Eklenti mağazasından yüklediyseniz `/open-code-review:review`, dosyayı doğrudan kopyaladıysanız `/open-code-review` kullanın:

```
/open-code-review:review
/open-code-review:review review this PR against main
/open-code-review:review focus on race conditions in commit abc123
```

İstem, isteğinizi çözümleyerek uygun `ocr review` seçeneklerini seçer: argüman yoksa çalışma alanı modu (hazırlanmış, hazırlanmamış ve izlenmeyen değişiklikler), commit belirtilmişse `--commit`, dal aralığı belirtilmişse `--from` / `--to`. OCR seçeneklerini doğrudan da geçebilirsiniz (ör. `/open-code-review:review --commit abc123` veya `--from main --to feature`).

## Komut ne yapar? {#what-the-command-does}

1. **İncelemeyi çalıştırma.** İsteğinize uygun seçeneklerle `ocr review --audience agent --format json` komutunu çalıştırır. Gereksinim bağlamını `--background` ile verebilirsiniz. `--format` açıkça belirtilirse seçilen çıktı biçimi kullanılır. Bekleme süresi OCR'nin zaman aşımı ayarına, inceleme yoğunluğuna ve grup sayısına göre belirlenir.
2. **Bulguları doğrulama ve raporlama.** OCR'nin her bulgusunu incelenen kodla karşılaştırır ve özgün önem derecesini (`critical`, `high`, `medium`, `low`) korur. Bulguları **Reproduced (yeniden üretildi)** ve **Uncertain (kesinleşmedi)** başlıkları altında raporlar, belirsizliğin nedenini açıklar. Kanıtların aksini gösterdiği bulguları rapora almaz. Bulgu olmasa bile inceleme kapsamını ve incelenemeyen kısımları bildirir.
   Bir commit veya aralık incelemesinde `--analysis` belirtirseniz komut, analiz Markdown'ını ayrı gösterir ve yürütme durumuyla modelin bildirdiği tamamlanma durumunu birbirinden ayırır.
3. **Düzeltme.** Komut, doğrulanmış ve düzeltme gerektiren bulgular için güvenli ve kapsamı belirli düzeltmeleri varsayılan olarak uygular. Çalışma ağacındaki ilgili kod incelenen kodla eşleşmeli ve mevcut değişiklikler korunabilmelidir. Tüm düzenlemeleri atlamak için “yalnızca incele” veya “dosyaları değiştirme” diye belirtin.

Komutun varsayılan davranışını değiştirmek için yerel istemi düzenleyin. Claude Code dosyayı her çağrıda yeniden okur.

## Ayrıca bakın {#see-also}

- Düzeltmeleri uygulamadan önce izin istenmesini istiyorsanız [Ajan becerisini](../agent-skill/) kullanın.
