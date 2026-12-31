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

İşaretler inceleme verisi değil görüntüleyici durumudur. Görüntüleyici inceleme verisi için yazma API'si sunmaz ve oturum JSONL dosyasını değiştirmez; ancak bir deponun oturum listesini açmak türetilmiş bir önbellek yazabilir:

- Oturum sayfasına özgü olarak tarayıcının `localStorage` alanında saklanır. Görüntüleyici oturum JSONL dosyasını değiştirmez.
- Bir deponun oturum listesini açmak, o deponun oturum dizininde `.ocr-viewer-v1.cache` ve `.guard` kilit dosyasını yazabilir. Yalnızca kararlı, sonlanmış ve en az 64 KiB boyutundaki günlükler uygundur; salt okunur bir dizin yine de çalışır.
- Önbellek geçersizleştirmesi elinden gelenin en iyisi (best effort) yaklaşımıyla yürütülür. Eskimiş bir listeyi yeniden oluşturmak için yalnızca `.ocr-viewer-v1.cache` dosyasını kaldırıp listeyi yeniden açın. `.guard` dosyasını, oturum JSONL dosyasını ve ayrı CLI önbelleği `.ocr-list-v1.cache` dosyasını silmeyin.
- İşaretler tek oturuma **ve tek tarayıcıya** aittir. Başka tarayıcı/makine işaretsiz görür; site depolamasını temizlemek sıfırlar.
- Aynı değişikliği yeniden incelemek, işaretsiz yeni oturum üretir.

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
