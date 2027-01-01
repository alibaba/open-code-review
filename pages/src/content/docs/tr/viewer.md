---
title: Oturum görüntüleyicisi
---

```bash
ocr viewer
```

Tarayıcı açılmazsa gösterilen adresi açın (varsayılan `http://localhost:5483`). Depo ve oturum kimliğini seçin, dalı, dosyaları ve token kullanımını kontrol edin. Durdurmak için `Ctrl+C` kullanın.

## İnceleme yorumları {#review-comments}

![İnceleme yorumları](/images/viewer-finding.png)

Görev şeritlerinin altında bulgular dosyaya göre gruplanmış **yorum kartlarında** gösterilir: yorum metni, varsa mevcut/önerilen kod, önem ve kategori rozetleri. Filtre çubuğu önem veya kategoriye göre daraltır. Sayfa başına yirmi yorum vardır; tek sayfada sayfalama gizlenir. Önem/kategori değişikliği 1. sayfaya döner. İşaretleme, **Hide marked** veya işaret temizleme, hâlâ mevcutsa geçerli sayfayı korur.

### Düzelttikçe bulguları işaretleme {#marking-findings-as-you-fix-them}

Her kartta **Fixed** / **Ignored** / **Clear** düğmeleri bulunur:

- İşaretler birbirinin yerini alır; **Clear** kaldırır. Durum renkli etikette görünür.
- **Hide marked**, varsayılan olarak açık ve tarayıcı başına hatırlanır; işaretli kartları gizler. Araç çubuğu işaretli/gizli sayısını gösterir. Tümünü görmek için kapatın.
- **Clear all marks**, oturumun tüm işaretlerini sıfırlar.

İşaretler inceleme verisi değil görüntüleyici durumudur; görüntüleyici salt okunur kalır:

- Oturum sayfasına özgü olarak tarayıcının `localStorage` alanında saklanır. Görüntüleyici oturum JSONL dosyasını hiçbir zaman yeniden yazmaz ve yazma API'si sunmaz; sunucuda yazdığı dosyalar yalnızca aşağıda açıklanan türetilmiş oturum listesi önbellek dosyalarıdır.
- İşaretler tek oturuma **ve tek tarayıcıya** aittir. Başka tarayıcı/makine işaretsiz görür; site depolamasını temizlemek sıfırlar.
- Aynı değişikliği yeniden incelemek, işaretsiz yeni oturum üretir.

### Oturum listesi önbelleği {#session-list-cache}

Bir deponun oturum listesini açmak, o deponun oturum dizinine
(`<OCR_HOME>/sessions/<depo>/`) türetilmiş önbellek dosyaları yazabilir. Bu dosyalar,
listenin günlükleri ayrıştırarak yeniden hesaplayacağı özetleri tutar ve inceleme
verisi değildir:

- `.ocr-viewer-v1.cache` özet anlık görüntüsüdür, `.ocr-viewer-v1.cache.guard` ise yeni
  görüntünün yayımlanmasını sıraya sokan boş kilit dosyasıdır.
  `.ocr-viewer-v1.cache.tmp` yalnızca yeni görüntü yazılırken bulunur. Bunlardan
  birini silmek hiçbir incelemeyi kaybettirmez.
- Yalnızca kararlı, normal bitmiş ve en az 64 KiB boyutundaki günlükler adaydır.
  Hâlâ yazılan, kesintiye uğramış ya da bu boyutun altındaki günlükler her listede
  yeniden ayrıştırılır.
- Geçersiz kılma en iyi çabadır. Kayıt, günlüğün parmak izi eşleştiği sürece yeniden
  kullanılır: aygıt ve dosya kimliği, boyut, değişiklik ve durum değişikliği zamanı,
  ayrıca ilk ve son 512 baytın sağlama toplamı. Eşleşmezse günlük yeniden
  ayrıştırılır. Büyük bir günlüğün yalnızca ortasını değiştiren düzenleme, ancak üst
  veri değiştiğinde yakalanır.
- Salt okunur oturum dizini de çalışır: liste günlükleri ayrıştırır ve önbellek
  yazımını atlar.
- Eskimiş bir listeyi yeniden oluşturmak için yalnızca `.ocr-viewer-v1.cache`
  dosyasını silip listeyi yeniden açın. `.ocr-viewer-v1.cache.guard`, `*.jsonl`
  günlükleri ve ayrı CLI önbelleği `.ocr-list-v1.cache` yerinde kalsın.

## İki incelemeyi karşılaştırın {#compare}

Önceki çalıştırmayla karşılaştırmak için oturumun yanındaki **Check** düğmesini seçin. Kapsamları aynı tutun. Sonraki çalıştırmada kapsam kaydı yoksa yeniden incelenmemiş bulgular çözülmüş görünebilir.

| Grup | Anlam |
|---|---|
| New | Yalnızca sonraki çalıştırma bildirdi. |
| Persisting | İki çalıştırma da bildirdi. |
| Resolved | Yalnızca önceki çalıştırma bildirdi; sonraki çalıştırma o dosyayı inceledi. |
| Not reviewed | Yalnızca önceki çalıştırma bildirdi; sonraki çalıştırma o dosyayı hiç incelemedi. Yeniden kontrol edilmediği için çözülmüş sayılmaz. |

## Gizlilik {#privacy}

Yerel oturum kayıtlarında kod, istem ve yanıt bulunabilir. Depolama dizinine erişimi kısıtlayın, geçmişi paylaşmayacaksanız localhost kullanın.

## Tarayıcıyı açma {#opening-the-browser}

```bash
ocr viewer --open=never
```

`--open=auto` · `--open=always` · `--open=never`

> **DNS yeniden bağlama koruması.** Görüntüleyici `Host` başlığını geri döngü izin listesiyle (`localhost`, `127.0.0.1`, `::1`) kontrol eder. Belirli bağlanma adresi (ör. `--addr 192.168.1.10:5483`) otomatik eklenir; **joker** adresler (`:3000`, `0.0.0.0`, `::`) eklenmez. Bu durumda LAN IP'si veya ana makine adıyla erişim `forbidden host` döndürür. Joker bağlamada erişimi açmak için `OCR_VIEWER_ALLOWED_HOSTS` değişkenine virgülle ayrılmış izinli adları yazın (ör. `OCR_VIEWER_ALLOWED_HOSTS=box.local,192.168.1.10`).

[Gelişmiş ayarlar](../advanced-configuration/) · [CLI başvurusu](../cli-reference/)
