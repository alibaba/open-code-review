---
title: Visualizador de sessões
sidebar:
  order: 10
---

O `ocr viewer` é um pequeno servidor HTTP embutido que mostra sessões de revisão
anteriores em uma interface própria para o navegador. Sem dependências externas: as sessões
são lidas diretamente dos arquivos JSONL que o OCR grava em disco a cada
revisão.

## Iniciando {#launching}

```bash
ocr viewer                       # start and open the browser
ocr viewer --addr :3000          # bind to all interfaces on port 3000
ocr viewer --addr 0.0.0.0:8080   # bind on all interfaces
ocr viewer --open=never          # just print the URL
ocr viewer --open=always         # force it when auto declines (piped output, WSL)
```

O endereço padrão é `localhost:5483`. O servidor fica em primeiro plano;
`Ctrl+C` o encerra. As sessões são lidas sob demanda de
`~/.opencodereview/sessions/` a cada requisição, então uma revisão rodando em
outro terminal aparece assim que o arquivo JSONL dela é criado.

> **Proteção contra DNS rebinding.** O visualizador confere o cabeçalho `Host`
> com uma lista de permissões de loopback (`localhost`, `127.0.0.1`, `::1`). Um
> host de bind concreto (por exemplo, `--addr 192.168.1.10:5483`) é adicionado
> automaticamente, mas binds **curinga** (`:3000`, `0.0.0.0`, `::`) não
> são; acessar a interface por um IP ou hostname da rede local retorna, então,
> `forbidden host`. Para expor um bind curinga, defina
> `OCR_VIEWER_ALLOWED_HOSTS` com uma lista separada por vírgulas de hostnames
> permitidos (por exemplo, `OCR_VIEWER_ALLOWED_HOSTS=box.local,192.168.1.10`).

## Abrindo o navegador {#opening-the-browser}

O `ocr viewer` abre a URL no seu navegador padrão assim que o servidor começa a
escutar. O `--open` controla isso e aceita os mesmos três valores do `--color`
global:

| Valor | Comportamento |
|---|---|
| `auto` (padrão) | Abre só onde é provável que funcione; veja abaixo. |
| `always` | Abre sempre. Use quando o `auto` se recusa, mas um navegador está de fato acessível: saída redirecionada por pipe ou WSL sem display. |
| `never` | Mostra a URL e não faz mais nada. |

No modo `auto`, o navegador **não** é aberto quando:

- o stdout não é um terminal: a saída está em um pipe ou redirecionada;
- `SSH_CONNECTION` está definida **e** nenhum display é encaminhado: um host remoto
  sem onde abrir. `ssh -X` e `ssh -Y` definem `DISPLAY`, então não são
  bloqueados;
- no Linux, `DISPLAY` e `WAYLAND_DISPLAY` estão ambas vazias: não há servidor de display.

O motivo é acrescentado à linha de "pronto", para que uma abertura automática
suprimida de propósito nunca pareça uma falha:

```
Viewer ready: http://localhost:5483 (browser not opened: no DISPLAY or WAYLAND_DISPLAY)
```

No Unix, `$BROWSER` é tentada primeiro: uma lista de comandos separados por dois-pontos, cada
um contendo um marcador `%s` para a URL ou recebendo-a como último
argumento. Caso contrário, roda o padrão da plataforma: `open` no macOS, `xdg-open` no
Linux e nos BSDs, `rundll32` no Windows. Não conseguir abrir um navegador gera um
aviso no stderr e nunca é fatal; o servidor continua funcionando de qualquer forma.

## Quatro páginas {#four-pages}

O visualizador tem quatro URLs:

| URL | O que você vê |
|---|---|
| `/` | Lista de todos os repositórios que têm sessões em disco. |
| `/r/{repo}` | Lista das sessões de um repositório, da mais recente para a mais antiga. |
| `/r/{repo}/{sessionID}` | Todos os detalhes de uma sessão. |
| `/r/{repo}/compare` | Duas sessões de um repositório, comparadas. |

`{repo}` é uma string codificada a partir do caminho (os separadores `/` e `\` viram
`-` e os dois-pontos viram `_`, a mesma codificação usada para nomear os
diretórios em disco). Normalmente você não digita isso; você navega clicando.

### `/`: lista de repositórios {#repository-list}

Para cada repositório com pelo menos uma sessão, você vê o caminho do repositório, o
total de sessões, o horário da atividade mais recente e um link `Check`
para as sessões dele. A caixa de pesquisa filtra a lista pelo caminho do repositório, e
cabem dez repositórios por página; o paginador no canto inferior direito navega
entre as páginas.

### `/r/{repo}`: lista de sessões de um repositório {#r-repo-session-list-for-one-repo}

Para cada sessão: o ID (um UUID), o nome da branch (quando o OCR conseguiu
detectá-lo), o modo de revisão, o modelo, a quantidade de arquivos, a duração, o horário
de início e um link `Check` para a sessão imediatamente anterior. Cabem dez sessões
por página; o paginador no canto inferior direito navega entre as páginas.

### `/r/{repo}/{sessionID}`: detalhes da sessão {#r-repo-sessionid-session-detail}

A página de detalhes é a mais interessante. Ela mostra:

1. **Cabeçalho**: diretório de trabalho, branch, modo de revisão, intervalo do diff ou
   commit, e modelo. Quando uma sessão inclui uma Analysis, esse contexto fica
   acima das abas **Review** e **Analysis**. O status da revisão, a quantidade
   de arquivos e a duração aparecem no topo da aba **Review**, e não no
   cabeçalho compartilhado.
2. **Grupo de arquivos**: um bloco por grupo revisado. Os arquivos são agrupados
   semanticamente antes da revisão, então um bloco pode cobrir vários arquivos
   relacionados; o título dele é a lista de caminhos do grupo. Dentro de cada grupo há cinco
   faixas de "tipo de tarefa":

| Tipo de tarefa | Quando aparece |
|---|---|
| `plan_task` | O OCR executou o planejamento para este grupo. Mesmo com `--plan`, os grupos que pulam essa etapa não exibem `plan_task`. |
| `main_task` | Em todos os grupos. O loop principal da revisão: uma passagem por rodada de revisão. |
| `review_filter_task` | A etapa de filtragem dos comentários após a revisão rodou para este grupo. |
| `memory_compression_task` | As zonas ativa+comprimida passaram de 60 % / 80 % do orçamento. |
| `re_location_task` | Um `code_comment` não pôde ser ancorado e a relocalização alternativa rodou. |

Cada faixa é uma tira horizontal de **cards de tarefa**, um por ida e volta
ao LLM. Os cards têm cores por tipo de tarefa, para você ver de relance quais
fases dominaram a execução.

As listas mais longas desta página (**File breakdown**, **Files Reviewed**,
**Session Tasks** e **Conversations**) mostram vinte itens por página.
O paginador fica oculto enquanto a seção cabe em uma única página.

### `/r/{repo}/compare`: comparar duas sessões {#r-repo-compare-compare-two-sessions}

Os mesmos quatro grupos que o `ocr session compare` mostra, renderizados como uma página.
A coluna **Action** da lista de sessões tem um link `Check`: cada linha
abre uma comparação com a sessão imediatamente anterior, então a linha mais recente
mostra o que mudou desde a execução anterior. A linha mais antiga mostra `-`,
por não ter uma execução anterior para comparar.

Os apontamentos são separados em quatro grupos:

| Grupo | Significado |
|---|---|
| New | Só a execução mais recente o relatou. |
| Persisting | As duas execuções o relataram. |
| Resolved | Só a execução anterior o relatou, e a execução mais recente revisou aquele arquivo. |
| Not reviewed | Só a execução anterior o relatou, e a execução mais recente nunca olhou aquele arquivo. Ninguém o verificou de novo, então ele não está resolvido. |

Há uma diferença na página: a CLI omite um grupo que ficou
vazio, enquanto a página sempre mostra os quatro. `Resolved (0)` é uma
resposta, e uma seção que sumisse sem aviso pareceria uma página
quebrada.

Cada grupo mostra vinte apontamentos por página; o paginador fica oculto
quando o grupo cabe em uma única página.

Uma execução antiga o bastante para ser anterior aos manifestos de execução não registrou cobertura, então
todo apontamento sem correspondência vindo dela cai em Resolved, e não em Not
reviewed.

Para comparar qualquer outro par, edite a query string:
`/r/{repo}/compare?before=<older session id>&after=<newer session id>`.
Os dois IDs precisam pertencer ao repositório da URL.

Se as duas execuções usaram modos de revisão diferentes, a página mostra o mesmo
aviso do `ocr session compare`: elas podem não ter olhado os mesmos
arquivos, então os grupos não são diretamente comparáveis.

## O que há em um card de tarefa {#what-s-in-a-task-card}

Clique em um card de tarefa para expandi-lo. Cada card tem:

- uma **linha de cabeçalho**: o número da requisição, um selo do modelo, um selo de tokens
  (`P:` prompt / `C:` completion, mais `CR:` / `CW:` de leitura/escrita em cache
  quando houver), um selo de duração e um selo de erro quando a rodada
  falhou;
- **Response**: a resposta bruta do assistente, incluindo eventuais blocos de raciocínio /
  `thinking`;
- **Tool calls**: cada chamada de ferramenta, com os argumentos e o resultado
  retornado (recolhível).

A lista completa de mensagens enviada ao modelo e as definições de ferramentas
em uso **não** são exibidas no card; se você precisar delas,
inspecione diretamente a transcrição JSONL (o campo `messages` dos
registros `llm_request` de tarefas grouping; as demais tarefas usam
`message_refs` + registros `message_blob`).

## Comentários da revisão {#review-comments}

Abaixo das faixas de tarefas, a página da sessão lista todos os apontamentos que a revisão
produziu como **cards de comentário**, agrupados por arquivo, mostrando o texto do
comentário, o código existente/sugerido quando houver e selos de severidade/categoria.
Os chips da barra de filtros restringem a lista por severidade ou categoria.
Cabem vinte comentários por página; o paginador fica oculto quando há
só uma. Mudar um filtro de severidade ou de categoria volta para a página 1;
marcar um apontamento, alternar **Hide marked** ou limpar as marcações mantém
a página atual quando ela ainda existe.

### Marcando os apontamentos enquanto você os corrige {#marking-findings-as-you-fix-them}

Cada card tem três botões, **Fixed** / **Ignored** /
**Clear**, que definem uma marcação por comentário:

- As marcações são mutuamente exclusivas: definir uma substitui a outra, e
  **Clear** a remove. O estado atual aparece como um chip colorido no
  card.
- **Hide marked** (ativado por padrão e lembrado por navegador) tira do caminho os
  cards marcados enquanto você trabalha no que falta. A barra de ferramentas
  conta quantos estão marcados e ocultos; desative a opção quando quiser
  para ver tudo de novo.
- **Clear all marks** zera a sessão inteira de uma vez.

As marcações são estado do visualizador, e não dados da revisão; o visualizador em si continua
somente leitura:

- Elas ficam no `localStorage` do seu navegador, restritas à
  página da sessão. Nada é gravado ao lado do JSONL da sessão, e
  o visualizador não expõe nenhuma API de escrita.
- As marcações pertencem a uma sessão **e a um navegador**: outro navegador ou
  máquina vê a sessão sem marcações, e limpar o armazenamento do navegador
  para o site recomeça do zero.
- Rodar de novo a revisão da mesma alteração gera uma nova sessão, que
  começa sem marcações.

## Casos de uso {#use-cases}

O visualizador foi pensado para três fluxos:

### "Por que o modelo disse isso?" {#why-did-the-model-say-that}

Pegue um comentário na saída do terminal, encontre no visualizador o grupo que contém o
arquivo e percorra a faixa `main_task` dele. O card cujas **tool calls**
incluem o `code_comment` que interessa é a rodada que o
produziu. O Response do card mostra o raciocínio do modelo; para ver o prompt
exato e o contexto enviados ao modelo, abra o registro `llm_request` daquele
número de requisição na transcrição JSONL: os registros de tarefas grouping
guardam as mensagens no campo `messages`, enquanto outros tipos de tarefa as
referenciam via `message_refs` — resolva cada ID contra os registros
`message_blob` do mesmo arquivo.

### "Por que este arquivo ficou sem comentários?" {#why-was-this-file-silent}

Um arquivo **sem comentários** só é uma revisão bem-sucedida se o modelo
chamou `task_done` *deliberadamente*. Se a faixa mostra chamadas de ferramentas, mas nenhum
`code_comment`, é uma revisão limpa intencional. Se a faixa termina em
um card de erro, é uma falha disfarçada de silêncio: trate-a como um
aviso.

### "O que a compressão manteve / descartou?" {#what-did-compression-keep-drop}

A faixa `memory_compression_task` mostra todas as rodadas de compressão.
Dentro dela, o painel Response tem o resumo resultante; o XML renderizado
da zona comprimida que foi enviada fica nas `messages` do
`llm_request` da rodada (para tarefas não-grouping: `message_refs` +
registros `message_blob`), na transcrição JSONL. Útil ao investigar
uma reclamação do tipo "o modelo esqueceu o contexto anterior": você consegue ver se a
compressão descartou o detalhe relevante.

## Organização em disco {#storage-layout-on-disk}

O visualizador lê de:

```
~/.opencodereview/sessions/
└── <path-encoded-repo-path>/
    └── <session-id>.jsonl
```

Cada linha do arquivo JSONL é um evento:

```json
{"type": "llm_request", "filePath": "src/foo.go", "taskType": "main_task", "request_no": 1, "messages": [{"role": "user", "content": "Review this diff…"}], "timestamp": "2026-06-02T10:15:23Z"}
{"type": "llm_response", "filePath": "src/foo.go", "taskType": "main_task", "model": "claude-sonnet-4-6", "content": "Found 2 issues…", "duration_ms": 8421, "usage": {"prompt_tokens": 12450, "completion_tokens": 320}}
{"type": "tool_call", "filePath": "src/foo.go", "tool_name": "file_read", "arguments": "{\"file_path\":\"src/foo.go\",\"start_line\":1,\"end_line\":50}", "result": "File: src/foo.go (Total lines: 220)\nIS_TRUNCATED: false\nLINE_RANGE: 1-50\n1|package foo…", "ok": true, "duration_ms": 14}
```

Para manter os arquivos de transcrição pequenos, a maioria dos registros
`llm_request` não repete a lista completa de mensagens; em vez disso, carrega
`message_refs` — uma lista ordenada de IDs de blob. Cada mensagem única é
armazenada uma única vez por sessão como um registro `message_blob`:

```json
{"type": "message_blob", "uuid": "…", "parentUuid": "…", "sessionId": "…", "id": "a1b2c3d4e5f60718", "message": {"role": "user", "content": "Review this diff…"}}
{"type": "llm_request", "filePath": "src/foo.go", "taskType": "main_task", "request_no": 2, "message_refs": ["a1b2c3d4e5f60718", "9f8e7d6c5b4a3210"], "timestamp": "2026-06-02T10:16:01Z"}
```

Reconstrua a requisição resolvendo cada ID de `message_refs` contra o registro
`message_blob` com o mesmo `id`. Os registros `llm_request` de tarefas grouping
(os que têm `taskType` igual a `grouping_task`) guardam as mensagens inline em
`messages`.

`filePath` guarda a **chave do grupo**: um único caminho em um grupo de um arquivo,
ou os caminhos do grupo ordenados e unidos por vírgula quando vários arquivos foram
revisados juntos.

As linhas só são acrescentadas; um JSONL parcial significa que a sessão foi encerrada
no meio da execução, e o visualizador mostra o que existe.

Para liberar espaço em disco, apague arquivos de sessão inteiros; o visualizador
recria o índice na próxima requisição.

## Privacidade {#privacy}

As transcrições JSONL contêm **tudo** o que foi enviado ao LLM e recebido
dele, incluindo qualquer código que estava no diff. Elas ficam inteiramente na
sua máquina, em `~/.opencodereview/`. O OCR não as envia para
lugar nenhum.

Se as suas revisões incluem código que você não quer guardar por muito tempo,
você pode:

- apagar os arquivos de sessão periodicamente, ou
- no CI, redirecionar a saída de `--audience agent --format json` para um pipe temporário
  e rodar com um `HOME` temporário, para que o JSONL nunca seja persistido.

O exportador do OpenTelemetry é um assunto separado; veja
[Telemetria](../telemetry/) para saber como manter o conteúdo dos prompts fora dos
traces exportados.

## Quando o visualizador não é a ferramenta certa {#when-the-viewer-is-not-the-right-tool}

- Para pós-processamento automatizado (CI, dashboards), use
  `ocr review --format json --audience agent`. O visualizador é feito para
  pessoas, e não para máquinas.
- Para fazer buscas em muitas sessões, use `jq` diretamente nos arquivos
  JSONL. Ainda não há caixa de pesquisa na interface.

## Veja também {#see-also}

- [Arquitetura](../architecture/): o que esses cinco tipos de tarefa
  fazem de fato por baixo dos panos.
- [Ferramentas](../tools/): as chamadas de ferramentas que você vai ver nos cards de
  `main_task`.
