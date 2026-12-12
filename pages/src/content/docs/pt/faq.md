---
title: Perguntas frequentes
sidebar:
  order: 14
---

Erros comuns, surpresas e perguntas do tipo "era para fazer isso mesmo?".
Se o seu problema não estiver aqui, abra uma
[issue no GitHub](https://github.com/alibaba/open-code-review/issues) com
os passos que você executou e a saída completa.

## Configuração e inicialização {#configuration-startup}

### `no valid LLM endpoint configured` {#no-valid-llm-endpoint-configured}

```
no valid LLM endpoint configured; one of OCR_LLM_URL/OCR_LLM_TOKEN/OCR_LLM_MODEL,
~/.opencodereview/config.json, or ANTHROPIC_BASE_URL/ANTHROPIC_AUTH_TOKEN/
ANTHROPIC_MODEL must be set
```

O OCR percorreu toda a cadeia de resolução do endpoint ([Configuração](../configuration/#reuse-existing-environment-variables))
e não encontrou um trio `(URL, token, model)` completo. Você pode:

- Rodar `ocr config set llm.url …` / `llm.auth_token …` / `llm.model …`
  para preencher `~/.opencodereview/config.json`, **ou**
- Exportar `OCR_LLM_URL` / `OCR_LLM_TOKEN` / `OCR_LLM_MODEL`, **ou**
- Exportar `ANTHROPIC_BASE_URL` / `ANTHROPIC_AUTH_TOKEN` /
  `ANTHROPIC_MODEL`, se você já usa o Claude Code.

Depois, rode `ocr llm test` para verificar a conectividade antes de tentar a revisão de novo.

### `ocr llm test` mostra a origem errada {#ocr-llm-test-shows-the-wrong-source}

O OCR usa o **primeiro** trio completo, e não o último. Então, se o seu
arquivo de configuração tem as três chaves llm.*, as variáveis de ambiente são ignoradas. Para
que o ambiente prevaleça, apague as chaves da configuração (remova o arquivo com `rm` ou
edite à mão) ou use `ocr config set` para trocar para os novos valores.

### 401 / 403 no `ocr llm test` {#401-403-from-ocr-llm-test}

O token não tem o escopo necessário, expirou ou é de outro fornecedor. A Anthropic e a
OpenAI usam cabeçalhos de autenticação e formatos de URL diferentes; confira se
`llm.use_anthropic` corresponde à URL que você está usando:

- Anthropic: a URL termina em `/v1/messages`, `use_anthropic=true`.
- OpenAI / compatível com OpenAI: a URL termina em `/v1/chat/completions`,
  `use_anthropic=false`.

### `not a git repository` {#not-a-git-repository}

O `ocr review` executa `git diff` (e `git ls-files` para arquivos não rastreados)
no diretório atual. Se você não estiver dentro de uma working tree do Git,
ele encerra logo. Entre em um repositório com `cd` ou passe `--repo /path/to/repo`.

### "No tool calls parsed" (modelos locais / Ollama) {#no-tool-calls-parsed-local-models-ollama}

```
[ocr] No tool calls parsed for src/foo.go, retrying...
[ocr] Max tool requests reached for src/foo.go.
```

Se toda revisão fica repetindo tentativas com `No tool calls parsed` e termina
com "Max tool requests reached" e zero comentários, o problema é o modelo, e não a
configuração. O OCR conduz a revisão inteiramente por chamadas de
ferramentas, então **o modelo precisa suportar chamada de ferramentas nativa (function
calling)**. Um modelo que apenas *descreve* chamadas de ferramentas no texto da
saída (ou dentro de blocos `<think>`) nunca vai funcionar com o OCR, por mais
que o prompt seja ajustado; o `deepseek-r1` é um exemplo comum. Modelos
com suporte nativo a ferramentas, como o `qwen3`, funcionam bem. No Ollama, escolha
entre os modelos marcados com suporte a ferramentas:
<https://ollama.com/search?c=tools>.

Verifique um modelo local diretamente, sem o OCR no meio:

```bash
curl http://127.0.0.1:11434/v1/chat/completions -H "Content-Type: application/json" -d '{
  "model": "qwen3:32b",
  "messages": [{"role": "user", "content": "The code below has a bug, use the report_bug tool to report it.\n\nfunc add(a, b int) int {\n  return a - b\n}"}],
  "tools": [{"type": "function", "function": {"name": "report_bug", "description": "Report a bug in the code",
    "parameters": {"type": "object", "properties": {"line": {"type": "integer"}, "description": {"type": "string"}}, "required": ["description"]}}}]
}'
```

Passou: a resposta contém um array estruturado `tool_calls` com
`report_bug`. Falhou: a "chamada" aparece como texto dentro de `content`.

Se o modelo *suporta* ferramentas, mas as respostas são lentas no hardware
local, aumente o timeout do LLM; veja
[Timeouts](../configuration/#timeouts).

## Filtragem e regras {#filtering-rules}

### Meu arquivo não está sendo revisado {#my-file-isn-t-being-reviewed}

Rode `ocr review --preview` (sem custo de LLM). A saída mostra o **motivo**
pelo qual cada arquivo candidato foi mantido ou descartado. Arquivos em diretórios de provider,
como `vendor/` e `node_modules/`, são resumidos em uma única linha no
terminal; `ocr review --preview --format json` continua listando todas as entradas:

```
src/foo.go              modified
src/foo_test.go         modified  (excluded: user_exclude)
imgs/logo.png           binary    (excluded: unsupported_ext)
3 file(s) in provider directories (node_modules/) — not reviewable
```

Os motivos de exclusão correspondem às etapas do
[filtro de arquivos](../review-rules/#how-files-are-filtered):

| Motivo | Solução |
|---|---|
| `binary` | Nada a fazer: arquivos binários não têm texto para revisar. |
| `secret_exclude` | Nada a fazer: caminhos de credenciais como `.env`, `id_rsa` e `.netrc` nunca são revisáveis, mesmo quando incluídos. |
| `user_exclude` | Remova o padrão da sua lista `exclude`. |
| `unsupported_ext` | Adicione a extensão à sua lista `include` para contornar a lista de permissões. |
| `default_path` | Adicione o arquivo a `include`; isso substitui os padrões de exclusão de arquivos de teste embutidos. |
| `provider_directory` | Nada a fazer: diretórios de provider como `vendor/` e `node_modules/` nunca são revisáveis, mesmo quando incluídos. |
| `gitignore` | O `.gitignore` do seu repositório corresponde ao arquivo, e uma regra `include` não consegue substituí-lo. Remova ou restrinja o padrão se o arquivo deve ser revisado. Em revisões de commit e de intervalo, arquivos rastreados também são comparados, então um arquivo commitado antes de a regra ser adicionada continua excluído. Revisões do workspace não aplicam o `.gitignore` a alterações rastreadas. |
| `deleted` | Nada a fazer: não há conteúdo novo para revisar. |
| `too_large` | Só o diff já passa de 80% de `max_tokens`. Aumente `--max-tokens` (ou o `max_tokens` salvo) ou divida a alteração em commits menores. |

### Minha regra personalizada não está sendo aplicada {#my-custom-rule-isn-t-firing}

Rode `ocr rules check <file-path>`. Ele mostra a **camada** e o
**padrão glob** correspondentes, de ponta a ponta:

```
File: src/api/UserHandler.go
Source: Project (.opencodereview/rule.json)
Pattern: src/api/**/*.go
Rule: …
```

Se a camada estiver errada (por exemplo, mostrando "System built-in" quando você esperava
a regra do seu projeto), o mais provável é que a **ordem de declaração** importe: o
primeiro padrão que corresponde vence. Mova a regra mais específica para antes no
array `rules` ou corrija o glob.

### A expansão de chaves não funciona {#brace-expansion-isn-t-working}

O `bmatcuk/doublestar/v4` suporta chaves como `{ts,tsx}`. Se elas não estão
correspondendo, procure espaços sobrando: `{ts, tsx}` com espaço deixa de
corresponder a `tsx` sem aviso.

## Revisões {#reviews}

### Um arquivo aparece com zero comentários; ele foi mesmo revisado? {#a-file-shows-zero-comments-was-it-actually-reviewed}

Abra o [Visualizador de sessões](../viewer/) (`ocr viewer`), encontre a sessão
e olhe a faixa `main_task` do grupo que contém o arquivo
(os grupos são identificados pelos caminhos dos arquivos, então um arquivo revisado sozinho
aparece sob o próprio caminho):

- Há chamadas de ferramentas + termina em `task_done` → revisado sem problemas.
- Há chamadas de ferramentas + termina no meio do loop → procure um card de erro.
- Nenhum card de `main_task` → o arquivo foi filtrado antes da revisão;
  veja [Filtragem e regras](#filtering--rules) acima.

### Comentários com `start_line: 0` e `end_line: 0` {#comments-have-startline-0-and-endline-0}

O OCR não conseguiu ancorar o comentário em uma linha precisa do diff. Duas
causas comuns:

- O modelo parafraseou `existing_code` em vez de copiá-lo literalmente
  do diff. O modelo é instruído a não fazer isso, mas às vezes faz.
- O diff tinha uma formatação incomum (CRLF, mistura de tabs/espaços) que quebrou
  a correspondência por janela deslizante.

O comentário continua válido; só não foi posicionado automaticamente. A maioria
das integrações com agentes (a SKILL, o plugin do Claude Code) lê o campo
`existing_code` e localiza o trecho no arquivo por conta própria.

### Limite de tokens excedido {#token-threshold-exceeded}

```
[ocr] WARNING: prompt tokens (240000) exceed 80% of max_tokens(200000) [round 1] for group "src/big.sql"
```

O prompt inicial daquele grupo (regra + diffs + lista de arquivos alterados) já
passava de 80 % de `MAX_TOKENS = 200000` antes mesmo de o modelo
responder. O OCR pula o grupo e continua; isso também aparece em
`warnings` no modo JSON.

O `MAX_TOKENS` é apenas o teto do **prompt**. A saída do modelo é limitada
separadamente por `MAX_COMPLETION_TOKENS` (`16384`), então este aviso
sempre se refere ao tamanho da entrada.

Como contornar:

- Adicione o arquivo à sua lista `exclude` se ele for gerado automaticamente.
- Divida uma refatoração grande em commits menores.
- Use o modo `--commit` para uma série de commits pequenos, em vez de
  revisar todos de uma vez pelo modo workspace.

### A fase de planejamento demorou muito e o arquivo é pequeno {#plan-phase-took-forever-and-the-file-is-small}

Rode `ocr review --preview` primeiro. A fase de planejamento roda quando **qualquer um** dos
limites é ultrapassado:

- O maior arquivo do grupo alterou pelo menos
  `PLAN_MODE_LINE_THRESHOLD` linhas (padrão **50**), **ou**
- O grupo tem 2+ arquivos e a soma de `lines.changed` deles chega a
  `PLAN_MODE_GROUP_LINE_THRESHOLD` (padrão **100**).

Então um arquivo pequeno ainda pode passar pelo planejamento se foi agrupado com outras
alterações que, somadas, chegam ao limite. Isso é intencional: diffs grandes ou amplos se beneficiam
de uma etapa de planejamento. Um diff menor pode ficar abaixo dos dois limites.
O planejamento da revisão é controlado pelo template embutido, e não por uma substituição de ferramenta;
mudar esse comportamento central exige alterar o código-fonte e recompilar.

### "Max tool requests reached" {#max-tool-requests-reached}

```
[ocr] Max tool requests reached for src/foo.go.
```

O modelo gastou todas as 100 (`MAX_TOOL_REQUEST_TIMES`) rodadas de uso de ferramentas
sem chamar `task_done`. Os comentários emitidos até ali
continuam sendo coletados e exibidos. Se isso acontece na maioria dos grupos, o problema
costuma ser um destes:

- O modelo não segue bem a instrução "chame `task_done` ao terminar".
  Troque por um modelo mais forte (por exemplo, Claude Opus).
- Uma ferramenta continua dando erro e o modelo continua tentando de novo. Olhe o
  JSONL da sessão: se o mesmo resultado de ferramenta se repete, é isso.
- O grupo é de fato grande ou pesado em contexto, e 100 rodadas não
  bastam. Aumente o limite com `--max-tools <n>` (por exemplo, `--max-tools
  150`). Um valor positivo resolvido define o limite exatamente; valores de 1 a 49
  são elevados para `50`, e `0` mantém o padrão do template, `100`.
- O modelo não suporta chamada de ferramentas nativa (comum em
  modelos locais); veja
  ["No tool calls parsed" (modelos locais / Ollama)](#no-tool-calls-parsed-local-models-ollama).

### Alguns sub-agentes falham; por que o código de saída é diferente de zero? {#some-sub-agents-fail-why-is-the-exit-code-non-zero}

O OCR isola as falhas por grupo e ainda publica os apontamentos dos grupos
concluídos. Ainda assim, falhas operacionais como timeouts, erros do provedor e configuração
incorreta fazem o comando sair com código diferente de zero, mesmo quando os grupos
irmãos tiveram sucesso, para que o CI detecte cobertura incompleta. Uma revisão parcial causada
apenas pelos limites de orçamento configurados continua saindo com sucesso. Confira
`manifest.coverage.failed` e `warnings` no modo JSON, ou o resumo em texto, para
ver quais grupos falharam e se a execução pode ser retomada.

### A execução no CI é muito mais lenta que a local {#ci-run-is-much-slower-than-local}

Os dois suspeitos de sempre:

- **Limites de taxa do modelo**: sob throttling, o cliente do LLM espera
  e tenta de novo. Reduza `--concurrency` (por exemplo, para `4`) para não atingir
  o limite.
- **Cache frio**: se o seu provedor suporta cache de prompt, a primeira
  execução após um deploy não se beneficia dele. As execuções seguintes na
  mesma janela são mais rápidas.

## Saída e integração {#output-integration}

### `--audience agent` ainda mostra linhas de progresso {#audience-agent-still-has-progress-lines}

Confira se o que você está vendo não é o **stderr**. Às vezes, mensagens de progresso
vão para o stderr (avisos, erros). O stdout limpo que o `--audience
agent` garante é *fácil de interpretar por parsers*; para suprimir tudo,
redirecione: `ocr review --audience agent 2>/dev/null`.

### A saída JSON é `{ "files_reviewed": 0, "comments": [] }` {#json-output-is-filesreviewed-0-comments}

Nada era elegível para revisão. `files_reviewed` não é um campo de
nível superior: ele fica em `summary`, onde vale `0` neste caso, enquanto
`comments` é o `[]` de nível superior. O mesmo objeto traz
`"status": "skipped"`, `"message": "Review skipped: no items were
selected."` e um `manifest` cujo `terminal_state` é `"skipped"`, com
`coverage.selected` vazio. Os arquivos que a etapa de seleção deixou de fora são
listados em `coverage.excluded`, cada um com o seu `exclude_reason`.

Uma revisão que examinou arquivos e não encontrou nada também retorna **um objeto
JSON com `comments: []`**: `summary.files_reviewed` conta os arquivos
efetivamente revisados, `status` é `"complete"` e `message` diz
`"Review complete: 0 finding(s) across N selected item(s)."`. Os campos
opcionais de nível superior podem variar entre execuções, então não diferencie esses
estados pelo formato do objeto nem pela presença de uma chave opcional. Na
saída de revisão com manifesto, use `summary.files_reviewed` ou
`manifest.terminal_state`. Quem consome a saída ainda precisa tolerar a ausência de
`summary` e de `manifest` no caminho sem manifesto descrito
abaixo. O `review --format json` sempre grava exatamente um objeto JSON no
stdout, nunca um array solto.

`terminal_state: "complete"` significa completo em relação ao conjunto selecionado, e não
que todo arquivo alterado foi revisado. Um arquivo que a etapa de seleção deixou de fora
(extensão não suportada, regras de caminho, caminhos de segredos embutidos, binário,
removido ou acima do limite de tamanho por arquivo) é registrado em
`manifest.coverage.excluded` com o mesmo `exclude_reason` que o
`--preview` mostra, e nunca torna uma execução `partial`. A lista cobre
apenas os arquivos que chegaram à seleção. O que o provider de diff descarta antes
não aparece nela: alterações em diretórios que ele sempre ignora, como
`vendor/` ou `node_modules/`, arquivos não rastreados que o `.gitignore` ignora
e, ao revisar um commit ou um intervalo, qualquer alteração que corresponda ao
`.gitignore`.

O caminho sem manifesto e sem arquivos é mais enxuto: ele omite `summary` e
`manifest`, mas continua informando `"status": "skipped"`, `"message": "No
supported files changed."` e `"comments": []`. `tool_calls` está sempre
presente. O `ocr scan` nunca tem manifesto; quando a verificação de ausência de arquivos
se aplica, ele usa esse caminho. O `ocr review` também pode chegar a esse caminho quando
a construção do manifesto falha e a verificação de ausência de arquivos se aplica. Metadados
opcionais como `llm` ou `trace_id` podem estar presentes.

### Onde ficam os JSONLs das sessões? {#where-do-session-jsonls-live}

```
~/.opencodereview/sessions/<path-encoded-repo-path>/<session-id>.jsonl
```

O caminho do repositório é codificado substituindo `/` e `\` por `-` e `:` por
`_` (por exemplo, `/Users/foo/my-repo` → `Users-foo-my-repo`). Navegue pelas sessões
com `ocr viewer`. Apague o diretório para limpar o histórico; o OCR recria
o caminho codificado na próxima execução.

## Desempenho e custo {#performance-cost}

### Como sei quanto custa cada token? {#how-can-i-tell-what-tokens-cost-what}

Ative a telemetria:

```bash
ocr config set telemetry.enabled true
ocr config set telemetry.exporter console
ocr review
```

No loop principal da revisão, as chamadas ao LLM geram spans `llm.request` e
também são registradas como métricas. Acompanhe `ocr.llm.tokens_used` (counter, com as labels `model` +
`type`), `ocr.llm.requests_total` (counter, com as labels `model` +
`status`) e `ocr.llm.request_duration_seconds` (histogram, com a label
`model`). O exportador console mostra esses agregados na própria saída. Para
dashboards, troque para o exportador OTLP e envie para a sua stack de
métricas; veja [Telemetria](../telemetry/).

### Por que minhas revisões estão tão caras? {#why-are-my-reviews-so-expensive}

As alavancas mais comuns:

- O preset de esforço controla quantas rodadas de revisão cada grupo recebe:
  `low` = 1, `medium` (o padrão) = 2, `high` = 3. O custo cresce mais ou menos
  com o número de rodadas, então `--round-effort low` é a maior alavanca individual se
  você quer uma execução mais barata; `--round-effort high` é a mais cara.
- A fase de planejamento é ativada para grupos cujo maior arquivo tem ≥ 50 linhas, ou cujos
  2+ arquivos somam ≥ 100 linhas. Ela custa uma chamada extra ao LLM por grupo, então
  **aumentar** esses limites é o que barateia uma execução; reduzi-los
  manda mais grupos para o planejamento e custa mais. Os dois não
  se comportam igual em zero. `PLAN_MODE_LINE_THRESHOLD` em `0` ou abaixo significa
  *sempre planejar*, a configuração mais cara disponível, enquanto
  `PLAN_MODE_GROUP_LINE_THRESHOLD` em `0` desliga a verificação por grupo. Isso
  pode economizar a chamada de planejamento quando a verificação por grupo seria o único
  gatilho. Veja "A fase de planejamento demorou muito e o arquivo é pequeno" acima para
  as regras de ativação.
- `MAX_TOOL_REQUEST_TIMES = 100` é generoso. Um modelo que usa todas as
  rodadas produz uma conversa mais longa (mais tokens) do que um que
  termina em 3 rodadas. Modelos mais fortes tendem a terminar mais rápido.
  Por outro lado, se você o aumentou com `--max-tools` para combater o "max tool
  requests reached", espere que o custo por grupo cresça de forma mais ou menos linear.
- A compressão de memória também é uma chamada ao LLM. Subtarefas longas pagam pelas
  rodadas de compressão além das rodadas de revisão.
- O agrupamento semântico acrescenta uma pequena chamada ao LLM por execução. Ele só vê
  metadados dos arquivos (caminhos, status, contagem de inserções/remoções), nunca o conteúdo
  do diff; por isso é barato, e normalmente se paga ao revisar
  arquivos relacionados juntos, em vez de um por vez.

### Como reduzo as chamadas ao LLM? {#how-do-i-reduce-llm-calls}

- Adicione uma lista `include` para que o OCR não revise arquivos que não
  interessam.
- Use um `--concurrency` menor se a sua conta tem preços por pico de uso.
- Passe `--background`: um contexto melhor logo de início às vezes permite que o
  modelo termine sem idas e voltas de `file_read` / `code_search`.

## Privacidade e segurança {#privacy-security}

### O OCR envia meu código para algum lugar? {#does-ocr-send-my-code-anywhere}

O OCR envia os seus **diffs** (e, opcionalmente, trechos lidos por ferramentas) para o
endpoint de LLM que você configurou. Nada mais sai da sua máquina:
os JSONLs das sessões e os arquivos de regras ficam apenas no seu computador.

Se a telemetria estiver ativada, a flag `content_logging` passa pela
camada de configuração, mas hoje **não** controla nenhum trecho de código; o conteúdo dos prompts e
das respostas nunca é exportado para o seu coletor, seja qual for o valor da
flag. Considere-a reservada. Deixe-a como `false` em produção. Veja
[Telemetria](../telemetry/#content-logging) para mais detalhes.

### Posso ocultar segredos antes de enviá-los ao LLM? {#can-i-redact-secrets-before-they-re-sent-to-the-llm}

Não há suporte embutido. O fluxo recomendado:

1. Não faça commit de segredos no seu repositório (a regra de sempre).
2. Adicione a `exclude` os arquivos que sabidamente contêm material de hash.
3. Use filtros de `git diff --no-textconv` ou ocultação em pre-commit para manter
   segredos fora dos diffs.

Um recurso de "regra de ocultação" está no roadmap; acompanhe
[o issue tracker](https://github.com/alibaba/open-code-review/issues).

## Diversos {#misc}

### Onde fica o changelog? {#where-s-the-changelog}

[GitHub Releases](https://github.com/alibaba/open-code-review/releases):
cada release tem notas geradas a partir dos Conventional Commits.

### O OCR suporta outros VCS além do Git? {#does-ocr-support-non-git-vcs}

Não. Os providers de diff chamam o `git`. SVN / Mercurial / etc. precisariam
de novos providers; há uma issue aberta para suporte ao Hg
[aqui](https://github.com/alibaba/open-code-review/issues).

### Por que o binário se chama `opencodereview`, mas a CLI é `ocr`? {#why-is-the-binary-called-opencodereview-but-the-cli-is-ocr}

O binário estático publicado nos releases leva o nome do projeto
(`opencodereview`); o wrapper NPM o instala como `ocr` por
praticidade. Se você compila a partir do código-fonte, obtém `dist/opencodereview`
(`dist/opencodereview.exe` no Windows);
copie-o como `ocr` para um diretório do seu `$PATH`.

### Como desinstalo? {#how-do-i-uninstall}

```bash
npm uninstall -g @alibaba-group/open-code-review        # NPM install
sudo rm /usr/local/bin/ocr                              # binary install
rm -rf ~/.opencodereview                                # all state
```

O OCR não grava nada fora de `~/.opencodereview` (além do binário
baixado pelo NPM), então remover esse diretório apaga o histórico, a configuração
e as regras por usuário.

## Veja também {#see-also}

- [Configuração](../configuration/): resolução do endpoint do LLM e chaves de configuração.
- [Regras de revisão](../review-rules/): o filtro de arquivos e a cadeia de resolução de regras.
- [Visualizador de sessões](../viewer/): inspecione sessões de revisão anteriores.
- [Telemetria](../telemetry/): uso de tokens e métricas do LLM.
