---
title: Arquitetura
sidebar:
  order: 8
---

Um passeio pelo funcionamento interno do `ocr review`, do momento em que
você aperta Enter até o JSON que aparece no seu terminal. O objetivo é
dar a você um modelo mental suficiente para investigar comportamentos, ajustar flags e ler
o código-fonte com confiança.

## Pipeline em alto nível {#high-level-pipeline}

```mermaid
flowchart TD
    A["<b>ocr review</b>"]
    B["<b>bootstrap</b><br/><span style='font-size:0.85em'>Resolve LLM endpoint (config → env → rc files)<br/>Load template, tool registry, system rules</span>"]
    C["<b>diff provider</b><br/><span style='font-size:0.85em'>git diff / ls-files / show — produce []model.Diff<br/>Modes: Workspace · Commit · Range</span>"]
    D["<b>filter & rules</b><br/><span style='font-size:0.85em'>6-gate filter (selection.go) — drop binaries, secret paths,<br/>excluded paths, unsupported extensions. Pick rule per file.</span>"]
    D2["<b>Agrupamento semântico de arquivos</b><br/><span style='font-size:0.85em'>Agrupamento local com sugestões opcionais do LLM<br/>Até 10 arquivos por grupo</span>"]
    E["<b>subtask dispatch</b><br/><span style='font-size:0.85em'>For every group in parallel (concurrency=N):<br/>Plan phase (optional) → Main loop × rounds → Comments</span>"]
    F["<b>output writer</b><br/><span style='font-size:0.85em'>Synchronous line-resolution & review-filter; renders text<br/>or JSON depending on --format / --audience.</span>"]

    A --> B --> C --> D --> D2 --> E --> F
```

A orquestração fica no pacote
[`internal/agent/`](https://github.com/alibaba/open-code-review/tree/main/internal/agent/),
cujos arquivos principais são `agent.go` (despacho e orquestração
por grupo), `grouping.go` (agrupamento semântico de arquivos), `selection.go`
(o filtro de arquivos), `preview.go` (o relatório do `--preview`) e `util.go`
(funções auxiliares); o loop de uso de ferramentas e a compressão de memória ficam ao lado, em
[`internal/llmloop/`](https://github.com/alibaba/open-code-review/tree/main/internal/llmloop/).
Dois pontos de entrada importam: `Agent.Run` (o topo do pipeline) e
`Agent.dispatchSubtasks` (a distribuição por grupo).

## O provider de diff {#the-diff-provider}

`internal/diff/git.go` define uma struct `Provider` cujo campo não exportado
`mode` (do tipo `Mode`, um enum `int`) seleciona um de três modos
que espelham as flags da CLI:

| Modo | Acionado por | O que retorna |
|---|---|---|
| `Workspace` | nenhuma flag | alterações staged + unstaged + não rastreadas |
| `Commit` | `--commit <sha>` / `-c <sha>` | as alterações introduzidas por `<sha>` (via `git show <sha>`, equivalente ao diff `<sha>^..<sha>`) |
| `Range` | `--from <a> --to <b>` | `merge-base(a, b)..b` |

Cada diff traz: caminho antigo/novo, hunks antigos/novos, contagem de inserções/remoções,
flag de binário e detecção de renomeação. `DiffContextLines` é fixo em **3**,
o mesmo padrão do Git.

Arquivos não rastreados são lidos do disco e tratados como adições de arquivo inteiro, para
que sejam revisados antes do commit.

## O filtro de arquivos em seis etapas {#the-six-gate-file-filter}

Depois que os diffs são carregados, cada arquivo passa por
[`whyExcluded`](https://github.com/alibaba/open-code-review/blob/main/internal/agent/selection.go).
A função retorna um destes:

```
binary          — file is binary
secret_exclude  — path matches a built-in secret pattern (.env, id_rsa, …)
user_exclude    — matched a pattern in your `exclude` list
unsupported_ext — extension is not in supported_file_types.json
default_path    — matched a built-in exclude pattern
```

…ou vazio, se o arquivo for mantido. `deleted` e `too_large` **não** são
retornados por `whyExcluded`; o `selectFiles` os aplica depois das etapas:
`deleted` quando o diff de um arquivo mantido indica `IsDeleted`, e `too_large` quando
só o diff bruto dele passa de 80% de `max_tokens`. As etapas rodam nesta
ordem:

1. `binary`: arquivos binários são descartados primeiro.
2. `secret_exclude`: um dos caminhos corresponde a uma proteção embutida de caminhos
   de segredos (`.env`, `id_rsa`, `.netrc`, …). Assim como em `provider_directory`,
   nenhuma regra `include` consegue trazê-lo de volta.
3. `user_exclude`: o `exclude` do seu projeto sempre vence.
4. `user_include`: se o filtro tem padrões de inclusão **e** o arquivo
   corresponde a um deles, ele é mantido imediatamente (retorna vazio), contornando as
   etapas `unsupported_ext` e `default_path` abaixo.
5. `unsupported_ext` filtra pela lista de extensões permitidas.
6. `default_path` é a última etapa: corresponde aos padrões de exclusão embutidos,
   tanto de arquivos de teste (`**/*_test.go`, `**/__tests__/**`, `**/*_spec.rb`, …)
   quanto de diretórios de dependências ou de saída de build (`**/node_modules/**`,
   `**/vendor/**`, `**/target/**`, `**/__pycache__/**`, …). Todo padrão
   começa com o prefixo `**/`.

Após a filtragem, `selectFiles` marca um diff do Git sem hunks como `unchanged`. O arquivo permanece na lista de alterações do prompt para dar contexto. O OCR registra o arquivo como excluído da revisão e pula a estimativa de custo e a revisão desse arquivo.

Os mesmos diretórios ruidosos também são filtrados antes, no nível do provider
de diff, pela lista `providerDirIgnoreDirs` em `internal/diff/git.go`. Essa
lista compara pelo prefixo do caminho, então só pega um diretório na
**raiz do repositório**: `vendor/pkg/x.go` nunca chega ao filtro por arquivo,
enquanto `api/vendor/pkg/x.go` chega e é excluído por `default_path`.

A diferença é visível para o usuário. A prévia mostra o primeiro como
`provider_directory`, e uma regra `include` não consegue torná-lo revisável; ela
mostra o segundo como `default_path`, que uma regra `include` pode substituir.

Rode `ocr review --preview` para ver o resultado completo do filtro sem gastar
um token. Veja [Regras de revisão](../review-rules/#how-files-are-filtered) para
o algoritmo completo.

## Agrupamento semântico de arquivos {#semantic-file-grouping}

`groupDiffs` envia um único arquivo diretamente para revisão. Com dois ou mais arquivos, o OCR usa os caminhos e o conteúdo do diff para identificar pares de implementação e teste, cabeçalhos e arquivos-fonte correspondentes, referências explícitas a arquivos e identificadores alterados em vários arquivos.

Por padrão, o OCR agrupa dois ou três arquivos localmente. Se a soma das adições e exclusões for inferior a 200 linhas, normalmente os revisa juntos. A partir de 200 linhas, mantém juntos os arquivos fortemente relacionados e revisa os demais separadamente. Se houver quatro ou mais arquivos e o agrupamento for ambíguo, `GROUPING_TASK` pode enviar uma solicitação com a lista numerada completa e pistas opcionais sobre as alterações, sem os patches.

O modelo chama `submit_review_groups` uma vez para sugerir conjuntos de arquivos relacionados. O OCR define os grupos finais localmente. Por exemplo, dois conjuntos podem incluir a mesma definição de API, cada um com um arquivo diferente que a utiliza. Cada par de arquivos conta apenas uma vez, mesmo que apareça em várias sugestões. Se a solicitação falhar, o OCR executa o mesmo algoritmo sem as sugestões do modelo.

Quando o agrupamento é ambíguo, o OCR prioriza os pares de código-fonte e teste e de cabeçalho e implementação. Em seguida, considera referências diretas e possíveis relações entre declarações e chamadas alteradas. Para unir dois grupos, cada par formado por um arquivo de cada grupo deve ter evidência de uma relação direta ou aparecer na mesma sugestão. Dois consumidores da mesma API não precisam ser revisados juntos.

Se o número de linhas alteradas em cada grupo atingir `GROUPING_BUNDLE_LINE_THRESHOLD` (200 linhas por padrão), também é necessária pelo menos uma relação direta detectada localmente. `groupingAnalysis.validate` verifica o limite de dez arquivos por grupo e o orçamento de tokens do prompt renderizado.

Um único grupo é responsável pela revisão de cada arquivo. Com base nas relações que detecta localmente entre grupos, o OCR pode incluir até dois arquivos de outros grupos como contexto somente leitura. Esse bloco tem um limite de 800 tokens e não pode exceder 10% do orçamento do prompt. Se um patch for grande demais, o OCR inclui apenas o caminho, não um trecho do diff. Quando falta espaço, as fases de planejamento e revisão principal descartam esse bloco antes de remover as orientações do plano ou pular a revisão. Tanto o envio de comentários por `code_comment` quanto a realocação entre arquivos se limitam aos arquivos sob responsabilidade do grupo.

## Subtarefa por grupo: planejamento + principal {#per-group-subtask-plan-main}

Para cada grupo, o OCR dispara um sub-agente. Cada sub-agente roda na própria
goroutine, limitado por `--concurrency` (padrão **8**), e tem o próprio
buffer de mensagens do LLM.

Uma subtarefa tem até **duas fases**:

### Fase 1: planejamento (opcional) {#phase-1-plan-optional}

O planejamento da revisão vem desativado por padrão. Com `ocr review --plan`, o OCR decide se cada grupo precisa de planejamento. A opção vale apenas para esta execução.

### Fase 2: loop principal {#phase-2-main-loop}

O loop principal monta o prompt `MAIN_TASK` e conduz uma conversa com uso
de ferramentas com o modelo. O conjunto completo de ferramentas acrescenta **`task_done`**
e **`code_comment`** às referências de ferramentas da fase de planejamento; veja
[Ferramentas](../tools/) para o catálogo completo.

```
loop up to MAX_TOOL_REQUEST_TIMES (default 100):
    response = llm.complete(messages, tools)
    if response.toolCalls is empty:
        nudge model with "You did not successfully call any tools.
                          Please try again or use task_done if finished."
        continue
    for each call: execute → collect result
    if any call was task_done: break
    addNextMessage(...)              # may trigger compression
```

O loop tem cinco condições de saída:

1. `task_done` foi chamada.
2. `MAX_TOOL_REQUEST_TIMES` se esgotou.
3. 3 rodadas consecutivas não produziram resultados válidos de ferramentas
   (`maxConsecutiveEmptyRounds = 3`).
4. O contexto foi cancelado.
5. `addNextMessage` retornou false: a compressão não conseguiu trazer o
   buffer de mensagens de volta para baixo do limite de aviso.

Em todos os casos, as chamadas `code_comment` coletadas viram comentários da revisão.

### Rodadas de revisão {#review-rounds}

O loop principal não roda uma vez só, mas até `MAX_REVIEW_ROUNDS` vezes por
grupo, para melhorar a cobertura em grupos grandes. O número de rodadas é definido pelo
preset de `--effort`:

| `--effort` | Rodadas |
|---|---|
| `low` | 1 |
| `medium` (padrão) | 2 |
| `high` | 3 |

Cada rodada após a primeira roda de novo o `MAIN_TASK` com os apontamentos já
confirmados pelas rodadas anteriores injetados como `{{confirmed_comments}}`, e
**sem** o planejamento: um plano tende a funcionar como teto de cobertura depois que os
problemas óbvios são encontrados. As rodadas param antes quando uma rodada não traz apontamentos
novos, quando o limite de comentários confirmados é atingido ou quando o
orçamento agregado de tokens (`--max-tokens-budget`) se esgota.

## Compressão de memória {#memory-compression}

Um loop longo de uso de ferramentas acaba estourando a janela de contexto. O OCR
lida com isso com uma estratégia de **particionamento em três zonas**, acionada
pelo orçamento do prompt definido por `MAX_TOKENS = 200000`:

| Limite | Constante | Ação |
|---|---|---|
| 60 % de MAX_TOKENS | `tokenSoftThreshold` | Inicia uma compressão **assíncrona** em segundo plano; o loop atual continua sem interrupção. |
| 80 % de MAX_TOKENS | `tokenWarningThreshold` | Roda a compressão **de forma síncrona** antes de enviar a próxima requisição. |

> **`MAX_TOKENS` é um teto de *entrada*.** Ele limita o prompt (o
> orçamento da janela de contexto contra o qual o buffer de mensagens é comprimido) e
> nada mais. O limite de *saída* do modelo é um ajuste separado,
> `MAX_COMPLETION_TOKENS = 16384` (`Template.CompletionTokenLimit()`). Mantê-los separados
> significa que aumentar o teto do prompt com `--max-tokens` para um
> modelo de contexto grande nunca infla silenciosamente o orçamento de saída. Quando
> `MAX_COMPLETION_TOKENS` não está definido, `MAX_TOKENS` é usado como limite
> de saída, por compatibilidade.

Antes de selecionar as rodadas ativas, o OCR reserva espaço para o **resumo visível**:
no máximo o limite de completion configurado, a margem de 20% do contexto e o espaço
ao lado do prompt fixo e do invólucro do resumo. Alguns provedores contam os tokens
de raciocínio como saída também. Quando a própria requisição de compressão tem espaço abaixo do
limite de aviso de 80%, o OCR pode pedir um orçamento de geração maior (até o
limite de completion configurado) e pede ao modelo que mantenha o resumo final dentro
da reserva. O histórico reconstruído ainda precisa caber. Esses limites são independentes do
`--max-tokens-budget` agregado; definir esse orçamento como zero não
desativa a compressão de contexto.

### As três zonas {#the-three-zones}

```mermaid
flowchart LR
    subgraph messages["messages"]
        direction LR
        F["<b>frozen</b><br/>first 2 msgs<br/>(system +<br/>initial user)"]
        C["<b>compress</b><br/>summarized<br/>into one<br/>user msg"]
        A["<b>active</b><br/>K most recent<br/>complete<br/>rounds"]
    end
    F --- C --- A
```

Uma "rodada" é uma mensagem do assistente mais as mensagens de resultado de ferramentas que
vieram depois dela. `partitionMessages` percorre as rodadas a partir do fim, mantendo
quantas couberem estritamente abaixo de `(0.80 × MAX_TOKENS) - reservedTokens`.
A reserva inclui as duas primeiras mensagens (incluindo resumos
anteriores), a reserva do resumo visível e o invólucro dele. Tudo o que for
mais antigo vira a **zona comprimida**. Uma zona comprimida vazia deixa a
conversa inalterada. O orçamento inclui as instruções de nova tentativa entre
rodadas, e não só as mensagens do assistente e os resultados de ferramentas. Uma passagem em segundo plano
não resume toda a cauda ativa abaixo do limite de aviso. No limite de aviso ou
acima dele, até a rodada mais recente pode ser resumida se não couber
junto com o resumo reservado.

A zona comprimida é renderizada como XML e enviada ao modelo com o
prompt `MEMORY_COMPRESSION_TASK`; o resumo retornado é acrescentado à
mensagem original do usuário dentro de tags `<previous_review_summary>`.

Após a compressão: `messages = system + (original_user + summary) + active`.
A conversa reconstruída é conferida com a mesma estimativa local de tokens
e precisa ser menor que a original. Um template de compressão ausente, um
resumo vazio ou um resultado que não encolhe mantém o histórico original intacto.
Só um resumo visível é usado; o raciocínio sozinho nunca substitui o histórico.
Uma resposta cortada pelo limite de saída, um template de resumo inutilizável ou
um resultado reconstruído grande demais retorna um erro sem descartar nenhuma
mensagem original.

### Assíncrono vs. síncrono {#async-vs-sync}

O caminho assíncrono permite que o loop principal continue emitindo chamadas de ferramentas enquanto
a compressão roda em segundo plano; na próxima verificação de tokens, um
resumo pronto é aplicado via `tryApplyPendingCompression`. Se a
proporção ultrapassa o limite de aviso antes de o trabalho assíncrono terminar, o
loop espera e roda `runCompression` de forma síncrona. As mensagens acrescentadas
depois de um snapshot em segundo plano são mantidas quando o resumo dele é aplicado.
Se a conversa ainda não couber estritamente abaixo do limite local de
aviso, o loop para com `StopCompression`; ele não descarta silenciosamente
o histórico não comprimido. Essa estimativa não garante a capacidade
real da janela de contexto do provedor.

## Pipeline de processamento dos comentários {#comment-processing-pipeline}

Cada chamada de ferramenta `code_comment` produz um ou mais comentários brutos. Eles
passam por um **CommentWorkerPool** (um pool de goroutines de tamanho fixo), para que o
loop principal de uso de ferramentas nunca fique bloqueado pelo pós-processamento:

1. **Resolução de linhas** (no worker): `existing_code` é comparado com
   o diff usando um algoritmo de janela deslizante para calcular
   `start_line` / `end_line` precisos. Se a correspondência falha, ambos ficam em `0`; um
   intervalo de linhas `0` é o sinal implícito de um comentário "não ancorado" que o
   usuário precisa localizar manualmente (não há flag armazenada; quem
   consome verifica `start_line == 0`).
2. **Tarefa de relocalização** *(alternativa opcional)*: quando a resolução de linhas
   falha em um diff não trivial, o OCR roda o prompt `RE_LOCATION_TASK`
   pedindo ao modelo que ancore o trecho de novo. Útil para strings
   `existing_code` parafraseadas.
3. **Filtro da revisão**: depois que o loop principal termina (e o pool de workers
   esvazia), a chamada `REVIEW_FILTER_TASK` ao LLM examina os comentários
   coletados contra o diff e remove os que estão comprovadamente
   incorretos. Erros aqui são registrados e ignorados.
4. **Segunda passagem de resolução de linhas**: quando `Agent.Run` retorna, o
   comando de nível superior roda de novo `diff.ResolveLineNumbers` sobre o conjunto
   completo de comentários (veja `cmd/opencodereview/review_cmd.go`) para pegar
   comentários cujo `existing_code` abrange vários arquivos ou foi atualizado pela
   etapa de relocalização.
5. **Renderização**: em texto ou JSON, conforme o `--format`.

## Salvaguardas do orçamento de tokens {#token-budget-guards}

Antes mesmo de chamar o LLM, o OCR faz uma verificação para falhar cedo:

```go
tokenLimit := MaxTokens * 4 / 5     // 80 %
if countMessagesTokens(messages) > tokenLimit {
    record warning "token_threshold_exceeded"
    return nil      // skip this group
}
```

Isso pega diffs monstruosos (lock files gerados automaticamente, refatorações
que mexem em milhares de linhas) antes que custem uma requisição. O grupo pulado
é informado como aviso não fatal no stdout e acrescentado ao array
`warnings` do JSON.

Uma segunda verificação roda no `selectFiles`: se só o diff passa de
80 % de `MAX_TOKENS`, ele é filtrado antes mesmo do agrupamento e do despacho,
e informado como `too_large`. Uma terceira salvaguarda roda dentro do
agrupamento; veja `groupingAnalysis.validate` acima.

## O template e os marcadores {#the-template-placeholders}

`internal/config/template/task_template.json` contém **seis prompts**:

| Chave | Finalidade |
|---|---|
| `GROUPING_TASK` | Sugere relações entre os arquivos alterados. |
| `PLAN_TASK` | Fase de planejamento: produz um checklist. |
| `MAIN_TASK` | Loop principal da revisão: emite chamadas `code_comment`. |
| `MEMORY_COMPRESSION_TASK` | Resume a zona comprimida. |
| `REVIEW_FILTER_TASK` | Etapa após o loop que remove comentários comprovadamente incorretos. |
| `RE_LOCATION_TASK` | Ancora de novo um comentário cujo `existing_code` não pôde ser encontrado. |

Cada prompt é uma lista de referências `{role, prompt_file}` que apontam para
arquivos `.md` no diretório do template (por exemplo,
`{"role": "system", "prompt_file": "main_task_system.md"}`). No
carregamento, `resolveConversation` lê esses arquivos para mensagens
`{role, content}` em memória, e os marcadores do template são então resolvidos
por grupo:

| Marcador | Substituído por |
|---|---|
| `{{system_rule}}` | O conteúdo das regras resolvido pela cadeia de quatro camadas, mesclado entre os arquivos do grupo. |
| `{{change_files}}` | Status + caminho de cada arquivo alterado no PR *fora* deste grupo. |
| `{{related_changes}}` | Contexto opcional somente leitura de outros grupos, fora do escopo da revisão. |
| `{{diffs}}` | Os diffs do grupo, um elemento XML por arquivo. |
| `{{plan_guidance}}` | A saída da fase de planejamento, ou removido quando o planejamento é pulado ou nas rodadas 2+. |
| `{{confirmed_comments}}` | Apontamentos confirmados pelas rodadas de revisão anteriores (vazio na rodada 1). |
| `{{plan_tools}}` | Definições das ferramentas da fase de planejamento como texto simples (renderizadas por `formatToolDefs`), usadas no prompt de sistema do `PLAN_TASK`. |
| `{{requirement_background}}` | O contexto efetivo vindo de `--background` ou `--background-file` (o arquivo tem prioridade). |
| `{{current_system_date_time}}` | Horário local da execução, no formato `YYYY-MM-DD HH:MM` (sem segundos nem fuso horário). |
| `{{file_list}}` | Caminhos numerados, status e contagens `+/-`. As pistas opcionais incluem relações, nomes de símbolos e chaves de configuração, sem os valores. |
| `{{context}}` | (só na compressão) as mensagens renderizadas em XML a serem resumidas. |
| `{{path}}` | Chave do grupo (caminhos ordenados e unidos por vírgula), usada no `REVIEW_FILTER_TASK`. |
| `{{comments}}` | Comentários acumulados (JSON), usados no `REVIEW_FILTER_TASK`. |

A substituição dos marcadores fica em
[`agent.go`](https://github.com/alibaba/open-code-review/blob/main/internal/agent/agent.go).
O template em si não pode ser substituído pela CLI; para mudar os prompts, edite
[`task_template.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/template/task_template.json)
e recompile. As definições das ferramentas embutidas também ficam embutidas e não podem ser
substituídas em tempo de execução. Use regras de revisão e background para orientações do projeto,
ou MCP para contexto de negócio externo; veja [Ferramentas](../tools/#customizing-tools).

> **Atenção à sintaxe dos marcadores.** Todos os marcadores acima usam a
> sintaxe com chaves duplas `{{…}}`, *exceto* o `RE_LOCATION_TASK`, que
> substitui `{diff}`, `{existing_code}` e `{suggestion_content}`
> com chaves simples (veja `internal/diff/relocation.go`).

## Persistência {#persistence}

Toda revisão é gravada em disco como JSONL:

```
~/.opencodereview/sessions/<encoded-repo-path>/<session-id>.jsonl
```

O caminho do repositório **não** é codificado em base64; `encodeRepoPath` (em
`internal/session/persist.go`) substitui `/` e `\` por `-` e `:` por
`_`, para que o caminho seja seguro para o sistema de arquivos.

Cada linha é um evento: prompt enviado, resposta do LLM, chamada de ferramenta, resultado
de ferramenta, comentário emitido etc. A interface web (`ocr viewer`) lê esses
arquivos diretamente; não há banco de dados, só logs em que se acrescentam linhas. Veja
[Visualizador de sessões](../viewer/) para o tour pela interface e o esquema dos eventos.

## Telemetria {#telemetry}

Quando a telemetria está ativada, o agente emite três spans de pipeline
(`review.run` envolvendo o trabalho inteiro, `diff.parse` envolvendo o
carregamento do diff e um `subtask.execute.group.<group-key>` por grupo
revisado), além de um
span curto `event.<name>` em cada ponto de decisão (`plan.skipped`,
`token.threshold.exceeded`, `subtask.error`, …). No loop principal da revisão,
as requisições ao LLM e as chamadas de ferramentas emitem spans e também são registradas em métricas. O conteúdo
dos prompts e das respostas **nunca** é anexado à telemetria; a flag
`OCR_CONTENT_LOGGING` existe na configuração, mas hoje não tem efeito. Veja
[Telemetria](../telemetry/) para o esquema completo.

## O que *não* é automatizado {#what-s-not-automated}

Algumas decisões são manuais de propósito:

- **A descoberta do endpoint não tem alternativa.** Se a sua configuração + ambiente + arquivos rc
  não resultam em um trio `(URL, token, model)` completo, o OCR sai
  com código diferente de zero em vez de tentar adivinhar.
- **Falhas de sub-agentes são isoladas, não repetidas.** Um grupo que falha
  gera um aviso; os demais continuam. Novas tentativas são papel do
  pipeline de CI ao redor, e não do agente.
- **Os comentários se limitam aos arquivos do grupo.** Os arquivos de um grupo
  compartilham uma conversa com o LLM. O agente pode usar o contexto somente leitura
  de outros grupos ou consultar arquivos com `file_read_diff` e `code_search`.
  Nenhuma dessas opções amplia o conjunto de arquivos que o grupo pode comentar.

Essas escolhas mantêm a execução **determinística por grupo** e o custo
previsível.

## Mapa do código-fonte {#source-code-map}

Se quiser acompanhar pelo código:

| Assunto | Arquivo |
|---|---|
| Despacho dos comandos de nível superior | `cmd/opencodereview/main.go` |
| Interpretação das flags do `review` | `cmd/opencodereview/shared_flags.go` |
| Orquestração do agente | `internal/agent/` (agent.go, util.go) |
| Agrupamento semântico de arquivos | `internal/agent/grouping.go` |
| Loop de uso de ferramentas e compressão de memória | `internal/llmloop/` (loop.go, compression.go) |
| Presets de esforço | `internal/config/template/effort.go` |
| Filtro de arquivos / prévia | `internal/agent/selection.go`, `internal/agent/preview.go` |
| Carregamento do diff (modos do Git) | `internal/diff/git.go` |
| Cadeia de resolução de regras | `internal/config/rules/system_rules.go` |
| Registro e implementações das ferramentas | `internal/tool/` |
| Resolvedor do endpoint do LLM | `internal/llm/resolver.go` |
| Gravador do JSONL da sessão | `internal/session/persist.go` |
| Visualizador web | `internal/viewer/server.go` |

Veja [Como contribuir](../contributing/) para as instruções de build e testes.

## Veja também {#see-also}

- [Ferramentas](../tools/): as seis ferramentas que o loop do agente chama.
- [Regras de revisão](../review-rules/): como o texto da regra de cada arquivo é resolvido.
- [Visualizador de sessões](../viewer/): inspecione as transcrições que este pipeline grava.
