---
title: Görev devri modu
---

Ajan kodu kendi modeliyle inceler. OCR dosyaları seçip kuralları sağlar. OCR’de model yapılandırmanız gerekmez.

Ajan aboneliği için `open-code-review-delegate` seçin. Ajanın kullanım sınırları ve ücretleri geçerlidir.

## Ön koşullar {#prerequisites}

`ocr` CLI yüklü olmalıdır:

```bash
which ocr || npm install -g @alibaba-group/open-code-review
```

## Beceri / komut yükleme {#install-the-skill-command}

### Herhangi bir ajan — Beceri {#any-agent-skill}

```bash
npx skills add alibaba/open-code-review --skill open-code-review-delegate
```

Bildirimi elle de kopyalayabilirsiniz:

```bash
cp -R /path/to/open-code-review/skills/open-code-review-delegate ~/.claude/skills/
```

## İncelemeyi çalıştırma {#usage}

```text
Yerel değişikliklerimi open-code-review-delegate ile incele.
```

### Claude Code — Komut {#claude-code-command}

```bash
mkdir -p .claude/commands
curl -o .claude/commands/delegate-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/delegate-review.md
```

```text
/delegate-review
```

## İş akışı {#workflow}

Ana ajan `ocr delegate preview` ile dosyaları seçer, `ocr delegate rule` ile kuralları alır ve Git ile değişiklikleri okur. Bulguları ve atlanan dosyaları raporlar.

<details>
<summary>ocr delegate preview / ocr delegate rule</summary>

### Adım 1: Önizleme — inceleme kapsamını belirleyin {#step-1-preview-determine-what-to-review}

Çıktılar:

- **mode** — workspace / range / commit
- **referans meta verileri** — from, to, commit, merge\_base
- **İncelenebilir dosya listesi** — yollar, durum, eklenen/silinen satırlar
- **Hariç tutulan dosyalar** — dışlama nedeni ile

Yaygın çağrılar:

| Senaryo                             | Komut                                           |
| ----------------------------------- | ----------------------------------------------- |
| Çalışma alanı değişiklikleri        | `ocr delegate preview`                          |
| Dal karşılaştırması                 | `ocr delegate preview --from main --to feature` |
| Geçerli dalı main ile karşılaştırma | `ocr delegate preview --from main`              |
| Tek commit                          | `ocr delegate preview -c abc123`                |

### Adım 2: Dosyaların kurallarını alın {#step-2-get-rules-for-files}

```bash
ocr delegate rule [--from <ref> [--to <ref>]] [--commit <hash>] <path1> <path2> ...
```

1. adımdaki incelenebilir yolları iletin. Çıktı kural içeriğine göre gruplanır; aynı kurala sahip dosyalar tek grupta gösterilerek tekrar önlenir.

### Adım 3: Farkları alın {#step-3-get-diffs}

1. adımdaki mod ve referanslara göre fark komutunu seçin. İnceleme sırasında her Git çağrısında `git --no-pager` kullanın.

Fark komutları, düz yama üretmek için haricî fark programlarını, metin dönüşümünü ve renkleri kapatır.

**Aralık modu** (merge\_base sağlanmış):

```bash
git --no-pager diff --no-ext-diff --no-textconv --no-color <merge_base>..<to> -- "<path>"
```

**Commit modu**:

```bash
git --no-pager show --no-ext-diff --no-textconv --no-color <commit> -- "<path>"
```

**Çalışma alanı modu**:

```bash
git --no-pager diff --no-ext-diff --no-textconv --no-color HEAD -- "<path>"        # tracked files
cat "<path>"                     # new untracked files
```

Bağlamı okumak için:

```bash
git --no-pager log --no-color --oneline -- "<path>"
git --no-pager blame --no-textconv -- "<path>"
git --no-pager show --no-ext-diff --no-textconv --no-color "<ref>:<path>"
```

Büyük farklarda seçili modun komutuna `--output="<absolute-diff-file>"` ekleyin. Depo dışında benzersiz bir mutlak yol seçip üst dizinini oluşturun. Dosya okuma araçlarında aynı yolu kullanın:

```bash
git --no-pager diff --no-ext-diff --no-textconv --no-color --output="<absolute-diff-file>" <merge_base>..<to> -- "<path>"
```

Git 0 koduyla çıktıktan sonra dosyanın tamamını parçalar hâlinde okuyup inceleyin, ardından silin. Git başarısız olursa veya zaman aşımına uğrarsa yeniden deneyin ya da hatayla birlikte `skipped` kaydedin. Beklenmedik biçimde boş olan çıktıyı yeni bir önizlemeyle kontrol edin.

### Adım 4: Her dosyayı inceleyin {#step-4-review-each-file}

İncelenebilir her dosya için:

1. Farkını alın (3. adım).
2. Eşleşen kural grubunu (2. adım) inceleme kontrol listesi olarak kullanın.
3. Gerektiğinde bağlamı araştırarak ayrıntılı inceleme yapın.

Önizlemedeki her `(path, status)` çiftini `reviewed` veya `skipped` olarak kaydedin. Atlanan her girdi için neden belirtin; `total_files`, `reviewed_files`, `skipped_files` ve `coverage_rate` değerlerini raporlayın.

### Adım 5: Raporlayın {#step-5-report}

Bulguları önem derecesine göre sınıflandırın:

- **Critical/High** — hatalar, güvenlik sorunları, veri kaybı riskleri. Her zaman raporlayın.
- **Medium** — performans sorunları, hata işleme eksikleri. Bağlamıyla raporlayın.
- **Low** — biçim ayrıntıları, küçük öneriler. Açıkça değerli değilse sessizce eleyin.

</details>

## Alt komut başvurusu {#sub-commands-reference}

| Komut                         | Amaç                                                             |
| ----------------------------- | ---------------------------------------------------------------- |
| `ocr delegate preview`        | İncelenebilir dosyaları ve mod/referans meta verilerini listeler |
| `ocr delegate rule <path...>` | İnceleme kurallarını içeriklerine göre gruplandırarak çözümler   |

## Ortak seçenekler {#shared-flags}

Her iki alt komut da `--from main` ifadesini `--from main --to HEAD` kısaltması olarak kabul eder. Aralık incelemesi `merge-base(from, to)..to` karşılaştırmasını yapar; hazırlanmış, hazırlanmamış ve izlenmeyen değişiklikleri kapsamaz. Çalışma alanı modu için aralık/commit seçeneklerini belirtmeyin. Aynı hedefi kullanmaları için `preview` ve `rule` komutlarına aynı aralık veya commit seçeneklerini verin. Aralık ve commit seçenekleri birlikte kullanılamaz.

| Seçenek                        | Açıklama                                                              |
| ------------------------------ | --------------------------------------------------------------------- |
| `--from <ref>`                 | Aralık modunun kaynak referansı                                       |
| `--to <ref>`                   | Aralık modunun hedef referansı; `--from` verilmişse varsayılan `HEAD` |
| `-c, --commit <hash>`          | Tek commit modu                                                       |
| `--repo <path>`                | Depo kökü (varsayılan: geçerli çalışma dizini)                        |
| `--rule <path>`                | Özel rule.json yolu                                                   |
| `--exclude <patterns>`         | Virgülle ayrılmış dışlama desenleri                                   |
| `-b, --background <text>`      | İş bağlamı                                                            |
| `-B, --background-file <path>` | Markdown dosyasından iş bağlamı (`-b` seçeneğine göre önceliklidir)   |
| `-f, --format <format>` | Çıktı biçimi: `text` (varsayılan) veya `json`. Betiklerde `json` kullanın. |
| `--max-git-procs <n>` | Eşzamanlı Git işlemlerinin üst sınırı (varsayılan 16). |

[Kodlama ajanları](../integrations/coding-agents/) · [Sık sorulan sorular](../faq/)
