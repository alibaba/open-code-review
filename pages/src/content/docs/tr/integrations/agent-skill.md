---
title: Agent Skills
---

Platformu ve inceleme yapacak modeli seçin. Her iki mod da Git 2.41+ ve `ocr` CLI gerektirir. [Kodlama ajanları](../integrations/coding-agents/)

## Yükleme {#install}

Beceriyi kullanmak istediğiniz projenin içinde çalıştırın:

```bash
npx skills add alibaba/open-code-review --skill open-code-review
```

Beceri dizini [beceri kaynağından](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md) alınarak projeye eklenir. Beceri düzenini destekleyen kodlama ajanları bir sonraki çağrıda bunu algılar. Son sürüme güncellemek için komutu yeniden çalıştırın.

> **Ön koşullar:** Yerel mod, OCR model sağlayıcısının yerel olarak yapılandırılmasını gerektirir; kimlik bilgilerini sohbete yapıştırmayın. `ocr` eksikse sorun giderme adımları `npm install -g @alibaba-group/open-code-review` ile yüklemeyi açıklar. Yalnızca GitHub PR modu ayrıca Python 3 ve kimliği doğrulanmış `gh` gerektirir. [Yapılandırma](../../configuration/) sayfasına bakın.

## İncelemeyi çalıştırma {#usage}

```text
Yerel değişikliklerimi open-code-review ile incele.
```

Ajan aboneliği için `open-code-review-delegate` seçin. Ajanın kullanım sınırları ve ücretleri geçerlidir.

```bash
npx skills add alibaba/open-code-review --skill open-code-review-delegate
```

```text
Yerel değişikliklerimi open-code-review-delegate ile incele.
```

[GitHub PR](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md) · [Sık sorulan sorular](../faq/)

<details>
<summary>Elle kopyalama (sistem genelinde)</summary>

Proje başına yüklemek yerine genel kullanım için klasörü beceri dizininize kopyalayın:

```bash
mkdir -p ~/.claude/skills
cp -R /path/to/open-code-review/skills/open-code-review ~/.claude/skills/
```

Böylece beceri makinedeki tüm projelerde kullanılabilir.

</details>

### Google Antigravity

Her iki beceri için Git 2.41 veya üzeri ve `ocr` komut satırı aracı gerekir.

```bash
agy plugin install https://github.com/alibaba/open-code-review
```

Eklentiyi yerel bir OCR deposundan kurmak için deponun kök dizininde `bash .antigravity-plugin/install-local.sh` komutunu çalıştırın (Windows'ta Git Bash kullanın). Betik eklenti dosyalarını `HEAD` üzerinden çıkarıp kurar.

`agy plugin list --json` ile her iki becerinin de kurulu olduğunu doğrulayın. İncelemek istediğiniz projenin dizininde `agy` komutunu çalıştırın. Zaten açık olan bir CLI oturumunda inceleme komutları görünmüyorsa `/skills reload` komutunu çalıştırın.

- `/open-code-review`, değişiklikleri OCR'de yapılandırılan modelle inceler.
- `/open-code-review-delegate`, değişiklikleri incelemek ve bulguları raporlamak için Antigravity oturumunun modelini kullanır. [Görev devri modunda](https://open-codereview.ai/docs/delegate) yerel `ocr` aracı dosyaları seçer ve inceleme kurallarını sağlar.

[Kodlama ajanları](../integrations/coding-agents/) · [Görev devri modu](../integrations/delegate/)
