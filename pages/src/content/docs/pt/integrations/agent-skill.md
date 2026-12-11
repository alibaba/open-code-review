---
title: Agent Skill
sidebar:
  order: 1
---

Registre o OCR como uma skill invocável para que um framework de agentes possa chamá-lo
com as flags certas e o fluxo de verificação dos apontamentos, sem que
você precise reconstruir nada disso no lado de quem chama.

## O que vem no repositório {#what-ships-in-the-repo}

O repositório inclui um manifesto SKILL em
[`skills/open-code-review/SKILL.md`](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md).
Ele define como invocar o OCR, verificar os apontamentos, relatar incertezas
e aplicar correções quando solicitado. O diretório da skill também inclui o
auxiliar de revisão de PRs do GitHub; instale o diretório inteiro, e não apenas o SKILL.md.

## Instalação {#install}

### Opção 1: `npx skills add` (recomendada) {#option-1-npx-skills-add-recommended}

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

### Opção 2: cópia manual (para todo o sistema) {#option-2-manual-copy-system-wide}

Se preferir instalar a skill globalmente em vez de por projeto, copie
a pasta para o seu diretório de skills:

```bash
mkdir -p ~/.claude/skills
cp -R /path/to/open-code-review/skills/open-code-review ~/.claude/skills/
```

Assim a skill fica disponível para todos os projetos da máquina.

### Google Antigravity {#google-antigravity}

As duas skills exigem o Git 2.41 ou mais recente e a CLI `ocr`.

```bash
agy plugin install https://github.com/alibaba/open-code-review
```

Para instalar a partir de um checkout local, execute `bash .antigravity-plugin/install-local.sh` na raiz do repositório do OCR (no Windows, pelo Git Bash). O script extrai os arquivos do plugin de `HEAD` e os instala.

Execute `agy plugin list --json` para conferir se as duas skills estão instaladas. Inicie o `agy` no projeto que você quer revisar. Se os comandos não aparecerem em uma sessão da CLI já aberta, execute `/skills reload`.

- `/open-code-review` executa a revisão com o modelo configurado no OCR.
- `/open-code-review-delegate` usa o modelo da sessão do Antigravity para revisar as alterações e relatar os apontamentos. No [modo de delegação](https://open-codereview.ai/docs/delegate), a CLI `ocr` local seleciona os arquivos e fornece as regras de revisão.

## O que a skill faz {#what-the-skill-does}

O SKILL.md é um prompt: quando o agente que chama o carrega, o próprio agente
executa os passos. De ponta a ponta, um único pedido `/open-code-review`
(ou equivalente) se desenrola assim:

1. **Extrai o contexto de negócio.** Inspeciona o alvo da revisão (commits,
   branch, cópia de trabalho) e sintetiza uma string curta de `--background`.
2. **Executa a revisão solicitada.** Em uma nova revisão local, a skill executa por padrão
   `ocr review --audience agent --analysis --format json --background "…"`.
   No workspace não é preciso indicar revisões Git: Review e Analysis usam o mesmo snapshot, capturado no início. Para um commit ou intervalo, a skill acrescenta `--commit` ou `--from`/`--to`. Se o usuário pedir outro formato de saída, a skill usa o formato solicitado. Normalmente não verifica antes a instalação nem a conectividade.
   Omite `--analysis` na prévia, na retomada, na saída SARIF ou quando o usuário pede para pular a análise. Investiga uma falha antes de tentar de novo.
   Para o número ou a URL de um PR do GitHub, usa o auxiliar instalado
   `python3 "$SKILL_DIR/scripts/review_pr.py" <id-or-url>`. Um número
   seleciona o repositório `gh` padrão do checkout, que pode ser o upstream
   de um fork. Informa a URL do PR, as revisões, se estão atualizadas e o caminho dos artefatos.
3. **Verifica e relata.** Confere cada apontamento, inclusive os de baixa severidade,
   com o código revisado. Relata os grupos **Reproduced** e **Uncertain**,
   preservando a severidade e a ordem do OCR dentro de cada grupo. Omite um apontamento
   só quando há evidência específica contra ele; a incerteza sozinha não é
   motivo para descartá-lo. Mantém o resultado bruto inalterado e relata a cobertura
   da revisão e as lacunas. Em execuções combinadas, mostra o Markdown da análise
   separadamente e distingue o status de execução dela da avaliação do modelo
   sobre a completude.
4. **Corrige quando pedido.** Aplica correções seguras e verificadas só quando o usuário pede
   edições, com foco nos apontamentos critical, high e medium. Pedidos apenas de revisão
   não autorizam alterações no código. No modo de PR, mantém o snapshot
   até que o usuário concorde explicitamente com a limpeza; os relatórios continuam disponíveis.

O prompt completo, incluindo os requisitos de verificação, o relatório, as restrições do modo de PR
e os cuidados, fica em
[`skills/open-code-review/SKILL.md`](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md).
Edite a sua cópia local se quiser deixar algo acima mais rigoroso (por exemplo,
mudar o padrão para sempre perguntar antes de corrigir).

## Anthropic Agent SDK {#anthropic-agent-sdk}

Aponte a inicialização do SDK para o caminho da skill instalada:

```python
from anthropic_agent_sdk import Agent

agent = Agent(
    skill_paths=["/path/to/open-code-review/skills/open-code-review"],
)

agent.run("Review my staged changes — focus on race conditions.")
```

O SDK carrega o prompt do SKILL.md e o agente executa o fluxo
descrito em [O que a skill faz](#what-the-skill-does), incluindo
investigar invocações que falharam e pedir ao usuário que configure
credenciais localmente quando necessário.

## Outros frameworks de agentes {#other-agent-frameworks}

Qualquer framework que permita "registrar uma skill externa" consegue ler o
SKILL.md: é só markdown com frontmatter. Se o seu framework
espera um esquema diferente, o corpo em markdown ainda serve como
template de prompt.

## Veja também {#see-also}

- [Comando (plugin do Claude Code)](../claude-code/): a
  versão em slash command da mesma skill.
