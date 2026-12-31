---
title: Yerleşik araçlar
---

Review ve Scan ajanları bu araçları ana döngüde çağırır. Plan aşamasında araç çağrısı yapılamaz. Review planlama isteminde yalnızca araç açıklamaları yer alır.

## Araçlara genel bakış {#tool-overview}

| Araç | İşlev | Review | Scan |
|---|---|:---:|:---:|
| [`file_read`](#fileread) | Dosya satırlarını okur | ✓ | ✓ |
| [`file_read_diff`](#filereaddiff) | Değişiklikleri gösterir | ✓ | — |
| [`file_find`](#filefind) | Dosya adı arar | ✓ | ✓ |
| [`code_search`](#codesearch) | Kod arar | ✓ | ✓ |
| [`code_comment`](#codecomment) | Bulguları bildirir | ✓ | ✓ |
| [`task_done`](#taskdone) | Döngüyü bitirir | ✓ | ✓ |

`--analysis` ayrı bir görev başlatır. Görev, toplanan kanıtları `context_read` ile okur ve etki raporunu `submit_analysis` ile gönderir.

[Araç tanımları](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json) · [MCP sunucuları](../mcp/)

## `file_read`

Dosyayı satır numaralarıyla okur, dizin kabul etmez. `IS_TRUNCATED` sonucun kesildiğini belirtir. 500 satır veya 256 KiB sınırına ulaşıldığında `LINE_RANGE` içindeki son satırdan sonraki satırla devam edin. Her satır en fazla 2.048 bayttır. Aralığı daraltmak satırın kesilen kısmını geri getirmez.

| Parametre | Tür | Varsayılan | Açıklama |
|---|---|---|---|
| `file_path` | string | Zorunlu | Depo köküne göre yol. |
| `start_line` | integer | `1` | İlk satır, 1'den başlar. |
| `end_line` | integer | EOF | Son satır dahil. |
| `side` | string | `new` | [Yalnızca Review](#comparison-sides): `new` veya `old`. |

<details>
<summary>Örnek çağrı: file_read</summary>

```json
{
  "name": "file_read",
  "input": {"file_path": "src/cart.go", "start_line": 10, "end_line": 12}
}
```

```text
File: src/cart.go (Total lines: 24)
IS_TRUNCATED: false
LINE_RANGE: 10-12
10|func first(items []Item) Item {
11|    return items[0]
12|}
```

</details>

## `file_read_diff`

Aynı değişiklik kümesindeki yamaları okur. Bulunan diff'lerden sonra eksik yolları listeler. Satırda diff öneki ve en fazla 2.048 bayt metin kalır. Kesilen kısımda değişiklik olabilir.

| Parametre | Tür | Varsayılan | Açıklama |
|---|---|---|---|
| `path_array` | string[] | Zorunlu | Değişen en az bir dosya yolu. |

<details>
<summary>Örnek çağrı: file_read_diff</summary>

```json
{
  "name": "file_read_diff",
  "input": {"path_array": ["src/cart.go", "src/cart_test.go"]}
}
```

</details>

## `file_find`

En fazla 100 yol döndürür. Dosya adı eşleşmezse depo köküne göre tam yolları arar.

| Parametre | Tür | Varsayılan | Açıklama |
|---|---|---|---|
| `query_name` | string | Zorunlu | Alt dize, glob değil. |
| `case_sensitive` | boolean | `false` | Büyük/küçük harf ayrımı yapar. |
| `side` | string | `new` | [Yalnızca Review](#comparison-sides): `new` veya `old`. |

<details>
<summary>Örnek çağrı: file_find</summary>

```json
{
  "name": "file_find",
  "input": {"query_name": "src/cart"}
}
```

</details>

## `code_search`

Dosya içeriğini `git grep` ile arar. Tüm dosyalarda en fazla 100 eşleşen satır ve satır başına 512 bayt metin gösterir. Daha fazla sonuç için `file_patterns` kapsamını daraltın.

| Parametre | Tür | Varsayılan | Açıklama |
|---|---|---|---|
| `search_text` | string | Zorunlu | Boş olamaz. Düz metin tek satırda en fazla 256 UTF-8 baytıdır. |
| `file_patterns` | string[] | Tüm dosyalar | Git pathspec |
| `case_sensitive` | boolean | `false` | Büyük/küçük harf ayrımı yapar. |
| `use_perl_regexp` | boolean | `false` | Düz metin yerine PCRE kullanır. |
| `side` | string | `new` | [Yalnızca Review](#comparison-sides): `new` veya `old`. |

<details>
<summary>Örnek çağrı: code_search · Git pathspec</summary>

```json
{
  "name": "code_search",
  "input": {
    "search_text": "first(",
    "file_patterns": ["*.go", ":(exclude)vendor/"]
  }
}
```

| Amaç | `file_patterns` |
| --- | --- |
| Tek dosya | `["src/main.go"]` |
| Tüm Go dosyaları | `["*.go"]` |
| Testler dışındaki Go dosyaları | `["*.go", ":(exclude)*_test.go"]` |
| Tek dizin | `["src/api/"]` |
| Birden fazla tür, bağımlılık dizinleri hariç | `["*.go", "*.ts", ":(exclude)vendor/", ":(exclude)node_modules/"]` |

</details>

## `code_comment`

`comments` nesne dizisiyle bir veya daha fazla bulgu gönderir. Her nesnenin alanları aşağıdadır. Bir dosyayı bağlam için okumak onu inceleme hedefi yapmaz.

| Parametre | Tür | Varsayılan | Açıklama |
|---|---|---|---|
| `path` | string | Zorunlu | Bu gruptaki hedef dosya. |
| `content` | string | Zorunlu | Tetikleyici koşul ve etki. |
| `existing_code` | string | Zorunlu | Yorumun konumunu belirleyen kodu aynen kopyalayın. Review için yalnızca diff'te art arda eklenen satırları, Scan için taranan dosyadaki satırları kullanın. |
| `category` | string | Zorunlu | `bug`, `security`, `performance`, `maintainability`, `test`, `style`, `documentation`, `other` |
| `severity` | string | Zorunlu | `critical`, `high`, `medium`, `low` |
| `suggestion_code` | string | — | İsteğe bağlı öneri, otomatik uygulanmaz. |

<details>
<summary>Örnek çağrı: code_comment</summary>

```json
{
  "name": "code_comment",
  "input": {
    "comments": [
      {
        "path": "src/cart.go",
        "content": "An empty cart causes an index-out-of-range panic.",
        "existing_code": "return items[0]",
        "category": "bug",
        "severity": "high"
      }
    ]
  }
}
```

</details>

## `task_done`

Yalnızca geçerli araç döngüsünü sonlandırır, tüm incelemeyi değil.

| Parametre | Tür | Varsayılan | Açıklama |
|---|---|---|---|
| `state` | string | Zorunlu | Tamamlandıysa `DONE`, tamamlanamıyorsa `FAILED`. |

<details>
<summary>Örnek çağrı: task_done</summary>

```json
{"name": "task_done", "input": {"state": "DONE"}}
```

</details>

## Karşılaştırma tarafları {#comparison-sides}

`file_read`, `file_find` ve `code_search`, diff ile aynı [sabit sürümleri](../architecture/#review-inputs) kullanır. `side` yalnızca Review için geçerlidir. Scan bu parametreyi reddeder.

| `side` | Sürüm | Kullanım |
|---|---|---|
| `new` | Sonrası (varsayılan) | Yeni yollar ve satır numaraları |
| `old` | Öncesi | Silinen dosyalar ve eski adlar |

## Çalıştırma ve hatalar {#execution}

Dosya bulunamazsa diğer tarafa geçilmez. Hatalı yol veya parametre için modele hata döner, model isteği düzeltebilir. Boş arama sonucu hata değildir. `code_comment` bulguyu [doğrulama](../architecture/#findings) kuyruğuna ekler. Başarılı çağrı bulgunun raporda yer alacağını garanti etmez.

## OCR'ı genişletme {#extending-ocr}

Yerleşik araçlar OCR ile birlikte dağıtılır. Çalışma sırasında devre dışı bırakılamaz, değiştirilemez veya aynı adlı MCP araçlarıyla değiştirilemez.

| Amaç | Yöntem |
|---|---|
| Proje inceleme kurallarını belirleyin | [İnceleme kuralları](../review-rules/) |
| Tek bir inceleme için bağlam ekleyin | `--background` veya yalnızca `ocr review` için `--background-file` |
| Bilgi tabanı veya harici hizmet bağlayın | [MCP sunucuları](../mcp/) · Yalnızca commit ve aralık incelemelerinde |
| Yerleşik araç ekleyin veya değiştirin | [Katkıda bulunma](../contributing/) · Kaynak kodunu değiştirip yeniden derleyin, testleri ve kıyaslamaları çalıştırın. |
