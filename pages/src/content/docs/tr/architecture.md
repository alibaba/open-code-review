---
title: Mimari
---

`ocr review`, modeli çağırmadan önce karşılaştırılacak sürümleri sabitler. İlgili dosyalar aynı konuşmada ele alınabilir ancak her dosyadan tek bir grup sorumludur. Modeli çağırmadan kapsamı görmek için `ocr review --preview` çalıştırın.

## İnceleme akışı {#review-pipeline}

```mermaid
---
config:
  flowchart:
    rankSpacing: 24
    padding: 8
---
flowchart TD
    A["Git diff"] --> B["Filtre ve kurallar"]
    B --> C["Paralel gruplar"]
    C -.-> P["Plan"] --> M["Main"]
    C --> M
    M <--> T["Araçlar"]
    M --> D["Bulguları doğrula"]
    D --> E["Text / JSON / SARIF"]
```

## Girdiler ve dosya seçimi {#review-inputs}

| İnceleme girdisi | Yeni taraf | Eski taraf |
| --- | --- | --- |
| `--from BASE --to HEAD` | Başlangıçta sabitlenen head commit'i | Sabitlenen uçların ortak atası; hedef dalın en son commit'i değil |
| `--commit COMMIT` | Sabitlenen commit | Birleştirme commit'leri dahil ilk ebeveyn |
| Kök commit | Sabitlenen commit | Boş ağaç |
| Çalışma alanı incelemesi | Çalışma alanının anlık görüntüsü | Başlangıçta sabitlenen HEAD; ebeveyni değil |
| İlk commit öncesindeki çalışma alanı | Çalışma alanının anlık görüntüsü | Boş ağaç |

Çalışma alanı incelemesinde eski taraf başlangıçtaki HEAD'e (ilk commit öncesinde boş ağaca) sabitlenir. Yeni tarafın anlık görüntüsü, Git'in yok saymadığı izlenmeyen dosyalar dahil edilerek bir kez alınır. Sonraki düzenlemeler yamaları, araçların okuduğu kodu veya yorumlardaki satır numaralarını etkilemez. Dosyaları kilitlemek ya da izlemek gerekmez. Görüntü alınamazsa inceleme durur. Okudukları sürüm sabitlenemediği için harici MCP araçları başlatılmaz. HEAD'in ebeveyni gerekmediğinden, HEAD'in okunabildiği sığ bir klon yeterlidir.

**Sıra önemlidir.** `include` varsayılan yol ve uzantı filtrelerini geçersiz kılabilir. İkili dosyalar, korunan gizli yollar, açık `exclude` kuralları ve diff alınırken atlanan dizinler bunun dışındadır. Silinmiş dosyalar ve bütçeyi aşan yamalar incelemeye gönderilmez. Bkz. [İnceleme kuralları](../review-rules/).

Filtrelemeden sonra `selectFiles`, hunk içermeyen Git farklarını `unchanged` olarak işaretler. Dosya, bağlam sağlamak için istemdeki değişiklik listesinde kalır. OCR dosyayı kapsam dışı olarak kaydeder ve bu dosya için maliyet tahmini ile incelemeyi atlar.

## Gruplama ve eşzamanlılık {#grouping}

API ile onu çağıran kodu birlikte incelemek, tek tek diff'lerde görünmeyen uyumsuzlukları ortaya çıkarır. Tüm çağrıları eklemek ise önemli koda yer bırakmayabilir. OCR yolları, kaynak ve test eşleşmelerini ve diff içindeki başvuruları kullanır.

OCR varsayılan olarak 2–3 dosyayı yerel olarak gruplar. Eklenen ve silinen satırların toplamı 200’den azsa dosyalar genellikle birlikte incelenir. 200 satır ve üzerinde güçlü bağı olan dosyalar birlikte, diğerleri ayrı ayrı incelenir. En az 4 dosya varsa ve gruplama belirsizse `GROUPING_TASK` numaralı dosya listesinin tamamını ve isteğe bağlı değişiklik ipuçlarını tek istekte gönderebilir. Yama metni gönderilmez.

Model isteği başarısız olsa da son kararı yerel planlayıcı verir. Grup başına 10 dosya sınırını ve istem bütçesini denetler. `--concurrency` aynı anda çalışan grup sayısını sınırlar (varsayılan 8). Her grubun ayrı konuşması vardır.

Her dosyanın incelemesinden tek bir grup sorumludur. OCR, gruplar arasında yerel olarak saptadığı ilişkilere dayanarak diğer gruplardan en fazla iki dosyayı salt okunur bağlam olarak ekleyebilir. Bu bölüm hem 800 token ile hem de istem bütçesinin %10'u ile sınırlıdır. Yama çok büyükse farkın bir parçası yerine yalnızca dosya yolu verilir. Bütçe yetmezse planlama ve ana inceleme aşamalarında plan yönergelerini kaldırmadan veya incelemeyi atlamadan önce bu bölüm çıkarılır. `code_comment` ile yorum gönderme ve yorumları başka dosyalara taşıma işlemleri yalnızca grubun sorumlu olduğu dosyalarla sınırlıdır.

## Ajan döngüsü {#agent-loop}

1. **Plan** — Varsayılan olarak kapalıdır. `--plan` ile değişikliğin boyutuna göre grup başına bir kez kontrol listesi istenir. Model araç açıklamalarını görür ama araç çağıramaz. Planlama başarısız olsa da inceleme sürer.
2. **Main** — Model [yerleşik araçlarla](../tools/) kanıt toplar, `code_comment` ile bulguları bildirir ve `task_done` ile turu bitirir.
3. **`--effort`** — `low`, `medium` (varsayılan) ve `high` en fazla 1, 2 ve 3 tura izin verir. Sonraki turlarda plan yerine doğrulanan bulgular kullanılır. Yeni bulgu yoksa grubun incelemesi biter.

`--max-tools` **bir turdaki** araç adımlarını sınırlar. İptal, art arda üç adımdan geçerli sonuç alınamaması veya bütçenin tükenmesi döngüyü erken bitirebilir. Boş raporda uyarıları kontrol edin.

## Bağlam ve token bütçesi {#token-budgets}

OCR ilk talimatları korur, eski yazışmaları özetler ve son araç sonuçlarını içeren tam adımlardan sığabildiği kadarını saklar. Eşikler sağlayıcının gerçek sayımına değil, yerel tahmine dayanır.

| Sınır | Etki |
|---|---|
| `--max-tokens` | Görev başına girdi sınırı. Çıktıyı `MAX_COMPLETION_TOKENS` sınırlar. |
| > 60% | Arka planda sıkıştırma başlar. |
| ≥ 80% | Eşzamanlı sıkıştırmadan sonra hâlâ %80 veya üstündeyse döngü durur. |
| `--max-tokens-budget` | Toplam girdi ve çıktı için esnek sınır. `0` sınırı kaldırır, sıkıştırmayı kapatmaz. |

## Bulgular ve çıktı {#findings}

Ajan çalışırken işçiler `existing_code` parçasını diff ile eşleştirir. Eşleşme yoksa modelden konumu yeniden bulması istenebilir. `0` satır numarası konumun doğrulanmadığını gösterir. Ardından filtre bulguları diff ile karşılaştırıp açıkça yanlış olanları eler.

`--format` metin, JSON veya SARIF seçer. `--analysis` davranış ve etkiyi paralel olarak inceler (yalnızca metin veya JSON). Durumunu ayrıca kontrol edin. JSONL oturumları için [Oturum görüntüleyicisi](../viewer/), aşamaları izlemek için [Telemetri](../telemetry/) bölümüne bakın.

<details>
<summary>İncelemeye ne zaman devam edebilirim? (<code>--resume</code>)</summary>

OCR, tamamlanan dosyaların sonuçlarını yeniden kullanır ve kalan dosyaları inceler. Devam etmek için seçilen değişiklikler aynı olmalı ve OCR şu koşulları doğrulayabilmelidir:

- **Çalışma alanı:** `HEAD` ve inceleme girdisi kayıtlı oturumla eşleşmelidir.
- **Commit veya aralık:** karşılaştırmanın iki ucu da kayıtlı oturumdaki sürümlere çözümlenmelidir. Yalnızca yamaların eşleşmesi yeterli değildir.

Doğrulama yapılamıyorsa yeni bir inceleme başlatın.

</details>

## Temel modüller {#modules}

| Kaynak | Görev |
|---|---|
| [`cmd/opencodereview`](https://github.com/alibaba/open-code-review/tree/main/cmd/opencodereview) | CLI ve çıktı |
| [`internal/diff`](https://github.com/alibaba/open-code-review/tree/main/internal/diff) | Git karşılaştırmaları |
| [`internal/agent`](https://github.com/alibaba/open-code-review/tree/main/internal/agent) | Seçim, gruplama ve dağıtım |
| [`internal/config/template`](https://github.com/alibaba/open-code-review/tree/main/internal/config/template) | Görev istemleri ve sınırlar |
| [`internal/config/rules`](https://github.com/alibaba/open-code-review/tree/main/internal/config/rules) | [İnceleme kuralları](../review-rules/) |
| [`internal/llmloop`](https://github.com/alibaba/open-code-review/tree/main/internal/llmloop) | Araç döngüsü ve sıkıştırma |
| [`internal/tool`](https://github.com/alibaba/open-code-review/tree/main/internal/tool) | [Yerleşik araçlar](../tools/) |
| [`internal/session`](https://github.com/alibaba/open-code-review/tree/main/internal/session) | Oturum kaydı ve kontrol noktaları |

[Katkıda bulunma](../contributing/) · [CLI başvurusu](../cli-reference/)
