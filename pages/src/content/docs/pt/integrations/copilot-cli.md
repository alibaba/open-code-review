---
title: GitHub Copilot CLI
---

Execute o OCR de ponta a ponta dentro do
[GitHub Copilot CLI](https://docs.github.com/en/copilot/concepts/agents/about-copilot-cli)
por meio da mesma [Agent Skill](../agent-skill/) portável usada por outros
agentes de código: revise o diff, classifique os apontamentos e corrija os que
valem a pena adotar. A integração é uma skill de copiar e usar: não instala
hooks, não adiciona instruções obrigatórias e não muda nenhum comportamento
do repositório.

## Instalação {#install}

Instale o plugin (recomendado):

```bash
copilot plugin install alibaba/open-code-review:plugins/open-code-review
```

Isso instala as skills `open-code-review` e `open-code-review-delegate`.
Para remover, use `copilot plugin uninstall open-code-review`.

Hoje o instalador do Copilot CLI avisa que instalações diretas de plugin
(repositório/caminho/URL) estão obsoletas em favor das instalações pelo marketplace; uma entrada
no marketplace pode tornar `plugin@open-code-review` a forma recomendada no futuro.

## Uso {#use}

Mencione a skill explicitamente com `/open-code-review`, ou apenas descreva
a tarefa: o Copilot escolhe a skill pela descrição dela:

```
/open-code-review
/open-code-review 42
/open-code-review focus on race conditions in commit abc123
```

| Você diz | O que a skill executa |
| --- | --- |
| "revise minhas alterações" | `ocr review --audience agent --analysis --format json` (staged, unstaged, não rastreados) |
| `42` | `python3 "$SKILL_DIR/scripts/review_pr.py" 42` |
| "revise o commit abc123" | `ocr review --audience agent --commit abc123 --analysis --format json` |

A skill aciona o `ocr` com o modelo configurado nele e relata os
apontamentos agrupados por severidade. Se preferir não configurar um
LLM separado para o `ocr`, experimente o [Modo de delegação](../delegate/): o agente
hospedeiro (Copilot) fornece o modelo e o `ocr` só seleciona os arquivos e
resolve as regras.

Para usar a assinatura do agente, peça `open-code-review-delegate`. Limites e custos do agente continuam valendo.

```text
Use open-code-review-delegate para revisar minhas alterações locais.
```

<details>
<summary>Alternativa manual: copiar a skill</summary>

Copie a skill para um diretório que o Copilot CLI encontre. **No projeto**
(faça commit para que o time compartilhe):

```bash
mkdir -p .github/skills
curl -fsSL https://github.com/alibaba/open-code-review/archive/refs/heads/main.tar.gz |
  tar -xz -C .github/skills --strip-components=2 open-code-review-main/skills/open-code-review
```

**No usuário** (disponível em todos os projetos da máquina):

```bash
mkdir -p ~/.copilot/skills
curl -fsSL https://github.com/alibaba/open-code-review/archive/refs/heads/main.tar.gz |
  tar -xz -C ~/.copilot/skills --strip-components=2 open-code-review-main/skills/open-code-review
```

O Copilot CLI também encontra `.agents/skills/` e `.claude/skills/` no
projeto; as skills do projeto têm prioridade sobre as pessoais com o mesmo nome.
Confira o que está carregado com `/skills list` dentro de uma sessão (ou
`copilot skill list` fora dela). Skills copiadas manualmente passam a valer
depois de `/skills reload` ou em uma nova sessão; plugins instalados são atualizados
reinstalando (`copilot plugin install` de novo) ou com `copilot plugin update`.

</details>

## Execuções sem interface (headless) {#headless-runs}

```bash
copilot -p "Review the current branch with /open-code-review and report the findings." \
  --allow-tool='shell(ocr:*)'
```

- `--allow-tool='shell(ocr:*)'` pré-aprova apenas comandos de shell do `ocr`; ele
  não autoriza edições de arquivos. Em sessões não interativas (`-p`), as ações
  que precisariam de aprovação são negadas em vez de pausadas; sessões
  interativas pausam para pedir aprovação. Para que o Copilot aplique correções, rode
  de forma interativa (ou amplie deliberadamente a lista de permissões para ferramentas de edição).
- Skills do projeto (`.github/skills/`) podem ser ignoradas em sessões não interativas
  em pastas não confiáveis; o Copilot CLI v1.0.107+ oferece
  `--trust-folder` para confiar na pasta durante uma única sessão.
- Com o sandbox do Copilot ativado, o `ocr` precisa de acesso de rede ao seu
  endpoint de LLM e de acesso de leitura e escrita a `~/.opencodereview/`
  (onde guarda o estado das sessões).
- `--output-format json` emite os eventos de sessão do Copilot em JSONL; o resultado
  da revisão em si é o JSON do `ocr`, obtido executando explicitamente
  `ocr review --format json --audience agent`.

Para verificações determinísticas no CI, dispense o agente e invoque o `ocr` diretamente;
veja [CI/CD](../cicd/).

## Solução de problemas {#troubleshooting}

- **Skill não aparece na lista**: confirme o caminho (`~/.copilot/skills/` ou
  `<repo>/.github/skills/`) e execute `/skills reload` ou inicie uma nova
  sessão.
- **`ocr: command not found`**: instale com
  `npm i -g @alibaba-group/open-code-review`.
- **A revisão falha com um erro de LLM**: configure um provedor e teste-o
  com `ocr llm test`; veja [Configuração](../configuration/).
- **O Copilot continua pedindo aprovação para o `ocr`**: permita
  `shell(ocr:*)` via `--allow-tool` ou aprove de forma permanente quando
  for perguntado.

[Agentes de código](../integrations/coding-agents/)
