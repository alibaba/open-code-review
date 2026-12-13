---
title: Referência da CLI
sidebar:
  order: 6
---

A referência completa de todos os subcomandos, flags e comportamentos de saída
do `ocr`.

## Uso geral {#global-usage}

```text
OpenCodeReview - AI-Powered Code Review CLI

Usage:
  ocr [command]

Commands:
  review, r    Start a code review
  rules        Inspect and debug review rules
  memory       Manage versioned repository evidence for review
  config       Manage configuration settings
  llm          LLM utility commands
  viewer       Start the WebUI session viewer
  session, sessions  List and inspect saved review sessions
  version      Show version information

Examples:
  ocr review --from master --to dev        Review diff range
  ocr review --commit abc123               Review a single commit
  ocr review --background "Focus on auth"                                           Review with inline context
  ocr review -B ./docs/requirements.md                                              Review with context file
  ocr config provider                      Interactive provider setup
  ocr config model                         Interactive model selection
  ocr config set llm.model opus-4-6        Set a config value
  ocr llm test                             Test LLM connectivity
  ocr llm providers                        List built-in providers
  ocr session list                         List saved review sessions
  ocr version                              Show version info

Use "ocr review -h" for more information about review.
Use "ocr rules -h" for more information about rules.
Use "ocr config" for more information about config.
Use "ocr llm" for more information about LLM utilities.
Use "ocr session -h" for more information about session inspection.

GitHub: https://github.com/alibaba/open-code-review
```

## Flags globais {#global-flags}

Disponíveis em todos os comandos e aceitas antes ou depois do subcomando
(`ocr --color=never review` e `ocr review --color=never` são equivalentes).

| Flag                            | Padrão  | O que faz                                                                                                                                                                            |
| ------------------------------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `--color <auto\|always\|never>` | `auto`  | Quando emitir cores ANSI. `auto` só colore quando o stdout é um terminal, então um pipe ou redirecionamento gera texto simples. `always` mantém as cores através de um pipe (útil com `\| less -R`). |

A saída em texto é simples sempre que o stdout não é um terminal, então ela pode passar
por um pipe com segurança:

```bash
ocr review --commit HEAD | gh issue comment 123 --body-file -
```

`TERM=dumb` também desativa as cores.

## Resumo dos comandos {#command-summary}

| Comando                                    | Alias                                                | O que faz                                                                     |
| ------------------------------------------ | ---------------------------------------------------- | ----------------------------------------------------------------------------- |
| `ocr review`                               | `ocr r`                                              | Roda uma revisão de código e emite comentários.                               |
| `ocr memory`                               | —                                                    | Extrai regras do repositório, consulta fontes e registra decisões de revisão.  |
| `ocr scan`                                 | `ocr s`                                              | Varre arquivos inteiros sem exigir um diff do Git.                            |
| `ocr rules check <file>`                   | —                                                    | Mostra qual regra se aplica a um caminho de arquivo e de onde ela veio.       |
| `ocr config set <key> <value>`             | —                                                    | Salva um valor de configuração em `~/.opencodereview/config.json`.            |
| `ocr config unset custom_providers.<name>` | —                                                    | Remove um provedor personalizado (limpa `provider`/`model` ativos se ele estava ativo). |
| `ocr config provider`                      | —                                                    | TUI interativa de configuração do provedor.                                   |
| `ocr config model`                         | —                                                    | TUI interativa de seleção do modelo.                                          |
| `ocr llm test`                             | —                                                    | Envia uma pequena requisição de chat para verificar o endpoint configurado.   |
| `ocr llm providers`                        | —                                                    | Lista todos os provedores de LLM embutidos.                                   |
| `ocr session list`                         | `ocr sessions list`, `ocr session ls`                | Lista as sessões de revisão salvas.                                           |
| `ocr session show <id>`                    | `ocr sessions show <id>`                             | Inspeciona uma sessão e os checkpoints por arquivo dela.                      |
| `ocr session comments <id>`                | `ocr sessions comments <id>`                         | Mostra os comentários de revisão registrados em uma sessão.                   |
| `ocr session compare <before> <after>`     | `ocr session diff <before> <after>`                  | Compara os apontamentos de duas sessões: novos, persistentes, resolvidos, não revisados. |
| `ocr session export [id]`                  | —                                                    | Exporta uma sessão como um arquivo HTML autocontido.                          |
| `ocr session rm <id>`                      | `ocr session delete <id>`, `ocr session remove <id>` | Apaga uma sessão de revisão salva.                                            |
| `ocr viewer`                               | —                                                    | Abre a interface web local das sessões de revisão anteriores (`localhost:5483`). |
| `ocr version`                              | —                                                    | Mostra a versão, o commit, a plataforma, a data do build e a URL do GitHub.   |

`ocr` e `ocr -h` mostram o uso geral. Cada subcomando também aceita
`-h` / `--help`.

## `ocr review` {#ocr-review}

O comando principal. Resolve um diff do Git, agrupa os arquivos alterados
semanticamente, despacha um sub-agente por grupo, coleta os comentários
da revisão e os mostra. Os relatórios finais de `review` e `scan` listam os apontamentos
do menos para o mais severo em texto, JSON e SARIF: `low`, `medium`, `high`
e depois `critical`. Apontamentos com severidade ausente ou não reconhecida
vêm antes de `low`. Empates mantêm a ordem de coleta, que pode variar entre
execuções paralelas.

### Sinopse {#synopsis}

```text
ocr review [flags]
ocr r      [flags]   (alias)
```

Se nenhuma flag for passada, o OCR roda no **modo workspace**: revisa todas as
alterações staged + unstaged + não rastreadas do repositório do diretório atual.

### Flags {#flags}

| Flag                               | Curta | Padrão                          | Descrição                                                                                                                                                                                                                                                                                                                                                                                                                                |
| ---------------------------------- | ----- | ------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--repo <path>`                    | —     | diretório atual                 | Raiz do repositório Git.                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `--from <ref>`                     | —     | —                               | Ref de origem a partir da qual o diff começa (por exemplo, `main`).                                                                                                                                                                                                                                                                                                                                                                      |
| `--to <ref>`                       | —     | —                               | Ref de destino onde o diff termina (por exemplo, `feature-branch`). Quando definida, o OCR calcula `merge-base(from, to)..to`. Quando `--from` é definida e `--to` é omitida, o padrão é `HEAD` (só alterações commitadas, como em `git diff <from>...HEAD`).                                                                                                                                                                          |
| `--commit <sha>`                   | `-c`  | —                               | Commit único a revisar (em relação ao pai).                                                                                                                                                                                                                                                                                                                                                                                              |
| `--preview`                        | `-p`  | `false`                         | Roda o pipeline de filtragem, mas pula o LLM. Mostra a lista de arquivos e os motivos de exclusão. Respeita `--format json`; `--format sarif` não é suportado (uma prévia não tem apontamentos concluídos para emitir).                                                                                                                                                                                                                  |
| `--no-filter`                      | —     | `false`                         | Mantém todos os comentários da revisão e pula a chamada de pós-processamento `REVIEW_FILTER_TASK` ao LLM em cada subtarefa. Uma subtarefa revisa um único arquivo ou um grupo de arquivos relacionados.                                                                                                                                                                                                                                  |
| `--resume <session-id>`            | —     | —                               | Retoma uma sessão anterior compatível de revisão de intervalo, de commit ou do workspace.                                                                                                                                                                                                                                                                                                                                                |
| `--format <fmt>`                   | `-f`  | `text`                          | `text` (legível por pessoas), `json` (array de comentários legível por máquina) ou `sarif` (relatório SARIF 2.1.0 para o GitHub Code Scanning).                                                                                                                                                                                                                                                                                          |
| `--output <path>`                  | `-o`  | stdout                          | Grava os resultados da revisão em um arquivo UTF-8 (`-` significa stdout). O arquivo só é criado na primeira gravação, então execuções com falha não mexem em arquivos existentes. O formato texto remove automaticamente os códigos de cor ANSI.                                                                                                                                                                                         |
| `--audience <who>`                 | —     | `human`                         | `human` transmite linhas de progresso (para o stderr quando `--format` é `json`/`sarif`, para que o stdout continue sendo um único documento interpretável); `agent` suprime totalmente o progresso e mostra só o resumo final / JSON.                                                                                                                                                                                                    |
| `--background <text>`              | `-b`  | —                               | Contexto opcional de requisitos / de negócio injetado nos prompts de planejamento + principal.                                                                                                                                                                                                                                                                                                                                           |
| `--background-file <path>`         | `-B`  | —                               | Caminho de um arquivo Markdown usado como background da revisão. Tem prioridade sobre `--background` quando os dois são definidos.                                                                                                                                                                                                                                                                                                       |
| `--exclude <patterns>`             | —     | —                               | Padrões no estilo gitignore, separados por vírgula, a excluir; mesclados com a seção `excludes` do `rule.json`                                                                                                                                                                                                                                                                                                                           |
| `--concurrency <n>`                | —     | `8`                             | Número máximo de subtarefas revisadas em paralelo.                                                                                                                                                                                                                                                                                                                                                                                       |
| `--timeout <minutes>`              | —     | `15`                            | Orçamento por subtarefa, incluindo chamadas ao LLM, ferramentas e esperas entre novas tentativas. `0` desativa o prazo da tarefa, mas não os timeouts de requisição. Timeout de requisição independente: `OCR_LLM_TIMEOUT` ou `timeout_sec` do provedor, em segundos (padrão `300`). Multiplicado linearmente pelo número de rodadas de revisão do esforço (por exemplo, 15/30/45 min para low/medium/high).                            |
| `--effort <level>`                 | —     | `medium`                        | Preset de esforço da revisão: `low` (1 rodada de revisão), `medium` (2 rodadas), `high` (3 rodadas). Mais rodadas melhoram a cobertura a um custo proporcionalmente maior. Substitui a configuração `effort` salva nesta execução.                                                                                                                                                                                                      |
| `--rule <path>`                    | —     | —                               | Caminho de um arquivo JSON de regras de revisão personalizado. Substitui o `rule.json` do projeto e o global.                                                                                                                                                                                                                                                                                                                            |
| `--max-tools <n>`                  | —     | padrão do template              | Máximo de rodadas de chamadas de ferramentas por subtarefa. `0` usa o padrão do template (`100`); valores de 1 a 49 são elevados para `50`. Um valor positivo resolvido define o limite exatamente.                                                                                                                                                                                                                                     |
| `--max-tokens <n>`                 | —     | padrão da config. ou do template | Teto de tokens do prompt (entrada) por subtarefa, tanto na Review quanto na Analysis; o padrão do template é `200000`. Substitui a configuração `max_tokens` salva nesta execução. Não muda o limite de saída; veja `MAX_COMPLETION_TOKENS`.                                                                                                                                                                                            |
| `--analysis`                       | —     | desligado                       | Analisa as mudanças de comportamento e seu impacto junto com uma nova revisão do workspace, de um commit ou de um intervalo. Quando a análise é solicitada no workspace, Review e Analysis usam o mesmo snapshot inicial, sem incluir edições posteriores. Aceita apenas `text` e `json`; não é compatível com SARIF, `--preview` nem `--resume`. A Analysis tem 300 rodadas de investigação, independentes de `--max-tools`, mais no máximo uma rodada apenas de envio se o orçamento se esgotar. Uma análise que falha ou é pulada não muda o status de saída da Review. |
| `--analysis-max-tokens-budget <n>` | —     | `0` (ilimitado)                 | Define um limite flexível do total de tokens de entrada e saída apenas para a Analysis. Uma requisição adicional ao modelo pode rodar em paralelo com a Review. Inspecione `analysis_meta.usage` e `analysis_meta.execution_status` no JSON.                                                                                                                                                                                             |
| `--max-tokens-budget <n>`          | —     | `0` (ilimitado)                 | Limita o uso total de tokens de entrada + saída da revisão. É verificado antes de cada rodada do LLM: uma subtarefa que já passou do orçamento ganha uma última rodada para enviar os apontamentos e é informada como `failed(budget)`, nenhuma subtarefa nova é despachada e a CLI emite os resultados disponíveis.                                                                                                                    |
| `--provider <name>`                | —     | —                               | Seleciona um provedor configurado para esta execução. São aceitos nomes de `providers` e de `custom_providers`.                                                                                                                                                                                                                                                                                                                           |
| `--model <name>`                   | —     | —                               | Substitui o modelo de LLM resolvido nesta execução (por exemplo, `claude-opus-5-5`).                                                                                                                                                                                                                                                                                                                                                     |
| `--max-git-procs <n>`              | —     | `16`                            | Número máximo de subprocessos Git concorrentes, somando Review e Analysis.                                                                                                                                                                                                                                                                                                                                                                |

> As flags de modo são mutuamente exclusivas: passe `--from`/`--to`, ou
> `--commit`, ou nenhuma delas (modo workspace). Misturá-las é um erro fatal.
> O snapshot inclui os arquivos rastreados e os não rastreados que o Git não ignora, sem alterar o índice, as referências ou o banco de objetos do repositório. Ferramentas MCP externas não são iniciadas porque suas leituras não podem ser limitadas ao snapshot. Se a captura falhar em uma nova revisão, a Review lê o workspace atual e a Analysis informa o motivo.
> `--resume` funciona com revisões de intervalo, de commit e do workspace e não pode ser
> combinada com `--preview`.

Use `--memory-db <caminho>` para consultar o banco de conhecimento e `--memory-sync` para atualizá-lo a partir da base antes da revisão. Adicione `--review-id <id>` para aplicar decisões específicas deste PR, MR ou revisão local. Veja [memória de revisão](#ocr-memory).

### Seleção do LLM por execução {#per-run-llm-selection}

Tanto `review` quanto `scan` aceitam `--provider` e `--model`. As substituições
valem só para a invocação atual e não alteram a configuração salva:

```bash
ocr review --provider anthropic --model claude-opus-5-5 --format json
ocr scan --provider openai-responses --model gpt-6.2-sol --format json
```

Um `--provider` explícito seleciona uma entrada salva em `providers` ou
`custom_providers` antes da resolução normal da origem. Sem `--provider`, o OCR
mantém a ordem de origem legada: configuração salva, configuração completa de ambiente
`OCR_LLM_*`, configuração completa de ambiente do Claude Code e, por fim,
arquivos rc do shell. `--model` substitui o modelo dentro da origem que vencer; ele
não muda essa ordem. Estratégias incompletas são puladas sem
serem misturadas. As credenciais de um provedor embutido selecionado ainda podem vir da
variável de ambiente suportada por ele.

Para provedores embutidos, `--model` aceita IDs fora dos modelos sugeridos em
`ocr config model`. Se o ID não estiver nem na lista embutida nem em
`providers.<name>.models`, o OCR emite um aviso no stderr e deixa a validação para o
provedor. Os provedores personalizados mantêm as regras atuais de validação do `--model`.

### Modos {#modes}

#### Modo workspace (padrão) {#workspace-mode-default}

```bash
ocr review
```

O OCR monta as alterações da working tree a partir de dois comandos git:

- alterações rastreadas via `git diff HEAD` (staged + unstaged juntas em relação a
  `HEAD`; se vier vazio, o OCR recorre a `git diff --staged`)
- arquivos não rastreados via `git ls-files --others --exclude-standard`, lidos
  do disco e tratados como adições de arquivo inteiro

Normalmente é isso que você quer antes de um commit. Faça stage seletivo se quiser um
escopo mais restrito.

#### Modo range {#range-mode}

```bash
ocr review --from main --to feature-branch
```

O OCR calcula `merge-base(main, feature-branch)..feature-branch`, para que você só
veja o diff _introduzido pela_ feature branch, e não alterações sem relação
que entraram na `main` desde a criação da branch.

#### Modo commit {#commit-mode}

```bash
ocr review --commit abc123
ocr review -c abc123
```

Revisa o diff produzido por `git show abc123` (ou seja, as alterações que
aquele único commit introduziu).

As revisões de commit e de intervalo omitem os caminhos alterados que correspondem ao `.gitignore` da raiz
no commit de destino (`--commit` ou o `--to` resolvido), e não na working tree.
A Analysis usa a mesma regra para a lista de alterações dela. Um arquivo ignorado ainda pode ser
lido como contexto; use `--exclude` para impedir que a Analysis o leia.

Em um clone parcial, a Analysis lê primeiro os objetos locais. Se faltar um blob necessário,
o Git o busca no remote promisor configurado, sujeito às restrições de
busca sob demanda e de transporte do Git. Isso também vale quando a Analysis lê
arquivos inalterados para obter contexto. A Analysis desativa os prompts de credencial do próprio Git.
Se você usa um comando SSH personalizado ou um credential helper, configure-o para rodar
sem pedir interação. A Analysis não faz checkout de arquivos nem busca o histórico completo.
Nenhuma opção adicional do OCR é necessária.

Com `--analysis`, um único ID de sessão abre um único relatório com as abas Review e Analysis
no `ocr viewer`. A aba Analysis mostra o status de execução da investigação,
os arquivos alterados no escopo (não os arquivos lidos), a avaliação do modelo e as evidências citadas.
Selecione uma referência numerada no texto para ler a evidência dela, ou expanda
**Evidence** para navegar pelas observações citadas e não citadas.
Expanda **Conversations** para inspecionar cada requisição registrada da Analysis, a resposta
do modelo e as chamadas de ferramentas com os resultados. Esse rastro fica fora das exportações em HTML.
O Markdown, os metadados do resultado, as evidências e o rastro de execução dela ficam em
`~/.opencodereview/sessions/<encoded-repo>/<session-id>/analysis/`. As evidências e os
logs podem conter trechos do código-fonte. Uma execução inacabada pode não ter status final.

A versão do build do OCR é `ocr_version` em `analysis/result.json` e
`manifest.execution.ocr_version` no JSON combinado da revisão. Para `--background`,
`content_hash` é o hash SHA-256 do texto completo.

Com `OCR_RAW_LOGGING=1`, as tentativas HTTP da Review e da Analysis compartilham uma única
[captura bruta](../telemetry/) em `raw/<encoded-repo>/<session-id>.jsonl`, dentro do
diretório de armazenamento do OCR, separada do rastro de execução da Analysis.

### Retomando revisões interrompidas {#resuming-interrupted-reviews}

Toda execução do `ocr review` grava um log de sessão local em
`~/.opencodereview/sessions/`. A saída em texto de uma execução bem-sucedida fica concentrada nos resultados
da revisão e não mostra o ID da sessão; use `ocr session list/show` para encontrar
sessões salvas, ou `--format json` para incluir `session_id` na saída
legível por máquina. Se uma revisão for interrompida, liste as sessões salvas e retome a partir de uma que
corresponda ao mesmo alvo de revisão:

```bash
ocr session list
ocr session show <session-id>
ocr session comments <session-id>
ocr review --from main --to feature-branch --resume <session-id>
ocr review --commit abc123 --resume <session-id>
ocr review --resume <session-id>   # workspace (no mode flags)
```

A retomada é rigorosa de propósito. Os checkpoints só são reaproveitados quando a execução retomada
revisaria a mesma coisa que a original:

- uma revisão do workspace só é retomada quando a worktree revisada não mudou:
  o commit base e as alterações não commitadas precisam coincidir. Se o manifesto da sessão original registra `input.workspace_snapshot`, `--resume` sozinho captura um novo snapshot, valida os patches selecionados e usa esse snapshot apenas para a Review. Não executa a Analysis novamente nem recorre à leitura do workspace em tempo real.
  As demais sessões do workspace continuam lendo os arquivos em tempo real durante a retomada. Nesses casos a identidade é calculada a partir do diff selecionado e interpretado, e não
  de um snapshot byte a byte da worktree: adicionar ou remover a quebra de linha final de um arquivo
  não rastreado, ou uma mudança apenas de final de linha LF/CRLF, resulta no
  mesmo diff normalizado e ainda permite retomar; uma edição substancial de conteúdo muda o diff e
  é rejeitada
- o modo de revisão precisa coincidir: uma sessão de intervalo não pode ser retomada como uma de commit
- a entrada resolvida precisa coincidir. A _grafia_ das refs não é comparada (`abc1234`
  e `abc1234def` indicam o mesmo commit), mas se as mesmas refs agora resolvem para um
  diff diferente, ou se as regras ou os filtros mudaram o conjunto de arquivos selecionado, a
  retomada inteira é rejeitada em vez de reaproveitada parcialmente
- uma troca de provedor ou de modelo precisa ser pedida explicitamente com `--provider` /
  `--model`. Uma troca que chegou pela configuração ou pelo ambiente é rejeitada
- a execução original precisa ter um manifesto de execução, que é contra o que a entrada dela é
  verificada. Depois que o despacho dos arquivos começa, Ctrl-C cancela a revisão de forma graciosa e
  registra um manifesto, para que os checkpoints concluídos continuem retomáveis. Um processo encerrado à força
  antes do desligamento gracioso e sessões mais antigas que os manifestos de execução não têm um
- só são reaproveitados os arquivos que o manifesto da execução original concluiu. Um checkpoint que o manifesto
  não registra, ou que não pode ser lido, faz aquele arquivo perder o
  checkpoint e nada mais: ele simplesmente é revisado de novo
- `--preview` e `--resume` não podem ser usadas juntas

Uma retomada rejeitada não grava nada: nenhuma sessão, nenhum manifesto, nenhuma chamada ao LLM.

### Saída {#output}

#### Texto (padrão, `--audience human`) {#text-default-audience-human}

As linhas de progresso são transmitidas enquanto a revisão roda, seguidas de um bloco por
comentário (um cabeçalho discreto com uma linha Unicode e `path:start-end`, o texto do
comentário quebrado em 100 colunas e, quando houver, um diff inline colorido
da substituição sugerida). Um resumo da execução aparece no stdout no final:

```
[ocr] 17 file(s) changed, reviewing 9 in /path/to/repo
[ocr] Skipping image.png — filtered by path/extension rules
[ocr]   ▶ file_read "src/foo.go"
[ocr]   ✔ file_read (12ms)
[ocr] Plan completed for src/foo.go
…

─── src/foo.go:42-47 ───
Concurrent map access without a lock — wrap with sync.RWMutex.

- m[k] = v
+ mu.Lock(); defer mu.Unlock(); m[k] = v

…
[ocr] Summary: 9 file(s) reviewed, 14 comment(s), ~21344 token(s) used (input: ~18012, output: ~3332), 1m12s elapsed
```

#### Texto (agente, `--audience agent`) {#text-agent-audience-agent}

Os comentários saem iguais, mas as linhas de progresso são suprimidas por um
gravador interno de stdout silenciável ([`internal/stdout`](https://github.com/alibaba/open-code-review/blob/main/internal/stdout/stdout.go)).
Use isto no CI / ao redirecionar a saída para outro agente.

#### JSON {#json}

```bash
ocr review --format json --audience agent
```

O documento é sempre gravado sozinho no stdout. Com o padrão
`--audience human`, as linhas de progresso `[ocr]` são transmitidas para o **stderr** enquanto a revisão
roda, então você pode acompanhar uma execução longa e ainda assim mandar o stdout direto para um parser:

```bash
ocr review --format json > result.json   # progress still visible on the terminal
ocr review --format json | jq .summary   # stdout is a single JSON document
```

Passe `--audience agent` para eliminar totalmente as linhas de progresso, ou `2>/dev/null`
para descartá-las no shell.

```json
{
  "status": "success",
  "llm": {
    "provider": "anthropic",
    "model": "claude-opus-5-5"
  },
  "summary": {
    "files_reviewed": 9,
    "comments": 1,
    "total_tokens": 21344,
    "input_tokens": 18012,
    "output_tokens": 3332,
    "elapsed": "1m12s"
  },
  "comments": [
    {
      "path": "src/foo.go",
      "content": "Concurrent map access without a lock — wrap with sync.RWMutex.",
      "start_line": 42,
      "end_line": 47,
      "existing_code": "m[k] = v",
      "suggestion_code": "mu.Lock(); defer mu.Unlock(); m[k] = v",
      "thinking": "Looking at line 42, the map …"
    }
  ]
}
```

Campos de nível superior:

| Campo        | Observações                                                                                                                                                                                                                                     |
| ------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `status`     | Quando a saída inclui um campo `manifest`, é o estado final dele: `complete`, `partial`, `failed` ou `skipped`. Caso contrário: `success`, `completed_with_warnings` ou `completed_with_errors`. `skipped` também cobre o caso sem arquivos suportados. |
| `llm`        | Identidade do LLM resolvido. O `model` normalizado está sempre presente; `provider` só aparece para um provedor configurado com nome.                                                                                                           |
| `message`    | Opcional. Resumo legível por pessoas, por exemplo `"No comments generated. Looks good to me."`.                                                                                                                                                 |
| `summary`    | Opcional. Agregados da execução: `files_reviewed`, `comments`, `total_tokens`, `input_tokens`, `output_tokens`, `cache_read_tokens` (omitempty), `cache_write_tokens` (omitempty), `elapsed`. Omitido em execuções `skipped`.                   |
| `comments`   | Sempre presente, possivelmente vazio. Os campos de cada comentário são os do exemplo acima.                                                                                                                                                     |
| `warnings`   | Opcional. Presente quando um ou mais sub-agentes falharam; cada entrada descreve o arquivo afetado e o erro.                                                                                                                                    |
| `session_id` | Opcional. Presente em execuções de revisão persistidas; passe-o para `ocr review --resume <session-id>` ao tentar de novo revisões compatíveis.                                                                                                  |
| `resume`     | Opcional. Presente em execuções retomadas, com `resumed_from`, `reused_files`, `rerun_files`, `previous_model` e `current_model`.                                                                                                                |

Quando nenhum arquivo era elegível para revisão, o modo JSON emite um envelope
`skipped`, para que quem chama consiga distinguir "sem alterações" de "sem apontamentos":

```json
{
  "status": "skipped",
  "message": "No supported files changed.",
  "llm": {
    "provider": "anthropic",
    "model": "claude-opus-5-5"
  },
  "comments": []
}
```

### Códigos de saída {#exit-codes}

| Código | Significado                                                                                                                                                         |
| ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `0`    | A revisão foi concluída ou pulada (possivelmente com zero comentários ou avisos não fatais). Uma revisão parcial causada apenas pelos limites de orçamento configurados também sai com `0`. |
| `1`    | Erro fatal, ou uma falha operacional em algum grupo, como timeout, erro do provedor ou configuração incorreta. A CLI emite os resultados disponíveis antes de retornar o erro. |

Os avisos são mostrados na própria saída; no modo JSON, são adicionados ao array
`warnings`. Inspecione `manifest.coverage.failed` para ver os arquivos afetados e as
classificações das falhas.

## `ocr scan` {#ocr-scan}

Revisão de arquivos inteiros sem um diff do Git. O conteúdo atual de cada arquivo é lido
da working tree e enviado ao LLM; útil para auditar uma base de código
desconhecida ou um diretório sem um diff significativo.

```text
ocr scan [flags]
ocr s      [flags]   (alias)
```

Sem `--path`, o repositório inteiro é varrido.

### Flags {#flags-2}

| Flag                    | Curta | Padrão                 | Descrição                                                                                                                                                                                                                                                                                                                                                                                                           |
| ----------------------- | ----- | ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--path <list>`         | -     | repositório inteiro    | Diretórios ou arquivos relativos ao repositório, separados por vírgula, a varrer (por exemplo, `internal/agent`, `internal/llm/client.go`). Os seletores são resolvidos na working tree: o caminho escrito tem prioridade sobre um irmão com outra combinação de maiúsculas/minúsculas, uma grafia com maiúsculas/minúsculas diferentes que o sistema de arquivos resolve (Windows, macOS padrão) ainda seleciona os arquivos rastreados, e um seletor que não indica nenhum caminho existente é um erro, e não uma varredura vazia. |
| `--exclude <patterns>`  | -     | -                      | Padrões no estilo gitignore, separados por vírgula, a pular (por exemplo, `**/generated/*,*.pb.go`); mesclados com as exclusões do `rule.json`.                                                                                                                                                                                                                                                                      |
| `--output <path>`       | `-o`  | stdout                 | Grava os resultados da varredura em um arquivo UTF-8 (`-` significa stdout). O arquivo só é criado na primeira gravação, então execuções com falha não mexem em arquivos existentes. O formato texto remove automaticamente os códigos de cor ANSI.                                                                                                                                                                  |
| `--preview`             | `-p`  | `false`                | Lista e filtra os arquivos sem chamar o LLM. Mostra a lista de arquivos, as contagens de revisáveis/excluídos, o total de linhas e os motivos de exclusão de cada arquivo. Respeita `--format json`; `--format sarif` não é suportado.                                                                                                                                                                             |
| `--resume <session-id>` | -     | -                      | Retoma uma varredura anterior. Use `ocr session list` para encontrar o ID da sessão e repita o escopo `--path` original.                                                                                                                                                                                                                                                                                            |

```bash
ocr scan --preview                              # see what would be scanned
ocr scan --path internal/agent                  # scan one directory
ocr scan --path internal/agent,internal/llm/client.go
ocr scan --exclude '**/generated/*,*.pb.go'
```

Veja `ocr scan -h` para a lista completa de flags.

## `ocr session` {#ocr-session}

Lista e inspeciona os logs de sessões de revisão locais salvos em
`~/.opencodereview/sessions/`. Use-o para encontrar um ID de sessão, inspecionar o
status dos checkpoints por arquivo e retomar revisões interrompidas.

```text
ocr session <sub-command>
ocr sessions <sub-command>   (alias)

Sub-commands:
  list, ls        List recent review sessions for the current repo
  show <id>       Show one session's metadata and per-file items
  comments <id>   Show the review comments recorded in one session
```

### `ocr session list` {#ocr-session-list}

```bash
ocr session list
ocr session list --limit 50
ocr session list --json
ocr session list --branch feat/my-feature --limit 5
ocr sessions ls --repo /path/to/repo --branch main --json
```

| Flag              | Padrão          | Descrição                                                                   |
| ----------------- | --------------- | --------------------------------------------------------------------------- |
| `--repo <path>`   | diretório atual | Repositório cujas sessões devem ser listadas.                               |
| `--json`          | `false`         | Emite os resumos das sessões como JSON.                                     |
| `--limit <n>`     | `20`            | Limita o número de sessões listadas. Use `0` para não ter limite.           |
| `--branch <name>` | vazio           | Lista só as sessões cujo nome de branch salvo corresponde exatamente, inclusive em maiúsculas/minúsculas. |

O filtro de branch roda antes de `--limit` e preserva a ordem da mais recente para a mais antiga.
Omitir `--branch` ou passar um valor vazio mantém o comportamento sem filtro.
Ao filtrar, sessões sem branch registrada são excluídas; nenhuma correspondência
gera uma mensagem específica da branch no modo texto ou `[]` no modo JSON.

O filtro usa os metadados salvos da sessão, então uma branch apagada continua pesquisável
sem fazer checkout dela. O diretório do repositório selecionado por `--repo`
ainda precisa existir, mas não precisa continuar sendo um checkout do Git. O filtro não muda
as verificações exigidas para retomar uma sessão.

### `ocr session show` {#ocr-session-show}

Por padrão, encontra a sessão pelo ID entre todos os repositórios salvos. Passe `--repo .`
para manter a busca anterior restrita ao diretório atual.

Com a busca global padrão, um ID único continua inspecionável depois de trocar de
worktree ou remover o checkout original. Se o ID existir em vários
repositórios, o comando os lista e exige `--repo` para escolher um.
Hoje `--repo` exige um diretório de repositório existente, então não consegue selecionar
uma sessão ambígua cujo checkout original foi removido.

Uma execução retomada também mostra a execução que ela continuou e a troca de provedor/modelo,
quando a retomada passou por uma.

```bash
ocr session show <session-id>
ocr session show --json <session-id>
ocr session show --repo . <session-id>
ocr session show --repo /path/to/repo <session-id>
```

| Flag            | Padrão                     | Descrição                                                              |
| --------------- | -------------------------- | ---------------------------------------------------------------------- |
| `--repo <path>` | todos os repositórios      | Restringe a busca da sessão a este diretório de repositório existente. |
| `--json`        | `false`                    | Emite os metadados da sessão e os itens por arquivo como JSON.         |

### `ocr session comments` {#ocr-session-comments}

Mostra todos os comentários de revisão persistidos em uma sessão, no mesmo
estilo da saída do `ocr review` no terminal (caminho, intervalo de linhas, selo de severidade,
diff da sugestão).

```bash
ocr session comments <session-id>
ocr session comments --json <session-id>
ocr session comments --severity high <session-id>
ocr session comments --severity critical,high --category bug,security <session-id>
```

| Flag                | Padrão          | Descrição                                                                    |
| ------------------- | --------------- | ---------------------------------------------------------------------------- |
| `--repo <path>`     | diretório atual | Repositório cuja sessão deve ser inspecionada.                               |
| `--json`            | `false`         | Emite os comentários como um array JSON.                                     |
| `--severity <list>` | todas           | Severidades a incluir, separadas por vírgula (`critical`, `high`, `medium`, `low`). |
| `--category <list>` | todas           | Categorias a incluir, separadas por vírgula (por exemplo, `bug`, `security`). |

### `ocr session compare` {#ocr-session-compare}

Agrupa os apontamentos de duas sessões em quatro grupos: **new** (só na sessão
posterior), **persisting** (nas duas), **resolved** (só na sessão
anterior) e **not reviewed** (na sessão anterior, em arquivos que a sessão posterior
nunca olhou, então não são contados como resolvidos).

Os apontamentos são comparados pelo caminho, pela categoria e pelo trecho problemático, e não pelos números
de linha, então um apontamento que só desceu no arquivo continua contando como
persistente. Quando o manifesto da sessão posterior registra a renomeação de um arquivo, o caminho
antigo é mapeado para o novo antes da comparação.

```bash
ocr session compare <before-session-id> <after-session-id>
ocr session diff <before-session-id> <after-session-id>
ocr session compare --json <before-session-id> <after-session-id>
```

As duas sessões precisam pertencer ao mesmo repositório; caso contrário, o comando
falha. Modos de revisão diferentes só geram um aviso no stderr, então a saída
`--json` continua podendo passar por pipes.

| Flag            | Padrão          | Descrição                                                                      |
| --------------- | --------------- | ------------------------------------------------------------------------------ |
| `--repo <path>` | diretório atual | Repositório cujas sessões devem ser comparadas.                                |
| `--json`        | `false`         | Emite a comparação como JSON (`new`, `persisting`, `resolved`, `not_reviewed`). |

### `ocr session export` {#ocr-session-export}

Renderiza uma sessão como um único arquivo HTML autocontido. A folha de estilos e o script
do visualizador ficam embutidos, então o artefato abre via `file://` sem
nenhum acesso à rede, e o CI pode arquivar uma revisão como artefato de build.

```bash
ocr session export -o review.html
ocr session export 20250601-100000-abc123 -o review.html
```

Sem um ID de sessão, a sessão mais recente do repositório é exportada. Esse é
o padrão porque um `ocr review` _bem-sucedido_ nunca mostra o ID da sessão.
Sem `-o`, o HTML vai para o stdout.

A página exportada embute os trechos do código-fonte revisado que a sessão registrou, então
trate o arquivo com o mesmo cuidado que o próprio repositório antes de publicá-lo.

| Flag                    | Padrão          | Descrição                                     |
| ----------------------- | --------------- | --------------------------------------------- |
| `--repo <path>`         | diretório atual | Repositório cuja sessão deve ser exportada.   |
| `--output <path>`, `-o` | stdout          | Grava o HTML em um arquivo em vez do stdout.  |

### `ocr session rm` {#ocr-session-rm}

Apaga uma sessão persistida em `~/.opencodereview/sessions/`, incluindo o
relatório de Analysis anexado, as evidências e os logs, se houver.

```bash
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --yes
ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --repo ~/work/my-project
```

O ID basta por si só, então o comando roda a partir de qualquer diretório. Se o mesmo
ID estiver salvo para mais de um repositório, os candidatos são listados e nada
é apagado; passe `--repo` para escolher um.

O repositório, a branch, o horário de início, a quantidade de arquivos e a quantidade de comentários da sessão são
mostrados, e você precisa confirmar. **Um stdin não interativo responde não**, então
um pipeline ou um job de CI precisa passar `--yes` (`-y`) para pular a confirmação.

Uma sessão cujos metadados não podem ser interpretados ainda pode ser apagada; uma que não pode ser
lida de forma alguma é informada. Com `--repo`, uma sessão que registra um
repositório diferente, ou nenhum, é recusada: apague-a só pelo ID.

| Flag            | Padrão                  | Descrição                                            |
| --------------- | ----------------------- | ---------------------------------------------------- |
| `--repo <path>` | todos os repositórios   | Procura a sessão apenas neste repositório.           |
| `--yes`, `-y`   | `false`                 | Pula a confirmação.                                  |

## `ocr memory` {#ocr-memory}

Use um banco de dados SQLite confiável fora do diretório do projeto. Defina `DB` com o caminho absoluto do arquivo. Para extrair conhecimento da revisão de base e aplicá-lo a uma mudança localmente ou na CI, rode o comando abaixo.

```bash
ocr review --from main --to HEAD --memory-db "$DB" --memory-sync
```

O OCR examina uma amostra de código, configurações, testes próximos, mensagens de commit e versões anteriores dos arquivos na base da comparação. Os caminhos e as linhas alteradas orientam a busca. A implementação proposta é avaliada à luz das evidências encontradas na base.

Adicione `--memory-discussions <url-ou-arquivo>` para importar discussões de revisão. Para um pull request do GitHub ou um merge request do GitLab, autentique-se com `gh` ou `glab` e use a URL de um remoto do repositório. Outros fluxos podem fornecer um array JSON com `id` estável e `body` em cada objeto. Os campos `path`, `revision`, `url`, `created_at`, `updated_at` e `expires_at` são opcionais. Use datas e horas no formato RFC 3339.

Para reaproveitar as respostas a comentários de linha após um novo push no GitHub, rode o comando em um checkout que contenha as duas revisões.

```bash
ocr review --from main --to HEAD --memory-db "$DB" --memory-sync --memory-discussions "$PR_URL"
```

O OCR associa cada resposta ao comentário original e registra o commit informado pelo GitHub no envio da revisão. Antes de retirar ou editar um apontamento sobre essas linhas, ele verifica se a explicação continua válida no código atual. Repita a sincronização para importar novas respostas. Para reutilizar as já importadas, use `--memory-db "$DB" --review-id "$PR_URL"`. Informe o ID da revisão ao combinar várias fontes de discussão ou revisar apenas as mudanças desde o push anterior.

Se o OCR localizar a mesma operação em uma função de Go, Python ou JavaScript que mudou, ele poderá reavaliar o problema mesmo sem um novo comentário preliminar. Uma verificação independente compara o código no momento da resposta com a mudança atual. Ela confere se a explicação era válida naquela versão e se a mudança voltou a causar o problema.

Em uma exportação JSON local, informe o mesmo `review_id` e `path` no comentário original e na resposta. Inclua `published_at`, `published_revision` e `updated_at` em ambos. No comentário original, informe `original_revision`, `start_line` e `end_line` do lado direito do diff e o trecho exato em `source_quote`. Na resposta, preencha `reply_to` com o `id` do comentário original. Passe o ID da revisão a `--review-id`. Discussões sem o commit de envio ainda podem servir de fonte para a extração.

Para um comentário sobre o arquivo inteiro, informe `path` e `original_revision`. O OCR verifica essa versão no Git e pode exibir a discussão como parte do histórico do arquivo quando ele mudar.

Para uma função de nível superior em Python, o OCR pode seguir uma importação relativa na revisão de base e localizar uma chamada direta em outro módulo. Ele verifica como o chamador usa o resultado e, se necessário, consulta campos, consumidores ou testes nas duas revisões. Na extração separada, use `--at caminho:linha` para orientar essa busca.

Após um merge com squash, o OCR pode recuperar um comentário do lado direito do diff se a plataforma confirmar o merge e as linhas citadas identificarem um único trecho tanto na versão integrada quanto na selecionada. O registro preserva a revisão original, as linhas de código, o commit e o horário do merge. Essa evidência fica disponível para revisões históricas a partir do merge.

Para manter o banco separadamente, extraia as regras de um commit escolhido e dê aos jobs de revisão acesso somente para leitura.

```bash
ocr memory sync --ref main --scope src/payments --memory-db "$DB" \
  --discussions review-notes.json
ocr memory list --search refund --memory-db "$DB"
ocr memory feedback "$RULE_ID" --action confirm --reason "Confere com o contrato de liquidação" --memory-db "$DB"
ocr review --from main --to HEAD --memory-db "$DB"
```

`sync` usa o modelo configurado. Para substituí-lo nessa execução, use `--provider` e `--model`. Cada regra proposta inclui o escopo, as condições e as linhas que a sustentam. O relatório mostra fontes aceitas, registros rejeitados e limites da amostragem. Use `--path` ou `--at caminho:linha` para priorizar evidências. Para reproduzir uma revisão histórica, informe o mesmo instante em `sync --as-of` e `review --memory-as-of`. Nesse caso, o OCR precisa saber quando cada comentário foi editado pela última vez. Se as entradas permanecerem iguais, a próxima sincronização poderá reutilizar o resultado salvo.

### Restrições explícitas e decisões {#explicit-constraints-and-decisions}

```bash
ocr memory learn contracts/payment.json --scope src/payments --memory-db "$DB"
ocr memory decide src/api/charge.go --evidence-lines 18-22 --scope src/payments/charge.go \
  --review-id PR-43 --finding "Multiplique o valor por 100" \
  --reason "O valor recebido já está em centavos" --memory-db "$DB"
ocr memory list --review-id PR-43 --search centavos --memory-db "$DB"
ocr review --from main --to HEAD --review-id PR-43 --memory-db "$DB"
ocr memory revoke "$MEMORY_ID" --memory-db "$DB"
```

Para um JSON Schema com `{"properties":{"unit":{"const":"cents"}}}`, `learn` registra a restrição, o commit, o caminho e a propriedade. Também aceita `enum` com valores escalares diretamente na propriedade. Selecione uma propriedade com `--property` e um commit com `--ref` (padrão `HEAD`). O escopo é o arquivo ou diretório ao qual o esquema se aplica.

Uma decisão pode citar um arquivo do repositório, como o chamador, um teste de regressão ou um contrato. Informe o arquivo revisado como escopo, o ID da revisão, o apontamento e a justificativa. Registre apenas texto que possa ser enviado ao modelo configurado.

### Como a revisão usa o conhecimento {#how-review-uses-knowledge}

`list --ref <commit>` mostra o estado de cada registro. Uma restrição de esquema pode ser verificada (`verified`). Regras extraídas pelo modelo começam como candidatas (`candidate`) e podem passar a vigentes (`current`) após confirmação humana e validação das evidências. Uma justificativa específica de um PR é histórica (`historical`) e precisa ser conferida novamente. O OCR também identifica evidências alteradas ou indisponíveis e regras conflitantes, expiradas, rejeitadas ou substituídas. Em um clone raso, disponibilize os commits citados e seus ancestrais.

Para corrigir uma regra, use `feedback --action reject` ou `feedback --action replace --replacement <id>` com uma justificativa. Para limitar a validade de uma decisão, use `decide --expires-at <RFC3339>`.

Na revisão inicial, o agente recebe o diff junto com as discussões, correções anteriores e regras pertinentes. Ele confere se a correção ainda explica o comportamento atual. Quando a mudança altera uma regra da base, o agente compara o significado anterior com o código atual e segue as chamadas, os testes ou a configuração para verificar o efeito no mesmo cenário.

Uma verificação independente avalia a condição e a consequência de um apontamento antes de retirá-lo, mesmo que ele tenha sido reformulado. Se a evidência for inconclusiva, o comentário original permanece. `--no-filter` preserva os apontamentos originais. Em `ocr review --format json`, o campo `manifest.review_decisions` identifica a etapa, o candidato e o motivo da rejeição. Se o modelo não fornecer uma explicação que possa ser atribuída ao candidato, o registro indica `reason_source: "unavailable"`. Os comentários finais ficam em `comments`.

Em `manifest.knowledge_reviews`, cada rodada numerada lista os registros apresentados ao revisor. `partial_ids` identifica os registros com evidências abreviadas e `budget_limited` indica que o limite do prompt afetou a seleção. A decisão de cada grupo inclui um `reason_code`. Com `would_skip`, o OCR ainda solicita a verificação dentro do orçamento habitual. Com `skipped`, o OCR omite essa verificação.

As decisões anteriores valem apenas para o ID de revisão correspondente. Em Go e Python, um trecho citado pode continuar válido depois de mudar de lugar. Alterar a condição de proteção ou perder a evidência invalida a justificativa anterior. Para uma expressão herdada, o OCR pode conferir os dois lados da substituição de uma linha. Usar apenas o diff exige o mesmo apontamento registrado. Uma reformulação exige evidência atual independente.

Quando uma discussão documenta uma decisão de implantação, o OCR verifica se ela vale para o ponto de entrada modificado. Ele compara o resultado esperado com os resultados anterior e atual para a mesma entrada. Mesmo sem uma regra extraída, uma discussão datada sobre um arquivo pode orientar a busca pela definição ou configuração em uso. O OCR cita a decisão e a implementação ao apontar uma violação. Se o comentário original já descreve a mesma falha nas mesmas linhas, ele é mantido.

O OCR também pode relacionar duas funções no mesmo arquivo ou seguir uma importação local compatível. Ele confere se o valor intermediário de fato afeta o resultado retornado ou armazenado. Se não conseguir identificar as funções sem ambiguidade, registra um aviso e preserva a revisão original.

Uma revogação vale para execuções futuras, inclusive se a mesma afirmação for importada de outro commit. Se a evidência aplicável mudar, a revisão precisa ser reiniciada. O banco separa os registros pela URL normalizada do remoto de origem ou, na ausência de um remoto de rede, pelo diretório comum do Git.

## `ocr rules` {#ocr-rules}

Introspecção de regras. Há exatamente um subcomando:

```text
ocr rules check [flags] <file-path>

Flags:
  --repo <path>    Project directory to inspect (default: current directory).
                   Inside a Git worktree, rules are loaded from the worktree root.
  --rule <path>    Path to a custom rule JSON file
```

Para o caminho de arquivo informado, o OCR:

1. Percorre a cadeia de regras de quatro camadas (custom → projeto → global → sistema).
2. Escolhe a primeira correspondência.
3. Mostra a **camada de origem**, o **padrão glob** que correspondeu e o
   **texto da regra** resolvido.

```bash
$ ocr rules check src/main/java/com/example/Foo.java
File: src/main/java/com/example/Foo.java
Source: System built-in
Pattern: **/*.java
Rule:
────────────────────────────────────────
<contents of internal/config/rules/rule_docs/java.md>
────────────────────────────────────────
```

Útil para investigar "por que a minha regra personalizada não está sendo aplicada?"; veja
[Regras de revisão](../review-rules/) para a história completa das prioridades.

## `ocr config` {#ocr-config}

Salva chaves em `~/.opencodereview/config.json` e oferece TUIs interativas
de configuração. Quatro subcomandos:

```text
ocr config set <key> <value>
ocr config unset <key>                     Clear a saved key
ocr config provider                        Interactive provider setup
ocr config model                           Interactive model selection
```

- **`set`**: grava um único valor de configuração de forma não interativa. `effort`
  aceita `low` / `medium` / `high` e define o esforço de revisão padrão para
  todas as execuções; `--effort` o substitui em cada invocação.
- **`unset`**: apaga uma chave salva. São suportadas `provider`, `max_tokens`, `effort`,
  `custom_providers.<name>` e `mcp_servers.<name>`.
  Apagar `effort` restaura o preset padrão `medium`. Se um provedor
  apagado era o ativo, `provider` e `model` são limpos (rode
  `ocr config provider` para escolher outro).
- **`provider`**: abre a TUI interativa de configuração do provedor (sem argumentos
  extras; use `ocr config set provider <name>` para a configuração não
  interativa).
- **`model`**: abre a TUI interativa de seleção do modelo (sem argumentos
  extras; use `ocr config set model <name>` para a configuração não
  interativa).

Veja [Configuração](../configuration/) para a referência completa das chaves,
os esquemas e exemplos.

## `ocr auth` {#ocr-auth}

O Sign in with ChatGPT é o padrão para `ocr auth login`, `status` e `logout`. O `--provider chatgpt` explícito continua sendo aceito.

Use o fluxo documentado de Sign in with ChatGPT com o provedor `chatgpt`. Veja o [guia da prévia do ChatGPT](../chatgpt-preview/).

```bash
ocr auth login --provider chatgpt
ocr auth login --provider chatgpt --no-browser
ocr auth login --provider chatgpt --enable-plan
ocr auth login --provider chatgpt --new-account
ocr auth status --provider chatgpt
ocr auth select <saved-client-id> --provider chatgpt
ocr auth logout --provider chatgpt --account <saved-client-id>
ocr llm models
```

O `ocr auth` aceita `--provider chatgpt` e `--account <client-id>`; o `login` também aceita `--no-browser`, `--new-account` e `--enable-plan`. O ChatGPT não suporta `--device`. `--enable-plan` pede consentimento para um registro salvo e não pode ser combinado com `--new-account`. A lista de modelos é específica da conta; um modelo explícito é aceito mesmo que a lista não o inclua. Este provedor aceita `extra_body` apenas para `reasoning`, `text` e `prompt_cache_key`. Veja o [guia da prévia do ChatGPT](../chatgpt-preview/) para o gerenciamento de contas, as permissões e as restrições.

## `ocr llm` {#ocr-llm}

Comandos utilitários de LLM. Três subcomandos:

```text
ocr llm <sub-command>

Sub-commands:
  test         Send a test conversation to the configured LLM model
  providers    List all built-in LLM providers
  models       List current account-specific ChatGPT models
```

### `ocr llm test` {#ocr-llm-test}

```text
ocr llm test
```

Resolve o endpoint do LLM exatamente como o `ocr review` faz, envia uma única
requisição de chat predefinida a partir de
[`internal/config/testconnection/task.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/testconnection/task.json)
e mostra:

```
Source: <which strategy was used>
URL:    <endpoint URL>
Model:  <effective model>
<the model's reply>
✓ Connection test successful
```

Um código de saída diferente de zero significa que o endpoint não está totalmente configurado ou que a
requisição falhou (erro de rede / autenticação / modelo). A mensagem de erro diz
qual dos casos.

### `ocr llm providers` {#ocr-llm-providers}

```text
ocr llm providers [--json]
```

Lista todos os provedores de LLM embutidos em uma tabela de três colunas:

```
Built-in providers:
  NAME        PROTOCOL    BASE URL
  ----        --------    --------
  anthropic   anthropic   https://api.anthropic.com
  …
```

Em seguida, mostra uma dica para configurar um de forma interativa com `ocr config
provider` ou não interativa com `ocr config set provider <name>`.

| Flag     | Padrão  | Descrição                                                                            |
| -------- | ------- | ------------------------------------------------------------------------------------ |
| `--json` | `false` | Emite os metadados dos provedores e os catálogos de modelos como um array JSON, em vez da tabela. |

## `ocr viewer` {#ocr-viewer}

```text
ocr viewer [flags]

Flags:
  --addr <address>   listen address (default: localhost:5483)
  --open <mode>      when to open the browser: auto, always, never (default: auto)

Examples:
  ocr viewer                     # start and open the browser
  ocr viewer --addr :3000        # bind to all interfaces on port 3000
  ocr viewer --open=never        # just print the URL
  ocr viewer --open=always       # force it when auto declines (piped output, WSL)
```

Inicia um servidor HTTP embutido que lê
`~/.opencodereview/sessions/...` e mostra as sessões de revisão anteriores em uma
interface própria para o navegador. Veja [Visualizador de sessões](../viewer/).

`--open=auto` não abre o navegador quando o stdout não é um terminal, quando
`SSH_CONNECTION` está definida sem display encaminhado, ou quando o Linux não tem
nem `DISPLAY` nem `WAYLAND_DISPLAY`; o motivo é mostrado junto com a URL. Use
`--open=always` quando o auto se recusa, mas um navegador está de fato acessível.

## `ocr version` {#ocr-version}

```text
ocr version
ocr --version
ocr -V
```

Mostra a versão gravada no momento do build, o commit Git curto (quando
presente), a plataforma (`<GOOS>/<GOARCH>`), a data do build (quando presente)
e a URL do GitHub (`https://github.com/alibaba/open-code-review`).

## ocr completion {#ocr-completion}

Gera scripts de autocompletar do shell para o `ocr`, para que nomes de comandos, flags
e argumentos possam ser completados com tab no seu shell.

### Bash {#bash}

Pontual, só na sessão atual:

```bash
source <(ocr completion bash)
```

Permanente (Linux):

```bash
ocr completion bash > /etc/bash_completion.d/ocr
```

Permanente (macOS):

```bash
ocr completion bash > $(brew --prefix)/etc/bash_completion.d/ocr
```

### Zsh {#zsh}

Se o autocompletar do shell ainda não estiver ativado no seu ambiente, ative-o
uma vez:

```bash
echo "autoload -U compinit; compinit" >> ~/.zshrc
```

Depois, carregue o autocompletar de forma permanente:

```bash
ocr completion zsh > "${fpath[1]}/_ocr"
```

Abra um novo shell para que isso tenha efeito.

### Fish {#fish}

Pontual, só na sessão atual:

```bash
ocr completion fish | source
```

Permanente:

```bash
ocr completion fish > ~/.config/fish/completions/ocr.fish
```

### PowerShell {#powershell}

Pontual, só na sessão atual:

```powershell
ocr completion powershell | Out-String | Invoke-Expression
```

Permanente: gere o script uma vez e depois carregue-o a partir do seu profile:

```powershell
ocr completion powershell > ocr.ps1
```

Adicione ao seu profile do PowerShell uma linha que carregue `ocr.ps1` com dot-source.

## Dicas e armadilhas {#tips-gotchas}

- `--audience agent` **não** implica `--format json`, e `--format json`
  não implica um terminal silencioso. Elas controlam coisas diferentes: interface silenciosa vs.
  payload estruturado. `--format json` sozinha mantém o progresso visível no stderr;
  acrescente `--audience agent` quando quiser que ele desapareça.
- `--background` é uma das flags de maior impacto na qualidade da revisão:
  sempre passe o requisito / a descrição do PR ao chamar a partir de outro
  agente.
- Um arquivo cujo diff sozinho passa de 80 % de `MAX_TOKENS` (`200000` por padrão)
  é descartado antes de o LLM ser chamado. Isso é registrado, mas não faz
  a execução falhar.
- `MAX_TOKENS` limita apenas o **prompt**. A saída do modelo é limitada
  separadamente por `MAX_COMPLETION_TOKENS` (`16384`), então aumentar
  `--max-tokens` para um modelo de contexto grande não aumenta o custo de saída.
- A fase de planejamento é **pulada automaticamente** quando as linhas alteradas ficam abaixo
  tanto de `PLAN_MODE_LINE_THRESHOLD` (`50`, aplicado ao maior arquivo individual
  do grupo) quanto de `PLAN_MODE_GROUP_LINE_THRESHOLD` (`100`, aplicado ao
  volume de alterações somado de um grupo com 2+ arquivos).
- Os arquivos são reunidos em grupos semânticos por uma chamada barata ao LLM, só com metadados,
  antes da revisão, para que alterações relacionadas (handler + service + teste) sejam
  revisadas em uma única conversa. Falhas no agrupamento recorrem silenciosamente
  a um arquivo por grupo.
- `--effort high` é a alavanca de qualidade mais barata quando uma revisão parece
  superficial; `--effort low` corta o custo mais ou menos pela metade em relação ao padrão quando você
  só quer uma verificação rápida.

## Veja também {#see-also}

- [Início rápido](../quickstart/): instale e faça sua primeira revisão.
- [Configuração](../configuration/): as variáveis de ambiente e chaves de configuração por trás das flags.
- [Regras de revisão](../review-rules/): a flag `--rule` e a resolução de regras.
- [Integrações](../integrations/agent-skill/): como chamar `ocr review` a partir de agentes e do CI.
