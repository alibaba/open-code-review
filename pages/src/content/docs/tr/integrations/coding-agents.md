---
title: Kodlama ajanları
---

Open Code Review (OCR), kodlama ajanı entegrasyonları için platforma özel eklentiler ve taşınabilir ajan becerileri (Agent Skills) sunar.

Platformu ve inceleme yapacak modeli seçin. Her iki mod da Git 2.41+ ve `ocr` CLI gerektirir.

## Ajanınızı seçin {#choose-your-agent}

| Ajan | Entegrasyon | Kurulum |
| --- | --- | --- |
| Claude Code | Komutlar | [Claude Code kılavuzu](../claude-code/) |
| GitHub Copilot CLI | Agent Skills | [Copilot CLI kılavuzu](../copilot-cli/) |
| Codex | Agent Skills | [Codex kurulumu](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#codex) |
| Cursor | Agent Skills | [Cursor kurulumu](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#cursor) |
| Google Antigravity | Agent Skills | [Antigravity kurulumu](../agent-skill/#google-antigravity) |
| Kimi Code | Komutlar ve Agent Skills | [Kimi Code kurulumu](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#kimi-code) |
| MiniMax Code | Agent Skills | [MiniMax Code kurulumu](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#minimax-code) |
| OpenCode | Yerleşik araçlar | [OpenCode kılavuzu](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/opencode/README.md) |
| QCA Forward | Agent Skill ve Forward şablonu | [QCA Forward kılavuzu](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/qca/README.md) |

## İnceleme modunu seçin {#choose-a-review-mode}

- **OCR ile inceleme.** OCR, incelemeyi [kendi yapılandırılmış LLM'siyle](../../configuration/) yapar.
- **Devredilen inceleme.** İncelemeyi ana ajanın modeli yapar. OCR dosyaları seçer ve inceleme kurallarını sağlar. Ayrıntılar için [görev devri modu kılavuzuna](../delegate/) bakın.

QCA Forward, görev devri modunu kullanır. Tablodaki diğer entegrasyonlar her iki modu da destekler.

## Diğer kodlama ajanları {#other-coding-agents}

Ajanınız Agent Skills'i destekliyor ve yerel komutları çalıştırabiliyorsa [ajan becerisi kılavuzunu](../agent-skill/) izleyin.
