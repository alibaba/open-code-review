---
title: Início rápido
---

Faça sua primeira revisão de código em um repositório Git. Os dois caminhos usam Git 2.41+ e a CLI `ocr`.

<!-- agent -->

## 1. Instale as skills {#install-skills}

No projeto, selecione seu agente (Claude Code, Codex, Cursor etc.) e as skills abaixo.

```bash
npx skills add alibaba/open-code-review
```

Se faltar `ocr`, o agente pode instalá-lo com permissão. Instalação manual: [Instalação](../installation/).

## 2. Escolha quem fará a revisão {#choose-mode}

- **Modo nativo (recomendado)** `open-code-review` — O agente especializado do OCR executa a revisão completa, incluindo a localização dos problemas e a verificação dos achados. Antes de começar, configure o modelo com `ocr config provider` no terminal.
- **Modo de delegação** `open-code-review-delegate` — Usa o modelo e a cota do agente, sem credenciais separadas para o OCR.

## 3. Peça a revisão ao agente {#ask-agent}

Envie uma das mensagens abaixo ao agente. No modo de delegação, troque `open-code-review` por `open-code-review-delegate`.

**Revisar alterações locais**

```text
Use open-code-review para revisar minhas alterações locais.
```

**Revisar um PR do GitHub**

Substitua o endereço de exemplo pelo link completo do PR. Para revisar PRs, autentique-se na GitHub CLI (`gh`). O modo nativo também requer Python 3.

```text
Use open-code-review para revisar este PR: https://github.com/alibaba/open-code-review/pull/2471
```

No relatório do agente, confira os arquivos revisados, os problemas e o que não foi possível verificar.

[Agentes de código](../integrations/coding-agents/) · [Modo de delegação](../integrations/delegate/) · [FAQ](../faq/)

<!-- cli -->

## 1. Instale a CLI {#step-1-install-the-cli}

```bash
npm install -g @alibaba-group/open-code-review
```

Este comando requer Node.js. Outras opções: [Instalação](../installation/).

## 2. Conecte um modelo {#step-2-configure-an-llm}

```bash
ocr config provider
```

Escolha o provedor, autentique-se e selecione o modelo. O OCR testa a conexão automaticamente.

## 3. Inicie uma revisão {#step-4-run-your-first-review}

Escolha um comando de acordo com o que deseja revisar. O OCR envia as alterações e o código relevante ao provedor.

```bash
ocr review  # Revisar alterações ainda não comitadas
```

```bash
ocr review --commit HEAD  # Revisar o último commit
```

```bash
ocr review --from main  # Revisar os commits da branch atual desde a divergência de main
```

Acrescente `--preview` ao comando escolhido para conferir o escopo sem chamar o modelo, por exemplo, `ocr review --preview`.

Confira o arquivo, as linhas e o resumo. Exemplo:

```text
─── src/checkout.ts:24 ───
An empty cart passes this check.
[ocr] Summary: 1 file(s) reviewed, 1 comment(s), ...
```

[Revisão de código](../review/) · [Varredura de arquivos](../scan/) · [Visualizador de sessões](../viewer/) · [FAQ](../faq/)
