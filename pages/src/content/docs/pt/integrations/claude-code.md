---
title: Claude Code
---

Instale o comando incluído no repositório para que o OCR rode de ponta a ponta dentro do
[Claude Code](https://docs.anthropic.com/en/docs/claude-code): ele revisa
o diff, classifica os apontamentos e aplica automaticamente as correções
dos que valem a pena adotar.

## Instalação {#install}

Execute estes dois comandos **dentro do Claude Code**:

```bash
/plugin marketplace add alibaba/open-code-review
/plugin install open-code-review@open-code-review
```

Isso registra o slash command `/open-code-review:review` e permite
atualizá-lo pelo `/plugin`.

## Inicie uma revisão {#usage}

`/open-code-review:review` → [Configuração do modelo](../configuration/)

`/open-code-review:delegate-review` → [Modo de delegação](../integrations/delegate/)

```
/open-code-review:review
/open-code-review:review review this PR against main
/open-code-review:review focus on race conditions in commit abc123
```

<details>
<summary>O que o comando faz</summary>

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

</details>

<details>
<summary>copiar o arquivo do comando diretamente</summary>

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

</details>

[FAQ](../faq/)
