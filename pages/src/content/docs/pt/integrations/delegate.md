---
title: Modo de delegação
---

O agente revisa com seu próprio modelo. O OCR seleciona arquivos e fornece regras, sem precisar de modelo configurado.

Para usar a assinatura do agente, peça `open-code-review-delegate`. Limites e custos do agente continuam valendo.

## Pré-requisitos {#prerequisites}

A CLI `ocr` precisa estar instalada:

```bash
which ocr || npm install -g @alibaba-group/open-code-review
```

## Instale a skill / o comando {#install-the-skill-command}

### Qualquer agente: skill {#any-agent-skill}

```bash
npx skills add alibaba/open-code-review --skill open-code-review-delegate
```

Ou copie o manifesto manualmente:

```bash
cp -R /path/to/open-code-review/skills/open-code-review-delegate ~/.claude/skills/
```

## Inicie uma revisão {#usage}

```text
Use open-code-review-delegate para revisar minhas alterações locais.
```

### Claude Code: comando {#claude-code-command}

```bash
mkdir -p .claude/commands
curl -o .claude/commands/delegate-review.md \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/plugins/open-code-review/claude-code/commands/delegate-review.md
```

```text
/delegate-review
```

## Fluxo {#workflow}

O agente seleciona os arquivos com `ocr delegate preview`, obtém as regras com `ocr delegate rule` e lê os diffs com Git. O relatório lista os achados e os arquivos ignorados.

<details>
<summary>ocr delegate preview / ocr delegate rule</summary>

### Passo 1: prévia, para definir o que revisar {#step-1-preview-determine-what-to-review}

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
git --no-pager diff --no-ext-diff --no-textconv --no-color <merge_base>..<to> -- "<path>"
```

**Modo commit**:
```bash
git --no-pager show --no-ext-diff --no-textconv --no-color <commit> -- "<path>"
```

**Modo workspace**:
```bash
git --no-pager diff --no-ext-diff --no-textconv --no-color HEAD -- "<path>"        # tracked files
cat "<path>"                     # new untracked files
```

Para ler o contexto:

```bash
git --no-pager log --no-color --oneline -- "<path>"
git --no-pager blame --no-textconv -- "<path>"
git --no-pager show --no-ext-diff --no-textconv --no-color "<ref>:<path>"
```

Para diffs grandes, acrescente `--output="<absolute-diff-file>"` ao comando do modo selecionado. Escolha um caminho absoluto único fora do repositório e crie o diretório pai. Use o mesmo caminho nas chamadas da ferramenta de leitura de arquivos:

```bash
git --no-pager diff --no-ext-diff --no-textconv --no-color --output="<absolute-diff-file>" <merge_base>..<to> -- "<path>"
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

</details>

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
| `-f, --format <format>` | Formato de saída: `text` (padrão) ou `json`. Use `json` em scripts. |
| `--max-git-procs <n>` | Máximo de processos Git em paralelo (padrão: 16). |

[Agentes de código](../integrations/coding-agents/) · [FAQ](../faq/)
