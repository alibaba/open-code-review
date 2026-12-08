---
title: Comando (plugin do Claude Code)
sidebar:
  order: 2
---

Instale o comando incluído no repositório para que o OCR rode de ponta a ponta dentro do
[Claude Code](https://docs.anthropic.com/en/docs/claude-code): ele revisa
o diff, classifica os apontamentos e aplica automaticamente as correções
dos que valem a pena adotar.

## O que vem no repositório {#what-ships-in-the-repo}

O repositório inclui um plugin do Claude Code em
[`plugins/open-code-review/claude-code/`](https://github.com/alibaba/open-code-review/tree/main/plugins/open-code-review/claude-code).
O prompt do comando fica em
[`plugins/open-code-review/claude-code/commands/review.md`](https://github.com/alibaba/open-code-review/blob/main/plugins/open-code-review/claude-code/commands/review.md)
e é a referência oficial do fluxo descrito abaixo.

## Instalação {#install}

### Opção 1: marketplace de plugins (recomendada) {#option-1-plugin-marketplace-recommended}

Execute estes dois comandos **dentro do Claude Code**:

```bash
/plugin marketplace add alibaba/open-code-review
/plugin install open-code-review@open-code-review
```

Isso registra o slash command `/open-code-review:review` e permite
atualizá-lo pelo `/plugin`.

### Opção 2: copiar o arquivo do comando diretamente {#option-2-copy-the-command-file-directly}

Se preferir não usar o marketplace de plugins, coloque o arquivo do comando
diretamente em `.claude/commands/`. Assim ele é registrado como `/open-code-review`
(sem o sufixo `:review`).

**No projeto** (faça commit junto com o repositório para que o time compartilhe):

```bash
mkdir -p .claude/commands
curl -o .claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

**No usuário** (disponível em todos os projetos da máquina):

```bash
mkdir -p ~/.claude/commands
curl -o ~/.claude/commands/open-code-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/review.md
```

### Outros agentes com suporte a comandos {#other-agents-with-command-support}

O arquivo do comando é markdown simples com um único campo de frontmatter;
nada nele é específico do Claude Code. Se o seu agente suporta uma
convenção de **comandos** parecida (prompts em markdown carregados como comandos
invocáveis a partir de um diretório), a receita de cópia acima é o caminho de instalação:
coloque `open-code-review.md` no diretório de onde o seu agente lê os comandos
e invoque-o como o seu agente invoca comandos. O corpo do prompt não depende do agente:
ele só diz ao modelo quais flags do `ocr` escolher e como fazer a triagem da saída.

> **Dica:** se você não quer configurar um LLM por conta própria, experimente o
> [Modo de delegação](../delegate/): ele deixa o agente hospedeiro (Claude Code)
> fornecer o modelo, sem precisar configurar um LLM separado.

## Uso {#use}

No Claude Code, invoque o comando pelo nome. Use `/open-code-review:review`
se instalou pelo marketplace de plugins, ou `/open-code-review` se
copiou o arquivo diretamente:

```
/open-code-review:review
/open-code-review:review review this PR against main
/open-code-review:review focus on race conditions in commit abc123
```

O prompt interpreta o seu pedido e escolhe as flags certas do `ocr review`:
sem argumentos → modo workspace (staged + unstaged + não rastreados); se você menciona
um commit → `--commit`; se menciona um intervalo de branches → `--from` / `--to`.
Você também pode repassar flags do OCR diretamente (por exemplo,
`/open-code-review:review --commit abc123` ou `--from main --to feature`).

## O que o comando faz {#what-the-command-does}

O prompt do comando é curto, com três passos:

1. **Executa a revisão.** Invoca `ocr review --audience agent` com as
   flags deduzidas do seu pedido (mais um `--background` opcional
   quando você descreve o contexto de requisitos). A saída é capturada com
   um tempo limite de 5 minutos.
2. **Filtra e avalia.** Classifica cada comentário como **High** /
   **Medium** / **Low**. Comentários de baixa confiança (prováveis falsos
   positivos, detalhes irrelevantes, falta de contexto) são descartados em silêncio; o
   restante é exibido.
3. **Corrige.** Aplica automaticamente as correções dos itens High/Medium que valem
   a pena adotar. Diferente da [Agent Skill](../agent-skill/), este comando
   **corrige automaticamente por padrão**: é a escolha certa para um fluxo de "revisar
   e limpar", e não para um fluxo de "me mostre um diff".

Se quiser que o comando pergunte antes de mexer no código, ou deixar a
triagem mais rigorosa, edite a sua cópia local do prompt. O Claude Code
relê os comandos a cada invocação, então não é preciso reiniciar.

## Veja também {#see-also}

- [Agent Skill](../agent-skill/): o equivalente em nível de SDK; mesma
  CLI por baixo, com padrões diferentes (pergunta antes de corrigir).
