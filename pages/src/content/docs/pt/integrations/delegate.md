---
title: Modo de delegação
sidebar:
  order: 5
---

O OCR cuida da engenharia determinística (seleção de arquivos, resolução de regras),
enquanto o agente hospedeiro faz a revisão de código em si usando o próprio
LLM. Nenhum endpoint de LLM é necessário do lado do OCR.

## Quando usar o modo de delegação {#when-to-use-delegation-mode}

O modo de delegação foi pensado para agentes de código com IA baseados em assinatura,
como Claude Code, Codex, Cursor, Open Code, Qoder etc., em que você
já tem uma assinatura de LLM incluída no agente hospedeiro. Em vez
de configurar um endpoint de modelo separado para o OCR, você reaproveita a cota
da assinatura que o agente hospedeiro já tem para fazer a revisão.

Use o modo de delegação quando:

1. O seu agente de código com IA roda em um plano de assinatura e você quer
   reaproveitar essa cota para revisar código, sem chave de API ou configuração
   de modelo extra.
2. Você quer o OCR apenas pela estrutura de engenharia (filtragem de arquivos,
   resolução de regras, lógica de exclusão), enquanto o agente hospedeiro cuida de todo
   o raciocínio do LLM.
3. Você está construindo um pipeline de agente próprio que precisa de entradas estruturadas
   (lista de arquivos + regras) para a sua etapa de revisão.

## Pré-requisitos {#prerequisites}

A CLI `ocr` precisa estar instalada:

```bash
which ocr || npm install -g @alibaba-group/open-code-review
```

Nenhuma configuração de LLM (`ocr config set …` ou variáveis de ambiente) é
necessária: o modo de delegação nunca chama um LLM do lado do OCR.

## Instale a skill / o comando {#install-the-skill-command}

### Claude Code: comando {#claude-code-command}

```bash
mkdir -p .claude/commands
curl -o .claude/commands/delegate-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/delegate-review.md
```

### Qualquer agente: skill {#any-agent-skill}

```bash
npx skills add alibaba/open-code-review --skill open-code-review-delegate
```

Ou copie o manifesto manualmente:

```bash
cp -R /path/to/open-code-review/skills/open-code-review-delegate ~/.claude/skills/
```

## Fluxo {#workflow}

### Passo 1: prévia, para definir o que revisar {#step-1-preview-determine-what-to-review}

```bash
ocr delegate preview [--from <ref> [--to <ref>]] [--commit <hash>] [--exclude <patterns>]
```

Saída:

- **mode**: workspace / range / commit
- **metadados das refs**: from, to, commit, merge\_base
- **Lista de arquivos revisáveis**: caminhos, status, inserções/remoções
- **Arquivos excluídos**: com o motivo da exclusão

Chamadas comuns:

| Cenário | Comando |
|----------|---------|
| Alterações do workspace | `ocr delegate preview` |
| Comparação entre branches | `ocr delegate preview --from main --to feature` |
| Branch atual em relação à main | `ocr delegate preview --from main` |
| Commit único | `ocr delegate preview -c abc123` |

### Passo 2: obtenha as regras dos arquivos {#step-2-get-rules-for-files}

```bash
ocr delegate rule [--from <ref> [--to <ref>]] [--commit <hash>] <path1> <path2> ...
```

Passe os caminhos revisáveis do Passo 1. A saída é agrupada pelo conteúdo
da regra: arquivos que compartilham a mesma regra aparecem em um único grupo, evitando
repetição.

### Passo 3: obtenha os diffs {#step-3-get-diffs}

Escolha o comando de diff usando o modo e as refs do Passo 1. Use `git --no-pager` em todas as chamadas ao Git durante a revisão.

Os comandos de diff desativam programas de diff externos, conversão de texto e cores para produzir patches simples.

**Modo range** (com merge\_base):
```bash
git --no-pager --literal-pathspecs diff --no-ext-diff --no-textconv --no-color --find-renames --end-of-options <merge_base>..<to> -- "<path>"
```

**Modo commit**:
```bash
git --no-pager --literal-pathspecs show --no-ext-diff --no-textconv --no-color --find-renames --diff-merges=first-parent --end-of-options <commit> -- "<path>"
```

**Modo workspace**:
```bash
git --no-pager --literal-pathspecs diff --no-ext-diff --no-textconv --no-color --find-renames --end-of-options <base> -- "<path>"        # tracked files
git --no-pager --literal-pathspecs ls-files -z --others --exclude-standard -- "<path>"
cat -- "<path>"                     # new untracked files
```

Use `HEAD` como `<base>` ou o hash retornado por `git --no-pager hash-object -t tree --stdin` com entrada vazia em um branch sem commits. Use a lista de arquivos não rastreados para distingui-los de arquivos novos já adicionados ao índice.

Para ler o contexto:

```bash
git --no-pager --literal-pathspecs log --no-color --oneline -- "<path>"
git --no-pager --literal-pathspecs blame --no-textconv -- "<path>"
git --no-pager show --no-ext-diff --no-textconv --no-color --end-of-options "<ref>:<path>"
```

Para diffs grandes, acrescente `--output="<absolute-diff-file>"` ao comando do modo selecionado. Escolha um caminho absoluto único fora do repositório e crie o diretório pai. Use o mesmo caminho nas chamadas da ferramenta de leitura de arquivos:

```bash
git --no-pager --literal-pathspecs diff --no-ext-diff --no-textconv --no-color --find-renames --output="<absolute-diff-file>" --end-of-options <merge_base>..<to> -- "<path>"
```

Depois que o Git sair com código 0, leia e revise o arquivo inteiro em partes e, em seguida, remova-o. Se o Git falhar ou esgotar o tempo, tente de novo ou registre `skipped` com o erro. Se a saída vier vazia sem motivo, compare com uma prévia nova.

### Passo 4: revise cada arquivo {#step-4-review-each-file}

Para cada arquivo revisável:

1. Obtenha o diff dele (Passo 3)
2. Consulte o grupo de regras correspondente (Passo 2) como checklist da revisão
3. Faça uma revisão completa, explorando o contexto quando necessário

Registre cada `(path, status)` da prévia como `reviewed` ou `skipped`. Dê um motivo para cada entrada ignorada e informe `total_files`, `reviewed_files`, `skipped_files` e `coverage_rate`.

### Passo 5: relate {#step-5-report}

Classifique cada apontamento por severidade:

- **Critical/High**: bugs, problemas de segurança, riscos de perda de dados. Sempre relate.
- **Medium**: preocupações de desempenho, lacunas no tratamento de erros. Relate com contexto.
- **Low**: detalhes de estilo, sugestões menores. Descarte em silêncio, a menos que tenham valor claro.

## Referência dos subcomandos {#sub-commands-reference}

| Comando | Finalidade |
|---------|---------|
| `ocr delegate preview` | Lista os arquivos revisáveis + metadados de modo/refs |
| `ocr delegate rule <path...>` | Resolve as regras de revisão agrupadas por conteúdo |

## Flags em comum {#shared-flags}

Os dois subcomandos aceitam `--from main` como atalho para `--from main --to HEAD`. A revisão de intervalo compara `merge-base(from, to)..to` e exclui as alterações staged, unstaged e não rastreadas; omita as flags de intervalo/commit para o modo workspace. Passe as mesmas flags de intervalo ou commit para `preview` e `rule`, para que usem o mesmo alvo. As flags de intervalo e de commit são mutuamente exclusivas.

| Flag | Descrição |
|------|-------------|
| `--from <ref>` | Ref de origem no modo range |
| `--to <ref>` | Ref de destino no modo range; o padrão é `HEAD` quando `--from` é informado |
| `-c, --commit <hash>` | Modo commit único |
| `--repo <path>` | Raiz do repositório (padrão: diretório atual) |
| `--rule <path>` | Caminho de um rule.json personalizado |
| `--exclude <patterns>` | Padrões de exclusão separados por vírgula |
| `-b, --background <text>` | Contexto de negócio |
| `-B, --background-file <path>` | Contexto de negócio a partir de um arquivo Markdown (tem prioridade sobre `-b`) |

## Comparação com os outros modos de integração {#comparison-with-other-integration-modes}

| Modo | Quem chama o LLM? | Caso de uso |
|------|-------------------|----------|
| [Agent Skill](../agent-skill/) | OCR | O agente invoca `ocr review`; o OCR conduz a revisão completa |
| [Comando (Claude Code)](../claude-code/) | OCR | Slash command no Claude Code; o OCR conduz a revisão |
| **Modo de delegação** | Agente hospedeiro | O OCR fornece a estrutura; o agente conduz a revisão |

## Veja também {#see-also}

- [Agent Skill](../agent-skill/): o OCR conduz a revisão completa em nome do agente.
- [Comando (Claude Code)](../claude-code/): versão em slash command com correção automática.
