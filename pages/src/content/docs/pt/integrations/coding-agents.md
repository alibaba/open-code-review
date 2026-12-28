---
title: Agentes de código
---

O Open Code Review (OCR) se integra a agentes de código por meio de plugins específicos de cada plataforma e de Agent Skills portáteis.

Escolha a plataforma e depois o modelo para a revisão. Ambos os modos usam Git 2.41+ e a CLI `ocr`.

## Escolha seu agente {#choose-your-agent}

| Agente | Integração | Instalação |
| --- | --- | --- |
| Claude Code | Comandos de barra | [Guia do Claude Code](../claude-code/) |
| GitHub Copilot CLI | Agent Skills | [Guia do Copilot CLI](../copilot-cli/) |
| Codex | Agent Skills | [Instalação no Codex](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#codex) |
| Cursor | Agent Skills | [Instalação no Cursor](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#cursor) |
| Google Antigravity | Agent Skills | [Instalação no Antigravity](../agent-skill/#google-antigravity) |
| Kimi Code | Comandos de barra e Agent Skills | [Instalação no Kimi Code](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#kimi-code) |
| MiniMax Code | Agent Skills | [Instalação no MiniMax Code](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/README.md#minimax-code) |
| OpenCode | Ferramentas nativas | [Guia do OpenCode](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/opencode/README.md) |
| QCA Forward | Agent Skill e template do Forward | [Guia do QCA Forward](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/qca/README.md) |

## Escolha um modo de revisão {#choose-a-review-mode}

- **Revisão pelo OCR.** O OCR realiza a revisão com o [LLM configurado](../../configuration/).
- **Revisão delegada.** O agente hospedeiro faz a revisão com seu próprio modelo. O OCR seleciona os arquivos e fornece as regras de revisão. Consulte o [modo de delegação](../delegate/).

O QCA Forward usa a revisão delegada. As demais integrações da tabela oferecem os dois modos.

## Outros agentes de código {#other-coding-agents}

Para integrações com agentes de código em outras plataformas, siga o [guia de Agent Skill](../agent-skill/) se seu agente puder carregar Agent Skills e executar comandos locais.
