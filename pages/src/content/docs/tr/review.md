---
title: Kod incelemesi
---

Değişiklikler için `ocr review`, değişiklik olmasa bile dosyaların tamamı için `ocr scan` kullanın. [Dosya taraması](../scan/)

## Yerel değişiklikler {#workspace}

Modeli çağırmadan seçilen dosyaları ve hariç tutma nedenlerini görün:

```bash
ocr review --preview
```

Hazırlanan ve hazırlanmayan değişiklikler ile Git’in yok saymadığı izlenmeyen dosyalar kapsama girer. Eksik dosyalar için önce hariç tutma nedenine bakın.

Yerel OCR incelemesi için modeli ayarlayın. Seçili değişiklikler ve ilgili kod sağlayıcıya gönderilir. [Model yapılandırma](../configuration/)

```bash
ocr review
```

## Dal inceleme {#branch}

```bash
ocr review --from main --to HEAD
```

`main` dalından ayrıldıktan sonraki commit’leri inceler, kaydedilmemiş değişiklikleri içermez. `main` yerine temel dalınızı yazın.

## Tek bir commit {#commit}

```bash
ocr review --commit HEAD
```

Önceki bir değişiklik için `HEAD` yerine commit kimliğini yazın.

## Değişikliklerin etkisini inceleyin {#analysis}

Normal inceleme koddaki hataları arar. `--analysis` eklediğinizde OCR aynı anda **davranışın nasıl değiştiğini, kimlerin etkilendiğini ve birleştirmeden önce neleri doğrulamanız gerektiğini** araştırır.

Örneğin bir PR, boş sepetle ödeme yapılmaya çalışıldığında dönen yanıt kodunu `200` yerine `400` olarak değiştirebilir. Bu değişiklik kasıtlı olsa bile eski istemciler hatayı doğru işleyebiliyor mu?

PR dalındayken hedef dal olan `main` ile karşılaştırmak için şu komutu çalıştırın:

```bash
ocr review --from main --analysis
```

Yerel değişiklikleri (`ocr review --analysis`) veya tek bir commit’i (`ocr review --commit HEAD --analysis`) de analiz edebilirsiniz.

`ocr viewer` komutunu çalıştırıp oturumu açın. **Review** sekmesinde bulguları, **Analysis** sekmesinde etki raporunu görebilirsiniz. Dayanakları incelemek için numaralı bağlantıya tıklayın.

> Analiz ek token tüketir ve `--preview`, `--resume` veya `--format sarif` ile birlikte kullanılamaz. İnceleme başarılı olsa bile analiz tamamlanmamış olabilir. **Analysis** durumunu ayrıca kontrol edin.

## Bağlam ekleyin {#context}

Beklenen davranışı bu incelemeye özel olarak kısa bir açıklama veya gereksinim dosyasıyla belirtin. Kalıcı tercihler için proje kurallarını kullanın.

```bash
ocr review --background "Reject orders with an empty cart."
```

```bash
ocr review --background-file requirements.md
```

[Gereksinimlere göre inceleme](../reviewing-requirements/) · [İnceleme kuralları](../review-rules/)

## Hız ve derinlik {#effort}

Hızlı kontrol için `low` kullanın. Varsayılan `medium` değeridir. Önemli değişiklikler için `high` daha fazla tura izin verir, süre ve token tüketimi artabilir.

```bash
ocr review --effort low
```

## Sonuçları okuyun {#results}

Dosya sayısını ve uyarıları kontrol edin. Yorum olmaması tüm dosyaların incelendiği anlamına gelmez. İnceleme atlandıysa kapsamı önizleyin, kısmi sonuçta eksik dosyalara bakın.

Yol ve satır numarasıyla öneriyi kodda kontrol edin. Oturumda sonuçları karşılaştırıp düzeltmeleri işaretleyin. [Oturum görüntüleyicisi](../viewer/)

## Yarım kalan işe devam edin {#resume}

Oturum kimliğini bulup aynı kapsamı kullanın. Girdi değiştiyse yeni işlem başlatın.

```bash
ocr session list
ocr review --resume <session-id>
```

[CLI başvurusu](../cli-reference/) · [Sık sorulan sorular](../faq/)
