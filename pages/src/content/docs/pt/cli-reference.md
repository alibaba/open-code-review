---
title: Referência da CLI
---

## Resumo dos comandos {#command-summary}

[Opções comuns](#shared-options) · [JSON](#json) · [Códigos de saída](#exit-codes)

| Comando | O que faz |
| --- | --- |
| [`ocr review`](#ocr-review) | Revisar alterações do Git |
| [`ocr scan`](#ocr-scan) | Examinar arquivos completos |
| [`ocr session`](#ocr-session) | Consultar, comparar, exportar ou excluir sessões |
| [`ocr viewer`](#ocr-viewer) | Visualizador de sessões |
| [`ocr rules`](#ocr-rules) | Regras de revisão |
| [`ocr config`](#ocr-config) | Configuração do modelo |
| [`ocr auth`](#ocr-auth) | Prévia do login com ChatGPT |
| [`ocr llm`](#ocr-llm) | Listar provedores ou testar conexão |
| [`ocr delegate`](#ocr-delegate) | Modo de delegação |
| [`ocr completion`](#ocr-completion) | Bash, Zsh, Fish, PowerShell |
| [`ocr version`](#ocr-version) | Mostra a versão, o commit, a plataforma, a data do build e a URL do GitHub. |

## Flags globais {#global-flags}

Use `ocr <comando> --help` para ver as opções. `--color`: `auto` (padrão), `always` ou `never`. O modo automático desativa cores em arquivos e pipes.

## `ocr review` {#ocr-review}

`ocr review [flags]` · `ocr r` · [Revisão de código](../review/) · [Opções comuns](#shared-options)

Sem revisão Git explícita, o OCR captura alterações preparadas e não preparadas e arquivos novos não ignorados no início. Edições posteriores ficam de fora. Escolha um commit ou um intervalo, nunca ambos.

| Flag | Padrão | Descrição |
| --- | --- | --- |
| `--commit <sha>` `-c` | — | Commit único a revisar (em relação ao pai). |
| `--from <ref>` | — | Branch ou revisão de base. |
| `--to <ref>` | `HEAD` | Requer `--from`. Apenas commits desde a divergência. |
| `--background-file <path>` `-B` | — | Relativo à raiz do repositório. Substitui `--background`. |
| `--effort <level>` | `medium` | `low`, `medium`, `high`: até 1, 2 ou 3 rodadas. |
| `--plan` | `false` | Permite o planejamento nesta execução apenas para os grupos que precisam dele. |
| `--no-filter` | `false` | Não filtrar comentários por subtarefa. |
| `--analysis` | desligado | [Relatório de comportamento e impacto](../review/#analysis) (`text`, `json`) |
| `--analysis-max-tokens-budget <n>` | `0` (ilimitado) | Limite flexível de tokens só para análise. |

**Incompatíveis:** `--analysis` + (`--preview`, `--resume`, `--format sarif`)

<details>
<summary>Modo workspace (padrão) · .gitignore · MCP</summary>

No workspace o MCP não inicia. Para novos arquivos acima de 8 MiB, procure `snapshot_size_limit` na prévia. Resolva conflitos antes de tentar novamente. Em commits e intervalos o `.gitignore` do destino filtra a lista de mudanças. Use `--exclude` para impedir a leitura de um caminho na análise.

</details>

## `ocr scan` {#ocr-scan}

`ocr scan [flags]` · `ocr s` · [Varredura de arquivos](../scan/) · [Opções comuns](#shared-options)

| Flag | Padrão | Descrição |
| --- | --- | --- |
| `--path <list>` | repositório inteiro | Caminhos relativos à raiz, separados por vírgula. Caminho inexistente gera erro. |
| `--batch <strategy>` | `by-language` | `none`, `by-language`, `by-directory` |
| `--no-plan` | `false` | Pular planejamento por arquivo. |
| `--no-dedup` | `false` | Manter duplicatas no lote. |
| `--no-summary` | `false` | Omitir resumo do projeto. |

```bash
ocr scan --path src,lib --preview
```

## Opções comuns (`review`, `scan`) {#shared-options}

### Escopo e regras {#modes}

| Flag | Padrão | Descrição |
| --- | --- | --- |
| `--repo <path>` | diretório atual | Raiz do repositório Git. |
| `--rule <path>` | — | Caminho de um arquivo JSON de regras de revisão personalizado. Substitui o `rule.json` do projeto e o global. |
| `--exclude <patterns>` | — | Padrões separados por vírgulas, somados às exclusões de `rule.json`. |
| `--background <text>` `-b` | — | Contexto desta execução. |
| `--preview` `-p` | `false` | Listar arquivos e exclusões sem chamar o modelo. Sem SARIF. |
| `--resume <session-id>` | — | Retomar sessão compatível. Não usar com `--preview`. |

### Modelo e limites de recursos {#per-run-llm-selection}

| Flag | Padrão | Descrição |
| --- | --- | --- |
| `--provider <name>` | — | Seleciona um provedor configurado para esta execução. São aceitos nomes de `providers` e de `custom_providers`. |
| `--model <name>` | — | Modelo só para esta execução. |
| `--concurrency <n>` | `8` | Número máximo de subtarefas revisadas em paralelo. |
| `--max-git-procs <n>` | `16` | Processos Git simultâneos na revisão e análise juntas. |
| `--timeout <minutes>` | `15` | Minutos por subtarefa. Na revisão multiplique pelas rodadas previstas. `0` sem limite. |
| `--max-tools <n>` | `review` 100 / `scan` 60 | Rodadas de ferramentas por subtarefa. `0` padrão; `1`–`49` viram `50`. |
| `--max-tokens <n>` | `review` 200000 / `scan` 58888 | Tokens de entrada por subtarefa. `0` usa configuração ou padrão. |
| `--max-tokens-budget <n>` | `0` (ilimitado) | Limite flexível de entrada e saída. Pode haver resultados parciais. |

[Configuração avançada](../advanced-configuration/)

### Retomando revisões interrompidas {#resuming-interrupted-reviews}

Repita o escopo e as entradas originais (inclusive `--path` na varredura). Se as alterações mudaram, inicie outra execução. Para trocar de provedor ou modelo na retomada, especifique `--provider` ou `--model`.

```bash
ocr session list
ocr review --from main --resume <session-id>
```

## Saída {#output}

| Flag | Padrão | Descrição |
| --- | --- | --- |
| `--format <fmt>` `-f` | `text` | `text`, `json`, `sarif` (SARIF 2.1.0) |
| `--audience <who>` | `human` | `human` exibe progresso (stderr para JSON/SARIF); `agent` oculta sem mudar o formato. |
| `--output <path>` `-o` | stdout | Arquivo UTF-8 sem cores. `-` indica stdout. |

### JSON {#json}

```bash
ocr review --format json --audience agent -o review.json
```

O relatório final é um objeto JSON. `comments` vazio não garante cobertura. Confira `status` e `summary.files_reviewed`. `summary` e `manifest` podem faltar, principalmente em execuções ignoradas. A prévia tem outro formato.

| Campo | Observações |
| --- | --- |
| `status` | `complete`, `partial`, `failed`, `skipped`. Sem `manifest`, também `success`, `completed_with_warnings`, `completed_with_errors`. |
| `comments[]` | `path`, `start_line`, `end_line`, `content` · opcionais: `severity`, `category`, `existing_code`, `suggestion_code` |
| `summary` | `files_reviewed`, `comments`, `input_tokens`, `output_tokens`, `total_tokens`, `cache_read_tokens`, `cache_write_tokens`, `elapsed`, `budget_exceeded` |
| `manifest.coverage` | `selected`, `completed`, `reused`, `failed`, `excluded`, `waived` |
| `tool_calls` | `total`, `by_tool`, `failure`, `failure_by_tool`, `failure_details` |
| `session_id`, `resume` | `--resume <session-id>` · `resumed_from`, `reused_files`, `rerun_files`, `previous_model`, `current_model` |
| `llm`, `trace_id` | `llm.model`, `llm.provider` · OpenTelemetry |
| `groups`, `project_summary` | Grupos da revisão e resumo opcional da varredura. |
| `message`, `warnings`, `retry_report` | Resumo, tarefas pendentes e tentativas. |
| `analysis`, `analysis_meta` | `--analysis` → `schema_version`, `review_status`, `analysis` (Markdown), `analysis_raw`, `analysis_meta.execution_status`, `analysis_meta.usage`, `analysis_meta.elapsed` |

### Códigos de saída (`ocr review`) {#exit-codes}

| Código | Significado |
| --- | --- |
| `0` | Concluída mesmo com problemas, ignorada ou parcial apenas por limite de tokens. |
| `1` | Falha total ou parcial por tempo limite, provedor ou configuração. Pode haver resultados parciais. |

Em CI rigorosa, exija `status: complete` e `tool_calls.failure_by_tool.code_comment` igual a zero ou ausente. Confira a gravidade à parte. Falhas da análise não mudam o código de saída da revisão.

## `ocr session` {#ocr-session}

| Comando | Alias | O que faz |
| --- | --- | --- |
| [`ocr session list`](#ocr-session-list) | `ocr sessions list`, `ocr session ls` | Lista as sessões de revisão salvas. |
| [`ocr session show <id>`](#ocr-session-show) | `ocr sessions show <id>` | Inspeciona uma sessão e os checkpoints por arquivo dela. |
| [`ocr session comments <id>`](#ocr-session-comments) | `ocr sessions comments <id>` | Mostra os comentários de revisão registrados em uma sessão. |
| [`ocr session compare <before> <after>`](#ocr-session-compare) | `ocr session diff <before> <after>` | Compara os apontamentos de duas sessões: novos, persistentes, resolvidos, não revisados. |
| [`ocr session export [id]`](#ocr-session-export) | — | Exporta uma sessão como um arquivo HTML autocontido. |
| [`ocr session rm <id>`](#ocr-session-rm) | `ocr session delete <id>`, `ocr session remove <id>` | Apaga uma sessão de revisão salva. |

### `ocr session list` {#ocr-session-list}

```bash
ocr session list --branch main --limit 5
```

| Flag | Padrão | Descrição |
| --- | --- | --- |
| `--repo <path>` | diretório atual | Repositório cujas sessões devem ser listadas. |
| `--json` | `false` | Emite os resumos das sessões como JSON. |
| `--limit <n>` | `20` | Limita o número de sessões listadas. Use `0` para não ter limite. |
| `--branch <name>` | — | Nome exato, diferencia maiúsculas. Filtra antes de `--limit`. |

### `ocr session show` {#ocr-session-show}

```bash
ocr session show <id> --json
```

| Flag | Padrão | Descrição |
| --- | --- | --- |
| `--repo <path>` | todos os repositórios | Restringe a busca da sessão a este diretório de repositório existente. |
| `--json` | `false` | Emite os metadados da sessão e os itens por arquivo como JSON. |

### `ocr session comments` {#ocr-session-comments}

```bash
ocr session comments <id> --severity critical,high
```

| Flag | Padrão | Descrição |
| --- | --- | --- |
| `--repo <path>` | diretório atual | Repositório cuja sessão deve ser inspecionada. |
| `--json` | `false` | Emite os comentários como um array JSON. |
| `--severity <list>` | todas | Severidades a incluir, separadas por vírgula (`critical`, `high`, `medium`, `low`). |
| `--category <list>` | todas | Categorias a incluir, separadas por vírgula (por exemplo, `bug`, `security`). |

### `ocr session compare` {#ocr-session-compare}

```bash
ocr session compare <before> <after> --json
```

Compare sessões do mesmo repositório. Se o arquivo não foi revisto, o item fica em `not_reviewed`, não em `resolved`.

| Flag | Padrão | Descrição |
| --- | --- | --- |
| `--repo <path>` | diretório atual | Repositório cujas sessões devem ser comparadas. |
| `--json` | `false` | Emite a comparação como JSON (`new`, `persisting`, `resolved`, `not_reviewed`). |

### `ocr session export` {#ocr-session-export}

```bash
ocr session export -o review.html
```

Sem ID, exporta a última sessão. Confira o HTML antes de compartilhar: pode conter código-fonte.

| Flag | Padrão | Descrição |
| --- | --- | --- |
| `--repo <path>` | diretório atual | Repositório cuja sessão deve ser exportada. |
| `--output <path>`, `-o` | stdout | Grava o HTML em um arquivo em vez do stdout. |

### `ocr session rm` {#ocr-session-rm}

Exclui a sessão e a análise associada. Use `--repo` se o ID for ambíguo. Com stdin não interativo, só exclui com `--yes` (`-y`).

| Flag | Padrão | Descrição |
| --- | --- | --- |
| `--repo <path>` | todos os repositórios | Procura a sessão apenas neste repositório. |
| `--yes`, `-y` | `false` | Pula a confirmação. |

`ocr session rm 9f2c1b4a-7e35-4d61-b2f0-6c8a41d9e72b --yes`

## `ocr rules` {#ocr-rules}

Mostra qual regra se aplica a um caminho de arquivo e de onde ela veio. [Regras de revisão](../review-rules/)

```text
ocr rules check [--repo <path>] [--rule <path>] <file>
```

## `ocr config` {#ocr-config}

[Configuração do modelo](../configuration/) · [Configuração avançada](../advanced-configuration/) · [Correspondência de nomes de provedores](../advanced-configuration/#provider-name-matching)

| Comando | O que faz |
| --- | --- |
| `ocr config set <key> <value>` | Salva um valor de configuração em `~/.opencodereview/config.json`. |
| [`ocr config unset <key>`](../advanced-configuration/#reset-settings) | Limpa uma configuração salva ou remove um provedor personalizado ou servidor MCP. |
| `ocr config provider` | TUI interativa de configuração do provedor. |
| `ocr config model` | TUI interativa de seleção do modelo. |

## `ocr auth` {#ocr-auth}

[Prévia do login com ChatGPT](../chatgpt-preview/)

```text
ocr auth login [--no-browser] [--new-account | --enable-plan] [--account <id>]
ocr auth status [--account <id>]
ocr auth select <saved-client-id>
ocr auth logout [--account <id>]
```

Padrão: `--provider chatgpt`. `--no-browser` exibe a URL local. `--enable-plan` solicita autorização para uma conta salva. Sem código de dispositivo.

## `ocr llm` {#ocr-llm}

| Comando | O que faz |
| --- | --- |
| `ocr llm test` | Envia uma pequena requisição de chat para verificar o endpoint configurado. |
| `ocr llm providers [--json]` | Lista todos os provedores de LLM embutidos. |
| `ocr llm models` | Modelos da conta ChatGPT ativa. |

## `ocr delegate` {#ocr-delegate}

[Modo de delegação](../integrations/delegate/) · `ocr d` · `--format text` / `--format json`

```bash
ocr delegate preview --from main
ocr delegate rule --from main src/app.ts
```

## `ocr viewer` {#ocr-viewer}

[Visualizador de sessões](../viewer/)

`ocr v` · `--addr localhost:5483` · `--open auto`

```text
ocr viewer [--addr <host:port>] [--open auto|always|never]
```

## `ocr version` {#ocr-version}

`ocr version` · `ocr --version` · `ocr -V`

## `ocr completion` {#ocr-completion}

Ative o preenchimento no shell atual:

**Bash**

```bash
source <(ocr completion bash)
```

**Zsh**

```zsh
autoload -Uz compinit && compinit
source <(ocr completion zsh)
```

**Fish**

```fish
ocr completion fish | source
```

**PowerShell**

```powershell
ocr completion powershell | Out-String | Invoke-Expression
```

## Dicas e armadilhas {#tips-gotchas}

Use `--background` para requisitos curtos e `--background-file` para os longos. Em CI leia o JSON de stdout e preserve stderr para diagnóstico.

[Revisão com base em requisitos](../reviewing-requirements/) · [CI/CD](../integrations/ci/) · [Perguntas frequentes](../faq/)
