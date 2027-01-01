---
title: Komut satırı başvurusu
---

## Komut özeti {#command-summary}

[Ortak seçenekler](#shared-options) · [JSON](#json) · [Çıkış kodları](#exit-codes)

| Komut | İşlevi |
| --- | --- |
| [`ocr review`](#ocr-review) | Git değişikliklerini incele |
| [`ocr scan`](#ocr-scan) | Dosyaların tamamını tara |
| [`ocr session`](#ocr-session) | Oturumları incele, karşılaştır, dışa aktar veya sil |
| [`ocr viewer`](#ocr-viewer) | Oturum görüntüleyicisi |
| [`ocr rules`](#ocr-rules) | İnceleme kuralları |
| [`ocr config`](#ocr-config) | Model yapılandırma |
| [`ocr auth`](#ocr-auth) | ChatGPT ile giriş önizlemesi |
| [`ocr llm`](#ocr-llm) | Sağlayıcıları listele veya bağlantıyı sına |
| [`ocr delegate`](#ocr-delegate) | Görev devri modu |
| [`ocr completion`](#ocr-completion) | Bash, Zsh, Fish, PowerShell |
| [`ocr version`](#ocr-version) | Sürüm, commit, platform, derleme tarihi ve GitHub adresini yazdırır. |

## Genel seçenekler {#global-flags}

Seçenekler için `ocr <komut> --help` kullanın. `--color`: `auto` (varsayılan), `always` veya `never`. Otomatik modda dosya ve boru çıktısı renksizdir.

## `ocr review` {#ocr-review}

`ocr review [flags]` · `ocr r` · [Kod incelemesi](../review/) · [Ortak seçenekler](#shared-options)

Sürüm belirtilmezse başlangıçtaki hazırlanan ve hazırlanmayan değişiklikler ile yok sayılmayan yeni dosyalar incelenir. Sonraki düzenlemeler dahil edilmez. Commit ile aralık birlikte kullanılamaz.

| Seçenek | Varsayılan | Açıklama |
| --- | --- | --- |
| `--commit <sha>` `-c` | — | Ebeveynine göre incelenecek tek commit. |
| `--from <ref>` | — | Karşılaştırma tabanı. |
| `--to <ref>` | `HEAD` | `--from` gerekir. Yalnızca ayrılma noktasından sonraki commit’ler. |
| `--background-file <path>` `-B` | — | Depo köküne göre. `--background` yerine geçer. |
| `--effort <level>` | `medium` | `low`, `medium`, `high`: en fazla 1, 2, 3 tur. |
| `--plan` | `false` | Bu çalıştırmada yalnızca ihtiyaç duyan gruplar için inceleme planlamasına izin verir. |
| `--no-filter` | `false` | Her alt görev için yorum filtrelemeyi atla. |
| `--analysis` | Kapalı | [Davranış ve etki raporu](../review/#analysis) (`text`, `json`) |
| `--analysis-max-tokens-budget <n>` | `0` (sınırsız) | Analiz için ayrı esnek token sınırı. |

**Birlikte kullanılamaz:** `--analysis` + (`--preview`, `--resume`, `--format sarif`)

<details>
<summary>Çalışma alanı kipi (varsayılan) · .gitignore · MCP</summary>

Çalışma alanında MCP başlamaz. 8 MiB üzerindeki yeni dosyalar için önizlemede `snapshot_size_limit` arayın. Çakışmaları giderip yeniden deneyin. Commit ve aralıkta hedefteki `.gitignore` değişiklik listesini süzer. Analizin bir yolu okumasını engellemek için `--exclude` kullanın.

</details>

## `ocr scan` {#ocr-scan}

`ocr scan [flags]` · `ocr s` · [Dosya taraması](../scan/) · [Ortak seçenekler](#shared-options)

| Seçenek | Varsayılan | Açıklama |
| --- | --- | --- |
| `--path <list>` | Tüm depo | Köke göre virgülle ayrılmış yollar. Olmayan yol hata verir. |
| `--batch <strategy>` | `by-language` | `none`, `by-language`, `by-directory` |
| `--no-plan` | `false` | Dosya planını atla. |
| `--no-dedup` | `false` | Grupta tekrarları koru. |
| `--no-summary` | `false` | Proje özetini atla. |

```bash
ocr scan --path src,lib --preview
```

## Ortak seçenekler (`review`, `scan`) {#shared-options}

### Kapsam ve kurallar {#modes}

| Seçenek | Varsayılan | Açıklama |
| --- | --- | --- |
| `--repo <path>` | Geçerli dizin | Git depo kökü. |
| `--rule <path>` | — | Proje ve genel `rule.json` yerine kullanılacak özel JSON kural dosyası. |
| `--exclude <patterns>` | — | Virgülle ayrılmış desenleri `rule.json` dışlamalarına ekler. |
| `--background <text>` `-b` | — | İşlem bağlamı. |
| `--preview` `-p` | `false` | Modeli çağırmadan dosya ve dışlamaları gösterir. SARIF yok. |
| `--resume <session-id>` | — | Uyumlu oturumu sürdür. `--preview` ile kullanılamaz. |

### Model ve kaynak sınırları {#per-run-llm-selection}

| Seçenek | Varsayılan | Açıklama |
| --- | --- | --- |
| `--provider <name>` | — | Bu çalıştırmada kullanılacak yapılandırılmış sağlayıcı; `providers` ve `custom_providers` adları kabul edilir. |
| `--model <name>` | — | Yalnızca bu işlem için model. |
| `--concurrency <n>` | `8` | Aynı anda incelenen en fazla alt görev sayısı. |
| `--max-git-procs <n>` | `16` | İnceleme ve analiz için ortak Git işlem sınırı. |
| `--timeout <minutes>` | `15` | Alt görev başına dakika. İncelemede tur sayısıyla çarpılır. `0` sınırsız. |
| `--max-tools <n>` | `review` 100 / `scan` 60 | Alt görev başına araç turu. `0` varsayılan, `1`–`49` için `50`. |
| `--max-tokens <n>` | `review` 200000 / `scan` 58888 | Alt görev başına girdi token sınırı. `0` kayıtlı veya varsayılan değer. |
| `--max-tokens-budget <n>` | `0` (sınırsız) | Toplam girdi ve çıktı için esnek sınır. Sonuç kısmi olabilir. |

[Gelişmiş ayarlar](../advanced-configuration/)

### Yarıda kalan incelemeye devam etme {#resuming-interrupted-reviews}

Aynı kapsam ve girdileri kullanın (taramada `--path` dahil). Değişiklikler farklıysa yeniden başlayın. İncelemeyi sürdürürken model veya sağlayıcı değişikliği için `--provider` ya da `--model` belirtin.

```bash
ocr session list
ocr review --from main --resume <session-id>
```

## Çıktı {#output}

| Seçenek | Varsayılan | Açıklama |
| --- | --- | --- |
| `--format <fmt>` `-f` | `text` | `text`, `json`, `sarif` (SARIF 2.1.0) |
| `--audience <who>` | `human` | `human` ilerlemeyi gösterir (JSON/SARIF için stderr), `agent` biçimi değiştirmeden gizler. |
| `--output <path>` `-o` | stdout | Renksiz UTF-8 dosyası. `-` stdout. |

### JSON {#json}

```bash
ocr review --format json --audience agent -o review.json
```

Son rapor tek JSON nesnesidir. Boş `comments` tam kapsam anlamına gelmez. `status` ve `summary.files_reviewed` değerlerine bakın. Atlanan işlerde `summary` veya `manifest` bulunmayabilir. Önizleme biçimi farklıdır.

| Alan | Açıklama |
| --- | --- |
| `status` | `complete`, `partial`, `failed`, `skipped`. `manifest` yoksa ayrıca `success`, `completed_with_warnings`, `completed_with_errors`. |
| `comments[]` | `path`, `start_line`, `end_line`, `content` · isteğe bağlı: `severity`, `category`, `existing_code`, `suggestion_code` |
| `summary` | `files_reviewed`, `comments`, `input_tokens`, `output_tokens`, `total_tokens`, `cache_read_tokens`, `cache_write_tokens`, `elapsed`, `budget_exceeded` |
| `manifest.coverage` | `selected`, `completed`, `reused`, `failed`, `excluded`, `waived` |
| `tool_calls` | `total`, `by_tool`, `failure`, `failure_by_tool`, `failure_details` |
| `session_id`, `resume` | `--resume <session-id>` · `resumed_from`, `reused_files`, `rerun_files`, `previous_model`, `current_model` |
| `llm`, `trace_id` | `llm.model`, `llm.provider` · OpenTelemetry |
| `groups`, `project_summary` | İnceleme grupları ve isteğe bağlı tarama özeti. |
| `message`, `warnings`, `retry_report` | Özet, eksikler ve yeniden denemeler. |
| `analysis`, `analysis_meta` | `--analysis` → `schema_version`, `review_status`, `analysis` (Markdown), `analysis_raw`, `analysis_meta.execution_status`, `analysis_meta.usage`, `analysis_meta.elapsed` |

### Çıkış kodları (`ocr review`) {#exit-codes}

| Kod | Anlamı |
| --- | --- |
| `0` | Bulgulu veya bulgusuz tamamlandı, atlandı ya da yalnızca bütçe yüzünden kısmen tamamlandı. |
| `1` | Başarısız veya zaman aşımı, sağlayıcı ya da ayar hatasıyla eksik. Kısmi sonuçlar olabilir. |

Katı CI için `status: complete` olmalı ve `tool_calls.failure_by_tool.code_comment` sıfır veya boş olmalıdır. Önem derecesini ayrıca kontrol edin. Analiz hatası inceleme çıkış kodunu değiştirmez.

## `ocr session` {#ocr-session}

| Komut | Takma ad | İşlevi |
| --- | --- | --- |
| [`ocr session list`](#ocr-session-list) | `ocr sessions list`, `ocr session ls` | Kaydedilmiş inceleme oturumlarını listeler. |
| [`ocr session show <id>`](#ocr-session-show) | `ocr sessions show <id>` | Oturumu ve dosya başına kontrol noktalarını gösterir. |
| [`ocr session comments <id>`](#ocr-session-comments) | `ocr sessions comments <id>` | Oturumdaki yorumları yazdırır. |
| [`ocr session compare <before> <after>`](#ocr-session-compare) | `ocr session diff <before> <after>` | Bulguları yeni, süren, giderilen ve incelenmeyen olarak karşılaştırır. |
| [`ocr session export [id]`](#ocr-session-export) | — | Oturumu bağımsız HTML dosyasına aktarır. |
| [`ocr session rm <id>`](#ocr-session-rm) | `ocr session delete <id>`, `ocr session remove <id>` | Kayıtlı oturumu siler. |

### `ocr session list` {#ocr-session-list}

```bash
ocr session list --branch main --limit 5
```

| Seçenek | Varsayılan | Açıklama |
| --- | --- | --- |
| `--repo <path>` | Geçerli dizin | Oturumları listelenecek depo. |
| `--json` | `false` | Özetleri JSON olarak üretir. |
| `--limit <n>` | `20` | Listelenen oturum sınırı; `0` sınırsız. |
| `--branch <name>` | — | Tam dal adı, büyük/küçük harfe duyarlı. `--limit` öncesi. |

### `ocr session show` {#ocr-session-show}

```bash
ocr session show <id> --json
```

| Seçenek | Varsayılan | Açıklama |
| --- | --- | --- |
| `--repo <path>` | Tüm depolar | Aramayı mevcut depo diziniyle sınırlar. |
| `--json` | `false` | Üst verileri ve dosya girdilerini JSON üretir. |

### `ocr session comments` {#ocr-session-comments}

```bash
ocr session comments <id> --severity critical,high
```

| Seçenek | Varsayılan | Açıklama |
| --- | --- | --- |
| `--repo <path>` | Geçerli dizin | İncelenecek oturumun deposu. |
| `--json` | `false` | Yorumları JSON dizisi olarak üretir. |
| `--severity <list>` | Tümü | Virgülle ayrılmış önemler: `critical`, `high`, `medium`, `low`. |
| `--category <list>` | Tümü | Virgülle ayrılmış kategoriler; ör. `bug`, `security`. |

### `ocr session compare` {#ocr-session-compare}

```bash
ocr session compare <before> <after> --json
```

Aynı depodaki oturumları karşılaştırın. Sonraki çalışmada incelenmeyen dosyanın bulgusu `resolved` değil `not_reviewed` sayılır.

| Seçenek | Varsayılan | Açıklama |
| --- | --- | --- |
| `--repo <path>` | Geçerli dizin | Karşılaştırılacak oturumların deposu. |
| `--json` | `false` | `new`, `persisting`, `resolved`, `not_reviewed` alanlarıyla JSON üretir. |

### `ocr session export` {#ocr-session-export}

```bash
ocr session export -o review.html
```

Kimlik yoksa son oturum aktarılır. HTML kaynak kod içerebilir; paylaşmadan önce kontrol edin.

| Seçenek | Varsayılan | Açıklama |
| --- | --- | --- |
| `--repo <path>` | Geçerli dizin | Oturumu dışa aktarılacak depo. |
| `--output <path>`, `-o` | stdout | HTML'i dosyaya yazar. |

### `ocr session rm` {#ocr-session-rm}

Oturumu ve analiz verilerini siler. Aynı kimlik için `--repo` belirtin. Etkileşimsiz stdin ile `--yes` (`-y`) olmadan silmez.

| Seçenek | Varsayılan | Açıklama |
| --- | --- | --- |
| `--repo <path>` | Tüm depolar | Yalnızca bu depoda arar. |
| `--yes`, `-y` | `false` | Onay istemini atlar. |

`ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --yes`

## `ocr rules` {#ocr-rules}

Yola uygulanan kuralı ve kaynağını gösterir. [İnceleme kuralları](../review-rules/)

```text
ocr rules check [--repo <path>] [--rule <path>] <file>
```

## `ocr config` {#ocr-config}

[Model yapılandırma](../configuration/) · [Gelişmiş ayarlar](../advanced-configuration/) · [Sağlayıcı adı eşleştirme](../advanced-configuration/#provider-name-matching)

| Komut | İşlevi |
| --- | --- |
| `ocr config set <key> <value>` | Ayarı `~/.opencodereview/config.json` dosyasına kaydeder. |
| [`ocr config unset <key>`](../advanced-configuration/#reset-settings) | Kayıtlı ayarı temizler veya özel sağlayıcıyı ya da MCP sunucusunu siler. |
| `ocr config provider` | Etkileşimli sağlayıcı kurulumunu açar. |
| `ocr config model` | Etkileşimli model seçimini açar. |

## `ocr auth` {#ocr-auth}

[ChatGPT ile giriş önizlemesi](../chatgpt-preview/)

```text
ocr auth login [--no-browser] [--new-account | --enable-plan] [--account <id>]
ocr auth status [--account <id>]
ocr auth select <saved-client-id>
ocr auth logout [--account <id>]
```

Varsayılan `--provider chatgpt`. `--no-browser` yerel adresi gösterir. `--enable-plan` kayıtlı hesap için onay ister. Cihaz kodu desteklenmez.

## `ocr llm` {#ocr-llm}

| Komut | İşlevi |
| --- | --- |
| `ocr llm test` | Uç noktayı doğrulamak için küçük bir sohbet isteği gönderir. |
| `ocr llm providers [--json]` | Tüm yerleşik LLM sağlayıcılarını listeler. |
| `ocr llm models` | Etkin ChatGPT hesabının modelleri. |

## `ocr delegate` {#ocr-delegate}

[Görev devri modu](../integrations/delegate/) · `ocr d` · `--format text` / `--format json`

```bash
ocr delegate preview --from main
ocr delegate rule --from main src/app.ts
```

## `ocr viewer` {#ocr-viewer}

[Oturum görüntüleyicisi](../viewer/)

`ocr v` · `--addr localhost:5483` · `--open auto`

```text
ocr viewer [--addr <host:port>] [--open auto|always|never]
```

## `ocr version` {#ocr-version}

`ocr version` · `ocr --version` · `ocr -V`

## `ocr completion` {#ocr-completion}

Geçerli kabukta tamamlamayı etkinleştirin:

**Bash**

```bash
source <(ocr completion bash)
```

**Zsh**

```zsh
autoload -Uz compinit && compinit
source <(ocr completion zsh)
```

**Fish**

```fish
ocr completion fish | source
```

**PowerShell**

```powershell
ocr completion powershell | Out-String | Invoke-Expression
```

## İpuçları ve dikkat edilecekler {#tips-gotchas}

Kısa gereksinimlerde `--background`, uzun olanlarda `--background-file` kullanın. CI için JSON verisini stdout üzerinden okuyun, stderr tanı için kalsın.

[Gereksinimlere göre inceleme](../reviewing-requirements/) · [CI/CD](../integrations/ci/) · [Sık sorulan sorular](../faq/)
