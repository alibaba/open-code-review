---
title: Dosya taraması
---

Değişiklikler için `ocr review`, değişiklik olmasa bile dosyaların tamamı için `ocr scan` kullanın. [Kod incelemesi](../review/)

## Tek dizinle başlayın {#directory}

`src` yerine depo köküne göre yolu yazın. Tam içeriği modele göndermeden önce dosya ve satır sayısına bakın.

```bash
ocr scan --path src --preview
```

Kapsamı doğrulayın, modeli ayarlayın ve `--preview` olmadan çalıştırın. [Model yapılandırma](../configuration/)

```bash
ocr scan --path src
```

## Dosya veya dizin seçin {#paths}

```bash
ocr scan --path src/api,src/checkout.ts
```

## Üretilen dosyaları hariç tutun {#exclude}

```bash
ocr scan --path src --exclude '**/generated/**,*.pb.go'
```

[İnceleme kuralları](../review-rules/)

## Depoyu tarayın {#repository}

`--path` olmadan tüm uygun dosyalar taranır. Büyük projelerde önce kapsamı önizleyin ve token kullanımını denetlemek için küçük gruplar halinde tarayın.

Toplam token tüketimini `--max-tokens-budget` ile sınırlayın. Sonuçlar kısmi olabileceği için kapsamı ve uyarıları kontrol edin. [CLI başvurusu](../cli-reference/)

```bash
ocr scan --preview
```

```bash
ocr scan
```

## Yarım kalan işe devam edin {#resume}

Oturum kimliğini bulup aynı kapsamı kullanın. Girdi değiştiyse yeni işlem başlatın.

```bash
ocr session list
ocr scan --path src --resume <session-id>
```

[Oturum görüntüleyicisi](../viewer/) · [CLI başvurusu](../cli-reference/)
