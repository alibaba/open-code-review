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

- Oturum sayfasına özgü olarak tarayıcının `localStorage` alanında saklanır. JSONL yanına hiçbir şey yazılmaz; yazma API'si yoktur.
- İşaretler tek oturuma **ve tek tarayıcıya** aittir. Başka tarayıcı/makine işaretsiz görür; site depolamasını temizlemek sıfırlar.
- Aynı değişikliği yeniden incelemek, işaretsiz yeni oturum üretir.

## İki incelemeyi karşılaştırın {#compare}

Önceki çalıştırmayla karşılaştırmak için oturumun yanındaki **Check** düğmesini seçin. Kapsamları aynı tutun.

Tanınan bir çalıştırma manifesti olmayan tam dosya taramalarında kapsamı, aynı parmak izine sahip bir hata kaydıyla iptal edilmemiş tamamlanan veya yeniden kullanılan kontrol noktaları belirler. Hiç bulgu çıkmasa bile tamamlanan incelemeler ve yeniden kullanılan sonuçlar kapsama girer. Kapsam kaydı olmayan eski ve tamamlanmış oturumlarda eşleşmeyen bulgular Resolved grubuna girer. Kapsam kaydı olmayan tamamlanmamış oturumlarda ise Not reviewed grubuna girer.

| Grup | Anlam |
|---|---|
| New | Yalnızca sonraki çalıştırma bildirdi. |
| Persisting | İki çalıştırma da bildirdi. |
| Resolved | Yalnızca önceki çalıştırma bildirdi. Sonraki çalıştırma dosyanın incelemesini tamamladı veya önceki inceleme sonucunu yeniden kullandı. |
| Not reviewed | Yalnızca önceki çalıştırma bildirdi. Sonraki çalıştırmada dosyanın incelemesi başarısız oldu, yarım kaldı veya dosya kapsam dışındaydı. |

## Gizlilik {#privacy}

Yerel oturum kayıtlarında kod, istem ve yanıt bulunabilir. Depolama dizinine erişimi kısıtlayın, geçmişi paylaşmayacaksanız localhost kullanın.

## Tarayıcıyı açma {#opening-the-browser}

```bash
ocr viewer --open=never
```

`--open=auto` · `--open=always` · `--open=never`

> **DNS yeniden bağlama koruması.** Görüntüleyici `Host` başlığını geri döngü izin listesiyle (`localhost`, `127.0.0.1`, `::1`) kontrol eder. Belirli bağlanma adresi (ör. `--addr 192.168.1.10:5483`) otomatik eklenir; **joker** adresler (`:3000`, `0.0.0.0`, `::`) eklenmez. Bu durumda LAN IP'si veya ana makine adıyla erişim `forbidden host` döndürür. Joker bağlamada erişimi açmak için `OCR_VIEWER_ALLOWED_HOSTS` değişkenine virgülle ayrılmış izinli adları yazın (ör. `OCR_VIEWER_ALLOWED_HOSTS=box.local,192.168.1.10`).

[Gelişmiş ayarlar](../advanced-configuration/) · [CLI başvurusu](../cli-reference/)
