<div align="center">
  <a href="https://open-codereview.ai">
    <img src="../../imgs/logo-core.svg" alt="OpenCodeReview logo" width="180" />
  </a>
  <h1>OpenCodeReview</h1>
</div>

<p align="center">
  <a href="https://trendshift.io/repositories/41087?utm_source=repository-badge&amp;utm_medium=badge&amp;utm_campaign=badge-repository-41087" target="_blank" rel="noopener noreferrer">
    <img src="https://trendshift.io/api/badge/repositories/41087" alt="alibaba%2Fopen-code-review | Trendshift" style="width: 280px; height: 60px;" width="280" height="60" />
  </a>
</p>
<p align="center">
  <a href="https://trendshift.io/repositories/41087" target="_blank">
    <img src="https://trendshift.io/api/badge/trendshift/repositories/41087/weekly" alt="alibaba%2Fopen-code-review | Trendshift" style="width: 280px; height: 60px;" width="280" height="60" />
  </a>
  <a href="https://trendshift.io/repositories/41087" target="_blank">
    <img src="https://trendshift.io/api/badge/trendshift/repositories/41087/monthly?language=Go" alt="alibaba%2Fopen-code-review | Trendshift" style="width: 280px; height: 60px;" width="280" height="60" />
  </a>
</p>
<p align="center">
  <a href="https://www.npmjs.com/package/@alibaba-group/open-code-review"><img alt="npm" src="https://img.shields.io/npm/v/@alibaba-group/open-code-review?style=flat-square" /></a>
  <a href="https://github.com/alibaba/open-code-review/actions/workflows/release.yml"><img alt="Build status" src="https://img.shields.io/github/actions/workflow/status/alibaba/open-code-review/release.yml?style=flat-square" /></a>
  <a href="https://app.codecov.io/gh/alibaba/open-code-review"><img alt="Go test coverage" src="https://img.shields.io/codecov/c/github/alibaba/open-code-review/main?style=flat-square" /></a>
  <a href="https://github.com/alibaba/open-code-review/blob/main/LICENSE"><img alt="License" src="https://img.shields.io/github/license/alibaba/open-code-review?style=flat-square" /></a>
  <a href="https://deepwiki.com/alibaba/open-code-review"><img alt="Ask DeepWiki" src="https://img.shields.io/badge/Ask-DeepWiki-blue?style=flat-square" /></a>
  <a href="https://www.bestpractices.dev/projects/13328"><img alt="OpenSSF Best Practices" src="https://img.shields.io/badge/OpenSSF-Gold-D4AF37?style=flat-square" /></a>
</p>
<p align="center">
  <a href="#supported-platforms"><img alt="Windows" src="https://img.shields.io/badge/Windows-supported-blue.svg" /></a>
  <a href="#supported-platforms"><img alt="macOS" src="https://img.shields.io/badge/macOS-supported-blue.svg" /></a>
  <a href="#supported-platforms"><img alt="Linux" src="https://img.shields.io/badge/Linux-supported-blue.svg" /></a>
  <a href="#supported-agents"><img alt="Claude Code" src="https://img.shields.io/badge/Claude_Code-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Codex" src="https://img.shields.io/badge/Codex-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Copilot CLI" src="https://img.shields.io/badge/Copilot_CLI-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Cursor" src="https://img.shields.io/badge/Cursor-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Kimi Code" src="https://img.shields.io/badge/Kimi_Code-supported-blueviolet.svg" /></a>
</p>
<p align="center">
  <a href="../../README.md">English</a> | <a href="README.zh-CN.md">简体中文</a> | <a href="README.ja-JP.md">日本語</a> | <a href="README.ko-KR.md">한국어</a> | <a href="README.ru-RU.md">Русский</a> | Türkçe | <a href="README.fr-FR.md">Français</a> | <a href="README.vi-VN.md">Tiếng Việt</a> | <a href="README.id-ID.md">Bahasa Indonesia</a> | <a href="README.pt-BR.md">Português (Brasil)</a>
</p>

---

## Open Code Review nedir?

Open Code Review, yapay zekâ destekli bir kod inceleme komut satırı aracıdır. Alibaba Group'un kurum içi resmî yapay zekâ kod inceleme asistanı olarak doğdu; son iki yılda on binlerce geliştiriciye hizmet verip milyonlarca kod hatası tespit etti. Büyük ölçekte kapsamlı doğrulamadan sonra topluluk için açık kaynaklı bir projeye dönüştürdük. Başlamak için bir model uç noktası yapılandırmanız yeterlidir.

Git farklarını okur, değişen dosyaları araç kullanabilen bir ajan aracılığıyla yapılandırılabilir bir büyük dil modeline (LLM) gönderir ve satır düzeyinde hassas, yapılandırılmış inceleme yorumları üretir. Ajan tüm dosya içeriğini okuyabilir, kod tabanında arama yapabilir ve bağlam için diğer değişen dosyaları inceleyebilir; böylece yalnızca yüzeysel fark yorumları değil, derinlemesine incelemeler sağlar. `ocr scan`, fark incelemesine ek olarak tanıdık olmayan kod tabanlarını veya anlamlı fark içermeyen dizinleri denetlemek için dosyaların tamamını inceler.

Ayrıntılar için [resmî web sitesini](https://open-codereview.ai) ziyaret edin.

![Öne çıkanlar](../../imgs/highlights-tr.png)

## Karşılaştırmalı değerlendirme

> Open Code Review’ı değerlendirme veri kümesindeki performansından ve Alibaba’daki on binlerce geliştiricinin günlük kod inceleme görevlerinden yararlanarak sürekli geliştiriyoruz. Aracı geniş ölçekte günlük kullanıma uygun hâle getirmek için inceleme kalitesi, token tüketimi ve inceleme süresi arasında denge gözetiyoruz.

Kod incelemelerinin kalitesini [AACR-Bench](https://open-codereview.ai/benchmark) ile değerlendiriyoruz. Bu kıyaslama, çeşitli programlama dillerinde yazılmış açık kaynak projelerindeki gerçek pull request’leri temel alır. Veri kümesi, geliştiricilerin yazdığı inceleme yorumlarıyla farklı yapay zekâ modellerinin ürettiği yorumları bir araya getirir. Her iki kaynaktan gelen yorumlar temizlenir; kıdemli mühendisler ise hata etiketlerini çapraz kontrolden geçirir.

AACR-Bench v2.1 için hakem model olarak **Claude Sonnet 5.5** kullanıyoruz. İstem ve parametreler için AACR-Bench’in varsayılan ayarlarını kullanıyoruz. Her sürümün değerlendirme ayrıntıları için [sıralama tablosuna](https://open-codereview.ai/benchmark) bakın.

<a href="https://huggingface.co/datasets/Alibaba-Aone/aacr-bench"><img src="https://huggingface.co/favicon.ico" alt="Hugging Face" width="20" height="20" /> Hugging Face üzerinde AACR-Bench veri kümesini inceleyin</a>.

| Ölçüt                    | Neyi ölçer?                                            | Neden önemli?                                          |
| ------------------------ | ------------------------------------------------------ | ------------------------------------------------------ |
| **F1**                   | Kesinlik ve duyarlılığın harmonik ortalaması           | Genel inceleme kalitesini tek sayıyla ifade eder       |
| **Precision (kesinlik)** | Bildirilen sorunlar içinde gerçek hata olanların oranı | Yüksek olması, ele alınacak yanlış alarmın azalmasıdır |
| **Recall (duyarlılık)**  | Gerçek hataların bulunan kısmı                         | Yüksek olması, incelemeden kaçan hataların azalmasıdır |
| **Ortalama süre**        | İnceleme başına geçen gerçek süre                      | CI işlem hattının gecikmesini etkiler                  |
| **Ortalama token**       | İnceleme başına toplam token tüketimi                  | API maliyetini doğrudan etkiler                        |

![Karşılaştırmalı değerlendirme](../../imgs/benchmark-en.png)

## Neden Open Code Review?

### Genel amaçlı ajanlarla yaşanan sorunlar

Claude Code gibi genel amaçlı ajanları becerilerle kod incelemesinde kullandıysanız şu sorunlarla karşılaşmış olabilirsiniz:

- **Eksik kapsam** — Büyük değişiklik kümelerinde ajanlar işin kolayına kaçıp yalnızca bazı dosyaları inceleme ve diğerlerini atlama eğilimindedir.
- **Konum kayması** — Bildirilen sorunlar sıklıkla gerçek kod konumuyla uyuşmaz; satır numaraları veya dosya başvuruları hedeften sapar.
- **Tutarsız kalite** — Doğal dille yönlendirilen becerilerde hata ayıklamak zordur; küçük istem değişiklikleriyle inceleme kalitesi belirgin biçimde dalgalanır.

Temel neden, yalnızca dile dayanan bir mimaride inceleme sürecini sınırlayan kesin kuralların bulunmamasıdır.

### Temel tasarım: Belirlenimci mühendislik × ajan hibriti

Open Code Review, belirlenimci mühendisliği ajanla birleştirir; her biri en iyi yaptığı işi üstlenir.

**Belirlenimci mühendislik — Kesin kurallar**

_Hata yapılmaması gereken_ inceleme adımlarında doğruluğu dil modeli değil, mühendislik mantığı sağlar:

- **Hassas dosya seçimi** — İncelenecek ve filtrelenecek dosyaları kesin olarak belirleyerek önemli değişikliklerin atlanmasını önler.
- **Akıllı dosya gruplama** — İlgili dosyaları tek inceleme biriminde toplar (ör. `message_en.properties` ve `message_zh.properties`). Her grup yalıtılmış bağlama sahip bir alt ajan olarak çalışır. Bu böl ve yönet yaklaşımı çok büyük değişikliklerde de kararlı kalır ve eşzamanlı incelemeyi doğal olarak destekler.
- **Ayrıntılı kural eşleştirme** — İnceleme kurallarını dosyaların özellikleriyle eşleştirerek modelin dikkatini ilgili kurallara yoğunlaştırır ve bilgi gürültüsünü kaynağında azaltır. Şablon motoruna dayalı eşleştirme, yalnızca dille yönlendirmeye göre daha kararlı ve öngörülebilirdir.
- **Harici konumlandırma ve yeniden değerlendirme modülleri** — Bağımsız yorum konumlandırma ve yorum yeniden değerlendirme modülleri, yapay zekâ yorumlarının hem konum hem içerik doğruluğunu sistematik olarak iyileştirir.

**Ajan — Dinamik karar verme**

Ajanın güçlü yanları, dinamik kararlar ve dinamik bağlam getirme üzerinde yoğunlaşır:

- **Senaryoya özel istemler** — Kod incelemesi için derinlemesine optimize edilmiş istem şablonları, etkinliği artırırken token tüketimini azaltır.
- **Senaryoya özel araç kümesi** — Büyük ölçekli üretim verilerindeki araç çağrı kayıtlarının; çağrı sıklığı dağılımları, araç başına tekrar oranları ve yeni araçların tüm çağrı zincirine etkisi dahil ayrıntılı analizinden elde edilmiştir. Kod incelemesi için özel olarak geliştirilmiş bu araç kümesi, genel amaçlı ajan araç kümelerine göre daha kararlı ve öngörülebilirdir.

## Kullanım

<a id="supported-platforms"></a>

### Gereksinimler

- **İşletim sistemi:** Windows, macOS veya Linux.
- **Git >= 2.41** — Open Code Review, fark oluşturma, kod arama ve depo işlemleri için Git kullanır.

<a id="supported-agents"></a>

### Ajan becerileri

Becerileri Claude Code, Codex, Copilot CLI, Cursor, Google Antigravity, Kimi Code veya Agent Skills destekleyen ve yerel komut çalıştırabilen başka bir ajanda kullanın. Her iki mod da **Git >= 2.41** ve **`ocr` CLI** gerektirir; yalnızca yerel OCR modu bir OCR model sağlayıcısı ister.

#### 1. Becerileri kurun

İncelemek istediğiniz projede çalıştırın; kurulum aracında becerileri ve ajanınızı seçin:

```bash
npx skills add alibaba/open-code-review
```

Beceriler, ortam izinlerine bağlı olarak eksikse `ocr` kurması için ajanınızı yönlendirir. Önceden `npm install -g @alibaba-group/open-code-review` ile de kurabilirsiniz. Eklenti veya elle kurulum için [ajana özel kurulum kılavuzuna](../../plugins/open-code-review/README.md) bakın ya da [`skills/`](../../skills/) içindeki istediğiniz klasörleri ajanınızın beceri dizinine kopyalayın.

#### 2. İnceleme modunu seçin

|                           | Yerel OCR modu                                                        | Görev devri modu                                                                              |
| ------------------------- | --------------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| Beceri                    | [`open-code-review`](../../skills/open-code-review/SKILL.md)          | [`open-code-review-delegate`](../../skills/open-code-review-delegate/SKILL.md)                |
| Kim inceler?              | OCR'ın uzman inceleme ajanı ve işlem hattı                            | OCR'ın işlem hattı ve kurallarını izleyen mevcut kodlama ajanınız                             |
| Model ve kimlik doğrulama | OCR'ın kendi sağlayıcı ayarları                                       | Ajan ortamınızın mevcut modeli ve kimlik doğrulaması                                          |
| Ne zaman seçilmeli?       | OCR için model uç noktanız varsa ve tam inceleme hattını istiyorsanız | Ayrı API anahtarınız yoksa veya mevcut ajan aboneliğinizi/kurulumunuzu kullanmak istiyorsanız |

**Ayrı anahtarınız yok mu? Görev devri moduyla başlayın.** Bu mod OCR sağlayıcı kurulumunu atlar; ajan ortamının kimlik doğrulamasını, kullanım sınırlarını veya maliyetlerini kaldırmaz. Ajan aboneliği, yerel OCR modu için otomatik olarak API kimlik bilgisi sayılmaz. Görev devri modunda CLI ve beceri birlikte dosya seçimi, kural çözümleme, kapsam gereksinimleri ve yapılandırılmış raporlama sağlar. Analiz, konumlandırma ve raporlamayı bu akış içinde mevcut ajan yapar; OCR'ın tam yerel işlem hattı çalışmaz.

Yerel OCR modu için `ocr config provider` ve `ocr config model` ile bir kez sağlayıcı ayarlayın. Kimlik doğrulama sağlayıcıya bağlıdır; [Yapılandırma](https://open-codereview.ai/docs/configuration) bölümüne bakın.

### CLI

#### Kurulum

```bash
npm install -g @alibaba-group/open-code-review
```

Kurulumdan sonra `ocr` komutunu herhangi bir dizinde çalıştırabilirsiniz.

Diğer kurulum yolları (kurulum betiği, GitHub Release ikili dosyası, kaynaktan derleme) için [Kurulum](https://open-codereview.ai/docs/installation) bölümüne bakın.

#### Hızlı başlangıç

**1. LLM yapılandırması**

[Görev devri modunu](https://open-codereview.ai/docs/delegate) kullanmıyorsanız kod incelemeden önce bir LLM yapılandırmalısınız.

- **Modeli OCR çağırır:** `ocr review`, `/open-code-review:review` komutu ve `open-code-review` becerisi, Claude Code Team/Pro abonelik girişinizi değil OCR'ın kendi sağlayıcı ayarlarını kullanır. Kimlik doğrulama gereksinimleri sağlayıcıya bağlıdır; [Yapılandırma](https://open-codereview.ai/docs/configuration) bölümüne bakın.
- **Modeli mevcut ajan çağırır:** `/open-code-review:delegate-review` komutu ve `open-code-review-delegate` becerisi, ajan ortamının modelini ve kimlik doğrulamasını kullanır. OCR'da ayrı LLM ayarı veya kimlik bilgisi gerekmez. [Claude Code kurulumuna](../../plugins/open-code-review/README.md#claude-code) bakın.

```bash
ocr config provider          # Yerleşik bir sağlayıcı seçin veya özel bir sağlayıcı ekleyin
ocr config model             # Etkin sağlayıcı için bir model seçin
```

![Model sağlayıcıları](../../imgs/providers.jpg)

Etkileşimli arayüz sağlayıcı seçimi, API anahtarı girişi ve model ayarlarında yol gösterir, ardından bağlantıyı otomatik test eder.

CLI kurulumu, ortam değişkenleri, özel sağlayıcılar ve gelişmiş ayarlar için [Yapılandırma](https://open-codereview.ai/docs/configuration) bölümüne bakın.

**2. İnceleme**

```bash
cd your-project

# Çalışma alanı — indekse eklenmiş ve eklenmemiş değişikliklerle izlenmeyen dosyaları inceleyin
ocr review

# Geçerli dalın main'den ayrıldıktan sonraki değişikliklerini inceleyin (--to verilmezse HEAD kullanılır)
ocr review --from main

# Dal aralığı — feature-branch dalındaki değişiklikleri main ile ortak atadan itibaren inceleyin
ocr review --from main --to feature-branch

# Tek bir commit'i inceleyin
ocr review --commit abc123

# Yarıda kalan dal aralığı veya commit incelemesine devam edin
ocr session list
ocr review --from main --to feature-branch --resume <session-id>

# Tam dosya taraması — fark yerine dosyaların tamamını inceleyin (Git geçmişi gerekmez)
ocr scan                          # Deponun tamamını tarayın
ocr scan --path internal/agent    # Bir dizini veya belirli dosyaları tarayın
ocr scan --resume <session-id>    # Yarıda kalan tam dosya taramasına devam edin

# Sonuçları bir dosyaya kaydedin (OCR'yi çalıştıran yapay zekâ ajanları için önerilir)
ocr review --format json --output result.json

# Görev devri modu — incelemeyi kodlama ajanınız yürütür
# OCR dosyaları seçer ve kuralları belirler; LLM yapılandırması gerekmez
ocr delegate preview
ocr delegate rule src/main.go src/handler.go
```

`ocr session list` tamamlanan oturumları önbelleğe alır. Önbelleği geçersiz kılması gereken her değişiklik algılanamayabilir. Büyük bir günlük dosyasının yalnızca ortasını düzenlerseniz ve dosya kimliği, boyutu, zaman damgaları ile dosyanın başından ve sonundan örneklenen içerik değişmezse listede eski bir özet görünebilir. Önbelleğin bir sonraki listelemede yeniden oluşturulması için deponun oturum dizininden `.ocr-list-v1.cache` dosyasını silin.

## Belgeler

Tüm belgeler **[open-codereview.ai/docs](https://open-codereview.ai/docs)** adresindedir:

- [Hızlı başlangıç](https://open-codereview.ai/docs/quickstart) — kurulum ve ilk inceleme
- [Kurulum](https://open-codereview.ai/docs/installation) — tüm platformlar ve paket yöneticileri
- [CLI başvuru kılavuzu](https://open-codereview.ai/docs/cli-reference) — tüm komutlar ve seçenekler
- [İnceleme kuralları](https://open-codereview.ai/docs/review-rules) — yol filtreleme ve hedeflemeyle kuralları özelleştirme
- [Yapılandırma](https://open-codereview.ai/docs/configuration) — ayar anahtarları ve ortam değişkenleri
- [MCP sunucusu](https://open-codereview.ai/docs/mcp) — inceleme ajanına harici araçlar ekleme
- Kodlama ajanı entegrasyonları — kullandığınız platformu seçin
  - [Claude Code](../../plugins/open-code-review/README.md#claude-code) — inceleme komutları sağlayan eklenti
  - [Codex](../../plugins/open-code-review/README.md#codex) — çağrılabilir inceleme becerileri sağlayan eklenti
  - [Copilot CLI](../../plugins/open-code-review/README.md#copilot-cli) — yerel mod ve görev devri modu için inceleme becerileri sağlayan eklenti
  - [Cursor](../../plugins/open-code-review/README.md#cursor) — taşınabilir inceleme becerileri sağlayan eklenti
  - [Google Antigravity](../../pages/src/content/docs/tr/integrations/agent-skill.md#google-antigravity) — yerel OCR modunu ve görev devri modunu destekleyen kod inceleme eklentisi
  - [Kimi Code](../../plugins/open-code-review/README.md#kimi-code) — inceleme komutları ve becerileri sağlayan eklenti
  - [MiniMax Code](../../plugins/open-code-review/README.md#minimax-code) — inceleme becerilerini MiniMax Code'a kurma
  - [OpenCode](../../plugins/open-code-review/opencode/README.md) — yerel inceleme araçları ve komutları
  - [QCA Forward](../../plugins/open-code-review/qca/README.md) — QCA modeli ve yayıma hazır şablonla görev devri modu
  - [Beceri uyumlu ajanlar](https://open-codereview.ai/docs/agent-skill) — taşınabilir ajan becerisini kurma
- İnceleme yürütme modları — entegrasyondan sonra modeli kimin çağıracağını seçin
  - [Varsayılan (OCR yönetiminde)](https://open-codereview.ai/docs/configuration) — incelemeyi OCR, yapılandırılmış LLM ile yürütür
  - [Görev devri modu](https://open-codereview.ai/docs/delegate) — incelemeyi kodlama ajanınız kendi LLM'iyle yürütür; OCR API anahtarı gerekmez
- [CI/CD entegrasyonu](https://open-codereview.ai/docs/cicd) — GitHub Actions, GitLab CI, GitFlic CI, Gerrit ve Azure Pipelines
- [Oturum görüntüleyici](https://open-codereview.ai/docs/viewer) — tarayıcıda oturumları inceleyip yeniden oynatma; yorumları düzeltildi veya yok sayıldı olarak işaretleyip bulguları ele alırken gizleme
- [Telemetri](https://open-codereview.ai/docs/telemetry) — gözlemlenebilirlik için OpenTelemetry entegrasyonu
- [Sık sorulan sorular](https://open-codereview.ai/docs/faq) — yaygın sorular ve sorun giderme

## Katkıda bulunma

Bu proje katkı veren herkes sayesinde var. Geliştirme ortamını kurmak, kodlama kurallarını öğrenmek ve PR göndermek için [katkı kılavuzuna](CONTRIBUTING.tr-TR.md) bakın.

<a href="https://github.com/alibaba/open-code-review/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=alibaba/open-code-review" />
</a>

## Lisans

[Apache-2.0](../../LICENSE) — Telif hakkı 2026 Alibaba
