---
title: Início rápido
sidebar:
  order: 3
---

Faça sua primeira revisão de código em poucos minutos.

## Pré-requisitos {#prerequisites}

- **Git ≥ 2.41**
- **Node.js ≥ 18**
- **Chave de API de um LLM** (dispensável se você usar o [Modo de delegação](../integrations/delegate/))

## Passo 1: instale a CLI {#step-1-install-the-cli}

```bash
npm install -g @alibaba-group/open-code-review
```

```bash
ocr version
```

> Veja [Instalação](../installation/) para outros métodos.

## Passo 2: configure um LLM {#step-2-configure-an-llm}

> Se você usa o [Modo de delegação](../integrations/delegate/) (por exemplo, rodando dentro do Claude Code), o agente hospedeiro fornece o modelo: pule para o Passo 4.

```bash
ocr config provider
```

Ele permite escolher um provedor nativo ou personalizado, informar uma chave de API e selecionar um modelo, salva tudo no arquivo de configuração e depois executa `ocr llm test` uma vez para verificar o endpoint. Para trocar de modelo depois:

```bash
ocr config model
```

### Alternativa: comando não interativo {#alternative-non-interactive-command}

No CI ou em um ambiente sem TUI, grave a mesma configuração diretamente com `ocr config set`:

```bash
ocr config set provider                    anthropic
ocr config set model                       claude-opus-5-5
ocr config set providers.anthropic.api_key sk-ant-xxxxxxxxxx
```

## Passo 3: teste a conectividade {#step-3-test-connectivity}

```bash
ocr llm test
```

Se aparecer um erro como `no valid LLM endpoint configured`, revise a configuração do Passo 2. Um 401 / 403 significa que o token está errado ou expirou.

## Passo 4: faça sua primeira revisão {#step-4-run-your-first-review}

Entre em qualquer repositório Git e execute:

```bash
cd path/to/your-repo

# Workspace mode — reviews staged + unstaged + untracked changes (default)
ocr review

# Branch range — reviews feature-branch's changes since it diverged from main (merge-base mode)
ocr review --from main --to feature-branch

# Single commit — reviews the diff that commit introduced
ocr review --commit abc123
```

> Veja a [Referência da CLI](../cli-reference/) para a lista completa de flags do `ocr review` (ajuste de concorrência, formato de saída, modo de público, contexto de requisitos e mais) e todos os outros subcomandos.

### Quer ver antes o que seria revisado? {#want-to-see-what-would-be-reviewed-first}

```bash
ocr review --preview              # workspace
ocr review -c abc123 --preview    # commit
```

### Saída em JSON para sistemas {#json-output-for-systems}

O `--audience agent` desativa a interface de progresso voltada a pessoas, então a única coisa no stdout é o JSON / resumo final: exatamente o que um agente ou script de CI precisa.

```bash
ocr review --format json --audience agent > review.json
```

## Veja também {#see-also}

- [Instalação](../installation/): todos os métodos de instalação e o diretório de estado do OCR.
- [Configuração](../configuration/): todas as variáveis de ambiente, chaves de configuração e provedores nativos.
- [Referência da CLI](../cli-reference/): todos os subcomandos, flags e modos de saída.
- [Regras de revisão](../review-rules/): personalize o que é revisado.
- [Integrações](../integrations/coding-agents/) — configure o OCR no seu agente de código ou use o [guia de CI/CD](../integrations/ci/).
- [FAQ](../faq/): erros conhecidos e como resolvê-los.
