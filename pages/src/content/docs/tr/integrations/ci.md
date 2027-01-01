---
title: CI/CD
---

OCR ile pull request (PR) veya merge request (MR) değişikliklerini inceleyin ve bulguları ilgili satırlara yorum olarak gönderin. Platformunuzu seçin:

[GitHub Actions](#github-actions) · [GitLab CI](#gitlab-ci) · [Diğer platformlar](#other-platforms)

## GitHub Actions {#github-actions}

### İş akışını kurma {#github-setup}

[ocr-review.yml](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/ocr-review.yml) dosyasını varsayılan dalda `.github/workflows/ocr-review.yml` olarak kaydedin. Değişiklikleri okumak ve yorum göndermek için `contents: read` ve `pull-requests: write` izinlerini koruyun.

İş akışı `pull_request_target` olaylarında (`opened`, `synchronize`, `reopened`) çalışır. Üyeler, sahipler ve işbirlikçiler PR'a `/open-code-review` veya `@open-code-review` ile başlayan bir yorum yazarak incelemeyi tekrarlayabilir.

> `pull_request_target`, çatallardan gelen PR'larda bile depo sırlarına erişebilir. Güvenilen taban dalının kullanılmasını ve yorum sahibinin denetlenmesini sağlayan adımları koruyun. Bu görevde güvenilmeyen PR kodunu çalıştırmayın.

### Model ayarları {#required-secrets}

**Settings → Secrets and variables → Actions**

| Bölüm | Ad | Değer |
|---|---|---|
| Secrets | `OCR_LLM_URL` | Model API uç noktası |
| Secrets | `OCR_LLM_AUTH_TOKEN` | API belirteci |
| Variables | `OCR_LLM_MODEL` | Model kimliği |
| Variables | `OCR_LLM_USE_ANTHROPIC` | `true`: Anthropic Messages · `false`: OpenAI Chat Completions |

Küçük bir kod değişikliği içeren PR açın. Actions altında **OpenCodeReview PR Review** sonucunu, ardından PR'da özeti ve varsa satır içi yorumları kontrol edin.

### Action girdileri {#action-inputs}

`alibaba/open-code-review@main` adımındaki mevcut `with:` bloğuna gereken girdileri ekleyin. Yorumla tetiklenen incelemelerin doğru commit'leri kullanması için model ayarlarını, `base_ref` ve `head_sha` değerlerini koruyun.

```yaml
language: English
effort: medium
review_concurrency: '4'
stream_progress: 'true'
```

| Girdi | Kullanım |
|---|---|
| `ocr_version` | Action referansından bağımsız CLI sürümü. Varsayılan `latest`. En az 1.9.6 kararlı sürümü gerekir. |
| `effort` | İnceleme turu ayarı: `low` / `medium` / `high` · CLI ≥ 1.10.0 |
| `max_tokens_budget` | Toplam girdi ve çıktı token bütçesi. `0` sınırsızdır. Bütçe biterse kapsamı kontrol edin. |
| `stream_progress` | İlerlemeyi görev günlüğünde gösterir. `true` → CLI ≥ 1.9.8 |
| `background` | [Bu incelemenin bağlamı](../../reviewing-requirements/) |
| `rule` | [Kural dosyasının yolu](../../review-rules/) |
| `llm_protocol` | `anthropic` / `openai` / `openai-responses` (`llm_use_anthropic` yerine geçer) |
| `llm_reasoning_effort` | `minimal` / `low` / `medium` / `high` / `max` · Yalnızca OpenAI uyumlu protokoller için. `llm_extra_body` içindeki `reasoning_effort` önceliklidir. |
| `github_token` | Yorumlar varsayılan olarak `GITHUB_TOKEN` ile gönderilir. [GitHub App örneği](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/README.md#customize-the-review-comment-author-with-github-app) bölümüne bakın. |

[action.yml](https://github.com/alibaba/open-code-review/blob/main/action.yml) · [JSON / SARIF](../../cli-reference/#output) · [Diğer örnekler](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/README.md)

### Sorun giderme {#github-troubleshooting}

- **Çalışmıyor mu?** **Settings → Actions → Policies** altında [iş akışı ilkesini](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution#creating-a-workflow-execution-policy) denetleyin. Herkese açık depolarda bu iş akışı için `pull_request_target` açıkça izinli olmalıdır. Yorumla yeniden çalıştırmak için `issue_comment` gerekir.
- **İnceleme eksik mi?** Çalıştırma çıktılarını indirin. `ocr-stderr.log` ve `ocr-result.json` içindeki `manifest.coverage` alanını kontrol edin. Bütçe bittiğinde kısmi inceleme başarılı sayılabilir.

## GitLab CI {#gitlab-ci}

### İki dosyayı da ekleyin {#gitlab-setup}

İki dosyayı da depo köküne kopyalayın. [`.gitlab-ci.yml`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/.gitlab-ci.yml) MR için OCR'ı çalıştırır. [`post_review.py`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/post_review.py) özeti ve satır içi tartışmaları yayımlar.

Mevcut bir işlem hattınız varsa şablonu `ci/ocr-review.yml` olarak kaydedip yapılandırmaya ekleyin. `stages` listesine `review` ekleyin. Betiği depo kökünde bırakın veya görevdeki yolu değiştirin.

```yaml
include:
  - local: 'ci/ocr-review.yml'
```

### CI/CD değişkenleri {#gitlab-variables}

**Settings → CI/CD → Variables**

`OCR_LLM_URL`, `OCR_LLM_AUTH_TOKEN` ve `OCR_LLM_MODEL` değerlerini ayarlayın. Belirteçleri maskeleyin. Şablon OpenAI Chat Completions kullanır ve `llm.extra_body` ile düşünme modunu kapatır. `llm.use_anthropic` ve `llm.extra_body` ayarlarını sağlayıcınıza göre kontrol edin.

Yorumlar için `api` kapsamlı `GITLAB_API_TOKEN` kullanın. Belirtilmezse betik `CI_JOB_TOKEN` dener ancak yorum izni olmayabilir. Kimlik bilgilerini yalnızca güvenilen görevlerle paylaşın.

| İsteğe bağlı değişken | Amaç |
|---|---|
| `OCR_VERSION` | CLI sürümünü sabitleyin · Varsayılan: `latest` |
| `OCR_LANGUAGE` | İnceleme dili |
| `OCR_BACKGROUND` | `--background` |
| `OCR_RULE` | `--rule` |
| `OCR_REVIEW_CONCURRENCY` | `--concurrency` |

### Sonucu kontrol etme {#gitlab-results}

MR açıp `code-review` görevini kontrol edin. İnceleme başarısız olsa bile görev mevcut sonuçları yayımlamayı dener. Çıktılardan `.ocr/ocr-result.json` ve `.ocr/ocr-stderr.log` dosyalarını inceleyin.

- `Cannot find merge-base` → Ortak atayı bulmak için `GIT_DEPTH: 0` ayarını koruyun.
- `403` → Proje üyeliğini, belirteç kapsamını ve GitLab sunucusunu kontrol edin.

[GitLab örnekleri ve gelişmiş ayarlar](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/README.md)

## Diğer platformlar {#other-platforms}

[Bitbucket Pipelines](https://github.com/alibaba/open-code-review/blob/main/examples/bitbucket_pipelines/README.md) · [CodeUp](https://github.com/alibaba/open-code-review/blob/main/examples/codeup_ci/README.md) · [GitFlic](https://github.com/alibaba/open-code-review/blob/main/examples/gitflic_ci/README.md) · [Gerrit](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/README.md) · [Azure Pipelines](https://github.com/alibaba/open-code-review/blob/main/examples/azure_pipelines/README.md)

[CLI başvurusu](../../cli-reference/) · [Model yapılandırma](../../configuration/) · [Gelişmiş ayarlar](../../advanced-configuration/)
