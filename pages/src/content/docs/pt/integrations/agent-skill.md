---
title: Agent Skills
---

Escolha a plataforma e depois o modelo para a revisão. Ambos os modos usam Git 2.41+ e a CLI `ocr`. [Agentes de código](../integrations/coding-agents/)

## Instalação {#install}

Execute dentro do projeto em que você quer a skill disponível:

```bash
npx skills add alibaba/open-code-review --skill open-code-review
```

Isso instala o diretório da skill a partir do
[registro de skills](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md)
e o coloca no projeto, para que qualquer agente de código que siga a
convenção de skills o carregue na próxima invocação. Execute o
comando de novo para atualizar a skill para a versão mais recente.

> **Pré-requisitos:** o modo nativo precisa de um provedor de modelo do OCR configurado
> localmente; não cole credenciais na conversa. Se o `ocr` estiver
> ausente, as instruções de solução de problemas da skill cobrem a instalação via
> `npm install -g @alibaba-group/open-code-review`. Apenas o modo de PR do GitHub
> precisa também de Python 3 e do `gh` autenticado. Veja [Configuração](../../configuration/).

## Inicie uma revisão {#usage}

```text
Use open-code-review para revisar minhas alterações locais.
```

Para usar a assinatura do agente, peça `open-code-review-delegate`. Limites e custos do agente continuam valendo.

```bash
npx skills add alibaba/open-code-review --skill open-code-review-delegate
```

```text
Use open-code-review-delegate para revisar minhas alterações locais.
```

[GitHub PR](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md) · [FAQ](../faq/)

<details>
<summary>cópia manual (para todo o sistema)</summary>

Se preferir instalar a skill globalmente em vez de por projeto, copie
a pasta para o seu diretório de skills:

```bash
mkdir -p ~/.claude/skills
cp -R /path/to/open-code-review/skills/open-code-review ~/.claude/skills/
```

Assim a skill fica disponível para todos os projetos da máquina.

</details>

### Google Antigravity {#google-antigravity}

As duas skills exigem o Git 2.41 ou mais recente e a CLI `ocr`.

```bash
agy plugin install https://github.com/alibaba/open-code-review
```

Para instalar a partir de um checkout local, execute `bash .antigravity-plugin/install-local.sh` na raiz do repositório do OCR (no Windows, pelo Git Bash). O script extrai os arquivos do plugin de `HEAD` e os instala.

Execute `agy plugin list --json` para conferir se as duas skills estão instaladas. Inicie o `agy` no projeto que você quer revisar. Se os comandos não aparecerem em uma sessão da CLI já aberta, execute `/skills reload`.

- `/open-code-review` executa a revisão com o modelo configurado no OCR.
- `/open-code-review-delegate` usa o modelo da sessão do Antigravity para revisar as alterações e relatar os apontamentos. No [modo de delegação](https://open-codereview.ai/docs/delegate), a CLI `ocr` local seleciona os arquivos e fornece as regras de revisão.

[Agentes de código](../integrations/coding-agents/) · [Modo de delegação](../integrations/delegate/)
