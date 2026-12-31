---
title: Yükleme
---

Git 2.41+ · macOS / Linux / Windows

## NPM (önerilen) {#npm-recommended}

```bash
npm install -g @alibaba-group/open-code-review
```

Belirli bir sürüme sabitlemek için:

```bash
npm install -g @alibaba-group/open-code-review@<version>
```

## Homebrew (macOS / Linux) {#homebrew-macos-linux}

```bash
brew install open-code-review
```

## Yükleme betiği (curl | sh) {#install-script-curl-sh}

macOS / Linux (amd64, arm64)

```bash
curl -fsSL https://open-codereview.ai/install.sh | sh
```

Windows'ta (PowerShell 5.1+) PowerShell yükleyicisini kullanın:

```powershell
irm https://open-codereview.ai/install.ps1 | iex
```

Aynı `OCR_INSTALL_DIR`, `OCR_VERSION` ve `OCR_GITHUB_MIRROR` değişkenlerini destekler (`$env:OCR_INSTALL_DIR` / `$env:OCR_VERSION` / `$env:OCR_GITHUB_MIRROR` ile ayarlanır). Varsayılan yükleme konumu `%LOCALAPPDATA%\Programs\ocr` dizinidir.

<details>
<summary>GitHub aynası kullanma</summary>

| Değişken | Varsayılan | Amaç |
|---|---|---|
| `OCR_INSTALL_DIR` | `/usr/local/bin` | `ocr` ikili dosyasının yerleştirileceği dizin. |
| `OCR_VERSION` | son sürüm | Belirli bir sürüm etiketine sabitleme (ör. `v1.2.3`). |
| `OCR_GITHUB_MIRROR` | *(ayarlanmamış)* | Sürüm ikili dosyasını ve sağlama toplamını bir GitHub ayna alan adı üzerinden indirme (ör. `gh-proxy.com`). |

GitHub'a ağ erişiminin yavaş olduğu bölgelerde ikili dosyayı ve sağlama toplamını ayna üzerinden indirmek için `OCR_GITHUB_MIRROR` değişkenini ayna alan adına ayarlayın:

```bash
export OCR_GITHUB_MIRROR='YOUR_MIRROR_DOMAIN'
```

Değer yalnızca alan adı olmalıdır: `https://` şeması veya sonda eğik çizgi bulunmamalıdır (`https://gh-proxy.com/` yerine `gh-proxy.com`). Ayna bir *yol öneki* olarak kullanılır: ikili dosya `https://<mirror>/github.com/alibaba/open-code-review/releases/download/<version>/…` adresinden alınır. Alan adını değiştiren aynalar (örneğin `github.com` yerine `hub.example.org` kullananlar) bu biçime uymaz; yol öneki kullanan bir ayna seçin.

Ayna hem ikili dosyayı hem `sha256sum.txt` sağlama toplamını kapsar. `OCR_VERSION` ayarlı değilse sürüm çözümlemesi yine doğrudan GitHub API'sini kullanır. Bu adımı tamamen atlamak için sürümü sabitleyin:

```bash
export OCR_VERSION='v1.2.3'
```

> **Güvenlik notu:** Ayna üçüncü taraf bir hizmettir. `OCR_GITHUB_MIRROR` ayarlandığında ikili dosya ve `sha256sum.txt` aynı aynadan indirilir. Kötü niyetli bir ayna, değiştirilmiş ikili dosyayla eşleşen sağlama toplamı sunabilir; ayna modunda bütünlük garantisi geçerli değildir. Aynaya güvenmiyorsanız indirilen dosyayı [sürümler sayfasındaki](https://github.com/alibaba/open-code-review/releases) asıl `sha256sum.txt` dosyasıyla doğrulayın.

</details>

## GitHub Release ikili dosyası {#github-release-binary}

[GitHub Releases](https://github.com/alibaba/open-code-review/releases) — Sisteminize ve işlemcinize uygun dosya ile `sha256sum.txt` dosyasını indirin. Özeti özgün adla doğrulayıp adı `ocr` (Windows için `ocr.exe`) yapın. macOS ve Linux üzerinde çalıştırma izni verip `PATH` içine yerleştirin.

## Yüklemeyi doğrulama {#verifying-the-install}

```bash
ocr version
ocr review --help
```

[Kabuk tamamlamasını etkinleştirme (isteğe bağlı)](../cli-reference/#ocr-completion)

## Kaynaktan derleme {#build-from-source}

[Katkıda bulunma](../contributing/)

## Güncelleme {#updating}

NPM ile yüklendiğinde `ocr` varsayılan olarak kendini otomatik günceller (statik ikili dosya bu mekanizmayı kullanmaz). Her `ocr` çalıştırmasında sarmalayıcı arka planda sessizce paket kayıt deposundaki son sürümü kontrol eder. Güncelleme varsa mevcut incelemeyi etkilemeden otomatik yükseltir. Kontroller arasında 18 dakikalık bekleme süresi vardır; `OCR_UPDATE_INTERVAL` ile dakika cinsinden ayarlanabilir.

Otomatik güncellemeyi kapatmak için `OCR_NO_UPDATE` değişkenine boş olmayan bir değer atayın:

```bash
export OCR_NO_UPDATE=1
```

Bu ayar arka plandaki güncelleme denetimlerini ve otomatik yükseltmeleri kapatır. Önceden önbelleğe alınmış yükseltme bildirimi yine de görünebilir.

```bash
brew upgrade open-code-review
```

## Kaldırma {#uninstalling}

```bash
npm uninstall -g @alibaba-group/open-code-review
```

```bash
brew uninstall open-code-review
```

[Hızlı başlangıç](../quickstart/) · [Model yapılandırma](../configuration/) · [Gelişmiş ayarlar](../advanced-configuration/) · [Sık sorulan sorular](../faq/)
