---
title: Ferramentas
sidebar:
  order: 9
---

O OCR vem com **seis ferramentas embutidas** que o LLM pode chamar durante uma revisão.
Esta página documenta a finalidade de cada ferramenta, o esquema de entrada e exemplos
de entrada/saída. As definições base, em formato legível por máquina, ficam em
[`internal/config/toolsconfig/tools.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json).

## Ferramentas disponíveis em cada fase {#tool-availability-per-phase}

Os templates de tarefa selecionam as ferramentas pelo nome a partir das definições compartilhadas. Em
`task_template.json`, `MAIN_TASK.tools` é a lista ordenada enviada como ferramentas
chamáveis, enquanto `PLAN_TASK.tool_references` é renderizado no prompt de planejamento
apenas como texto de referência. O planejamento continua sendo uma única requisição sem ferramentas
chamáveis. Nenhum dos dois campos altera a definição de uma ferramenta.

O `scan_template.json` seleciona as próprias ferramentas da tarefa principal de forma independente, omitindo
`file_read_diff`, porque uma varredura de arquivo inteiro não tem diff. Uma lista omitida ou vazia
não seleciona nenhuma ferramenta; ela nunca ativa o catálogo inteiro. Nomes repetidos
em qualquer uma das listas são incluídos só uma vez, na ordem da primeira ocorrência no
array. Referências desconhecidas, entradas duplicadas no catálogo e definições inválidas
falham na preparação da tarefa.

A coluna Plan só se aplica quando o planejamento da revisão está ativado com `--plan`:

| Ferramenta       | Plan | Main | Finalidade                                                |
| ---------------- | ---- | ---- | --------------------------------------------------------- |
| `task_done`      | ✗    | ✓    | Sinaliza "terminei" e encerra o loop.                     |
| `code_comment`   | ✗    | ✓    | Emite um comentário de revisão com intervalo de linhas + sugestão. |
| `file_read`      | ✓    | ✓    | Lê um trecho de um arquivo do lado selecionado da comparação. |
| `file_read_diff` | ✓    | ✓    | Lê o diff de outro arquivo para confirmar uma questão que envolve vários arquivos. |
| `file_find`      | ✓    | ✓    | Localiza arquivos por palavra-chave do nome.              |
| `code_search`    | ✓    | ✓    | Faz grep no repositório (literal ou regex).               |

`task_done` e `code_comment` intencionalmente **não** ficam disponíveis
na fase de planejamento: o planejamento é somente leitura.

> **As ferramentas de contexto são contexto somente leitura, e não alvos de comentários.** O
> prompt `main_task` proíbe explicitamente comentar apontamentos em
> _outros_ arquivos. `file_read`, `file_read_diff`, `file_find` e
> `code_search` existem para que o modelo entenda melhor o diff do arquivo
> atual; qualquer problema percebido ao reunir esse contexto é
> ignorado de propósito. Questões que envolvem vários arquivos só viram comentários quando
> podem ser observadas no **diff do arquivo atual**.

As definições das ferramentas embutidas vêm com o OCR e não podem ser substituídas em tempo de execução.
Use [regras de revisão](../review-rules/) para orientações do projeto e [MCP](../mcp/)
para contexto de negócio externo. Veja as [orientações de migração](#customizing-tools)
se você fornecia antes um arquivo de ferramentas personalizado.

## Lados da comparação {#comparison-sides}

As revisões de workspace, de commit e de intervalo expõem um parâmetro opcional `side` em
`file_read`, `code_search` e `file_find`. Omita-o, ou passe `"new"`, para
manter o comportamento e o formato de saída padrão. Passe `"old"` para ler, pesquisar
ou listar o lado anterior da mesma comparação:

```json
{"file_path": "src/foo.go", "start_line": 10, "end_line": 80, "side": "old"}
{"search_text": "OldAPI", "file_patterns": ["src/"], "side": "old"}
{"query_name": "foo.go", "side": "old"}
```

| Entrada da revisão | Lado novo | Lado antigo |
| --- | --- | --- |
| `--from BASE --to HEAD` | Commit head congelado | Merge-base dos extremos congelados, e não a ponta da branch de destino |
| `--commit COMMIT` | Commit congelado | Primeiro pai, inclusive em merge commits |
| Commit raiz | Commit congelado | Árvore vazia |
| Revisão do workspace | Snapshot do workspace | HEAD congelado na inicialização, e não o pai dele |
| Workspace antes do primeiro commit | Snapshot do workspace | Árvore vazia |

Em qualquer revisão, o diff e as ferramentas de leitura de código usam os mesmos dois lados imutáveis. Os caminhos e os números
de linha pertencem ao lado selecionado. Para arquivos renomeados, use o caminho antigo no
lado antigo; as ferramentas não traduzem nomes nem recorrem a outra versão.
Arquivos removidos continuam acessíveis no lado antigo. O lado antigo de um commit raiz
não tem arquivos: as leituras informam arquivo ausente, enquanto pesquisas e listagens
retornam resultados vazios. Objetos do Git indisponíveis e falhas do Git são erros,
e não indício de uma árvore vazia.
Commits em um limite de clone raso precisam ser aprofundados antes da revisão, mesmo que os
objetos pais já estejam disponíveis localmente, para que o diff do Git e as ferramentas do
lado antigo concordem sobre a base da comparação.
Isso também vale para `ocr review --preview` e `ocr delegate preview` com `--commit`.

Na revisão do workspace, o lado antigo fica fixo no HEAD inicial (ou na árvore vazia antes do primeiro commit). O lado novo é capturado uma única vez e inclui arquivos não rastreados que o Git não ignora. Edições posteriores não alteram o patch, o código lido pelas ferramentas nem as linhas indicadas nos comentários. Não é preciso bloquear nem monitorar arquivos. Se a captura falhar, a revisão é interrompida. Ferramentas MCP externas não são iniciadas porque suas leituras não podem ser limitadas ao snapshot. Um clone raso com HEAD legível é suficiente: o pai do HEAD não é necessário.

Para um arquivo novo omitido por exceder o limite de tamanho, `file_read` no lado novo e `file_read_diff` informam que o arquivo não foi capturado. Ele não aparece em `file_find` nem em `code_search`, mesmo que diminua depois.

A prévia e a revisão usam a mesma lógica de comparação do workspace. Alterações staged seguidas
de edições unstaged são comparadas usando o conteúdo da working tree. Um diff vazio
não recorre às alterações staged, e um repositório sem nenhum commit compara a árvore vazia
com a working tree, em vez de revisar uma versão staged mais antiga. Isso corrige
o comportamento anterior de recorrer ao staged. Outras falhas do Git continuam sendo erros. A retomada
de revisões do workspace reaproveita checkpoints concluídos apenas enquanto o HEAD e a entrada da revisão permanecem
inalterados: o diff selecionado, incluindo a remoção ou restauração de arquivos
rastreados, precisa corresponder exatamente ao da execução original. Arquivos concluídos são reaproveitados e
arquivos inacabados são tentados de novo; não há reaproveitamento incremental após uma edição substancial. A comparação é feita sobre
o diff selecionado normalizado, então adicionar ou remover a quebra de linha final de um arquivo não rastreado,
ou uma alteração apenas de final de linha LF/CRLF, ainda permite retomar; uma edição
substancial, não.

Os resultados do lado antigo começam com `SIDE: old` e `REVISION: <commit-sha>`, ou
`SOURCE: empty-tree` para uma árvore vazia. Os erros do lado antigo também identificam a
origem. Os limites existentes de linhas e de correspondências valem para os dois lados. Só as strings
`"new"` e `"old"` são aceitas; null, strings vazias e refs arbitrárias são
inválidos.

As varreduras mantêm as definições, os prompts e os formatos de saída padrão das ferramentas.
Elas não expõem `side` e o rejeitam se for informado. As revisões do workspace mantêm os
formatos de saída padrão das ferramentas e acrescentam o parâmetro opcional de lado.
O catálogo compartilhado `tools.json` continua sendo a origem das definições
que só conhecem o lado atual e não declara `side`. Na preparação, as revisões de comparação usam
`WithComparisonSides` para derivar desse catálogo as definições chamáveis e as referências
de planejamento, acrescentando `side` e atualizando as descrições
sem modificar as definições base. As revisões do workspace usam `WithSnapshotSides`
para identificar o lado antigo como a base fixa e o lado novo como o snapshot nas definições chamáveis e
nas referências de planejamento.

Retomar uma revisão de commit ou de intervalo usa as ferramentas embutidas atuais e exige
os mesmos extremos antigo e novo resolvidos, mesmo quando os patches selecionados não
mudaram: o contexto em outras partes de qualquer uma das árvores pode ter influenciado a revisão
anterior. Nomes de refs diferentes que resolvem para os mesmos extremos continuam válidos.
Se algum dos extremos mudar, ou se uma sessão mais antiga não tiver informação suficiente sobre os extremos
para verificar a comparação, comece uma nova revisão em vez de retomar. Os arquivos
concluídos são reaproveitados; os pendentes são revisados com as ferramentas atuais. Comece uma
nova revisão para verificar de novo todos os arquivos com os recursos atuais. As revisões do
workspace seguem a mesma regra de reaproveitamento de checkpoints, mas a identidade delas é o HEAD mais
a entrada da revisão, e não um par de commits: qualquer mudança na entrada, incluindo
remover ou restaurar um arquivo rastreado, exige uma nova revisão.

## `task_done` {#taskdone}

Encerra o loop principal.

```json
{
  "name": "task_done",
  "input": { "state": "DONE" }
}
```

| Campo   | Obrigatório | Significado                                                                                                                          |
| ------- | ----------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| `state` | sim         | `DONE` (padrão) ou `FAILED`. `FAILED` serve para "não consigo mesmo fazer isto com as ferramentas disponíveis"; quase nunca é a escolha certa. |

Quando o agente vê `task_done`, ele para de chamar o LLM e começa a
processar as chamadas `code_comment` acumuladas. `task_done` retorna
imediatamente (antes de o resultado ser registrado no log da sessão), então o
valor de `state` é aceito, mas **não** é persistido; ele também não afeta os
códigos de saída.

## `code_comment` {#codecomment}

Emite um ou mais comentários de revisão. Cada comentário é ancorado em um trecho
de código (`existing_code`), para que o OCR calcule os números de linha automaticamente.

### Esquema {#schema}

```json
{
  "name": "code_comment",
  "input": {
    "path": "string — optional, override the file path for this comment",
    "comments": [
      {
        "content": "string — the comment in the configured language",
        "existing_code": "string — snippet from the diff to anchor on",
        "suggestion_code": "string — optional fix snippet",
        "thinking": "string — optional, the model's reasoning for this comment"
      }
    ]
  }
}
```

`comments` é um array, então o modelo pode emitir vários comentários em uma
chamada de ferramenta. `content` e `existing_code` são obrigatórios; `suggestion_code`
é opcional, mas recomendado. `path` é uma substituição opcional de nível superior:
se omitido, o agente injeta o arquivo que está sendo revisado. O
agente também injeta `path` automaticamente quando o modelo o deixa de fora, então
o modelo raramente precisa defini-lo explicitamente. `thinking` (por comentário)
captura o raciocínio do modelo e é preservado no comentário; o OCR
o preenche a partir do conteúdo de raciocínio que o modelo emite no turno atual
(fica vazio quando o modelo não emite nenhum) e o inclui na
saída JSON (a saída do terminal não
o exibe).

> **`thinking` é um campo apenas de execução.** O OCR o interpreta e o armazena, mas
> ele propositalmente **não** aparece no esquema de `code_comment`
> anunciado ao modelo em `tools.json` (só `content`,
> `existing_code` e `suggestion_code` aparecem). Modelos mais fortes que
> emitem um bloco `thinking` mesmo assim terão esse conteúdo persistido; a maioria não o envia,
> o que não é problema.

### Algoritmo de ancoragem {#anchoring-algorithm}

O OCR percorre o diff procurando o texto de `existing_code` com uma
**janela deslizante dinâmica**. A correspondência tenta, nesta ordem:

1. **Lado novo do hunk**: uma sequência de linhas consecutivas de **contexto + adicionadas**
   (não só removidas, nem só inalteradas), resultando em números de linha
   do arquivo novo. Se falhar, o OCR tenta o **lado antigo do hunk** (contexto +
   linhas removidas), resultando em números de linha do arquivo antigo.
2. **Varredura do arquivo novo inteiro**: se nenhum hunk corresponder, o OCR percorre todo o
   conteúdo do arquivo após a alteração, linha a linha, buscando correspondências consecutivas
   (`resolveFromFileContent`).
3. **Tarefa de relocalização**: se a correspondência de texto ainda falhar em um diff
   não trivial, o OCR roda o prompt `RE_LOCATION_TASK`, pedindo ao modelo que
   ancore o trecho de novo.

A correspondência **ignora espaços em branco**: as linhas são aparadas e os marcadores
`+`/`-` do diff são removidos antes da comparação, então a indentação não precisa
coincidir exatamente. Como último recurso, o comentário é entregue com
`start_line=0`, dizendo ao usuário "o problema é real, mas você vai precisar
encontrar o ponto por conta própria".

### Exemplo {#example}

```json
{
  "comments": [
    {
      "content": "`tx.Rollback()` is never deferred — early returns leak the transaction.",
      "existing_code": "tx, err := db.Begin()\nif err != nil {\n    return err\n}",
      "suggestion_code": "tx, err := db.Begin()\nif err != nil {\n    return err\n}\ndefer tx.Rollback()"
    }
  ]
}
```

## `file_read` {#fileread}

Lê um intervalo de linhas de um arquivo, por padrão na versão **após a alteração**.
As revisões de workspace, de commit e de intervalo também aceitam o [lado da comparação](#comparison-sides) opcional.

`file_read` só lê arquivos. Um arquivo vazio dá sucesso com zero linhas. Um diretório
é erro em todos os modos; revisões do Git não retornam mais listagens de diretórios.
Um erro de caminho ausente informa a working tree ou a revisão em que o caminho foi
verificado. Para um arquivo removido, use `side: "old"` para ler o conteúdo dele antes da
remoção. Se o alvo não puder ser inspecionado, a ferramenta informa esse erro em vez
de dizer que o arquivo não existe.

### Esquema {#schema-2}

```json
{
  "name": "file_read",
  "input": {
    "file_path": "src/foo.go",
    "start_line": 10,
    "end_line": 80
  }
}
```

| Campo        | Obrigatório | Padrão         | Observações                                |
| ------------ | ----------- | -------------- | ------------------------------------------ |
| `file_path`  | sim         | —              | Caminho relativo à raiz do repositório.    |
| `start_line` | não         | `1`            | Começa em 1.                               |
| `end_line`   | não         | fim do arquivo | Inclusivo.                                 |

### Saída {#output}

```
File: src/foo.go (Total lines: 220)
IS_TRUNCATED: false
LINE_RANGE: 10-80
10|package foo
11|
12|import (
13|    "fmt"
…
```

Cada linha de conteúdo é prefixada com o número da linha (começando em 1) e um separador `|`,
para que o modelo possa citar números de linha com precisão nas chamadas
`code_comment` seguintes.

### Limites {#limits}

- **No máximo 500 linhas por chamada.** Intervalos maiores são truncados, `IS_TRUNCATED:
true` é definido e uma nota final `Note: Results truncated to 500 lines.
Please narrow your line range.` é acrescentada.
- **Limites de bytes no resultado.** Uma linha com mais de 2.048 bytes é cortada em um
  limite de rune UTF-8 e marcada com `[line truncated, N more bytes
  omitted]`; a renderização também para quando o corpo chega a 256 KiB, com uma
  linha `Note: Output truncated at 262144 bytes. …`. Os dois definem
  `IS_TRUNCATED: true`, para que arquivos minificados de uma linha só não joguem megabytes
  na conversa.
- Por padrão, lê a **versão modificada** do arquivo. Em revisões de comparação,
  use `side: "old"` para ler o arquivo antigo completo, ou `file_read_diff` para inspecionar
  o patch.

Quando o modelo precisa do contexto ao redor (para um comentário sobre uma
função que ele só vê no diff), deve calcular o intervalo
a partir do cabeçalho do hunk `@@ -x,y +m,n @@`, normalmente de `m-50` a
`m+n+50`.

## `file_read_diff` {#filereaddiff}

Lê o diff de um ou mais _outros_ arquivos do mesmo conjunto de alterações;
útil quando um comentário depende de saber se um arquivo relacionado foi atualizado.

### Esquema {#schema-3}

```json
{
  "name": "file_read_diff",
  "input": {
    "path_array": ["src/api/handler.go", "src/db/queries.go"]
  }
}
```

### Saída {#output-2}

```
==== FILE: src/api/handler.go ====
--- a/src/api/handler.go
+++ b/src/api/handler.go
@@ -10,1 +10,2 @@
- old line
+ new line 1
+ new line 2

==== FILE: src/db/queries.go ====
@@ -5,1 +5,1 @@
- query := "SELECT *"
+ query := "SELECT id"
```

Para linhas de código com mais de 2.048 bytes, `file_read_diff` mantém o prefixo do diff
e exibe até 2.048 bytes do início da linha sem dividir caracteres UTF-8. Cada linha
abreviada termina com `…[line truncated, N more bytes omitted]`. Trechos iniciais
idênticos podem ocultar alterações na parte omitida. A ferramenta não limita o número
de linhas nem o tamanho total da resposta.

Um caminho que não está no conjunto de alterações não é descartado em silêncio: ele é
citado em `Error: diff not found for: <path>`, e os diffs dos caminhos
que *foram* encontrados continuam sendo retornados antes dele. Quando a execução tem
diffs de outros arquivos, a mensagem os lista (`Diffs exist for: ...`),
para que um caminho digitado errado possa ser corrigido; quando a execução não tem nenhum
diff, ela indica `file_read`. Um `path_array` vazio retorna
`Error: no files found`.

## `file_find` {#filefind}

Encontra arquivos no repositório pelo caminho relativo ao repositório ou por palavra-chave do nome (correspondência de substring).

### Esquema {#schema-4}

```json
{
  "name": "file_find",
  "input": {
    "query_name": "UserService",
    "case_sensitive": false,
    "fuzzy": false,
    "offset": 0
  }
}
```

| Campo            | Obrigatório | Padrão  | Observações                                                                                                                                    |
| ---------------- | ----------- | ------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| `query_name`     | sim         | —       | Substring comparada com o **caminho relativo ao repositório** de cada arquivo (aceita os separadores `/` e `\`).                               |
| `case_sensitive` | não         | `false` | Defina como `true` para diferenciar maiúsculas de minúsculas.                                                                                  |
| `fuzzy`          | não         | `false` | Defina como `true` para listar correspondências aproximadas, das mais próximas primeiro, quando uma busca normal não encontrou nada relevante. |
| `offset`         | não         | `0`     | Número de correspondências a pular, para ler a próxima página de resultados.                                                                   |

Na revisão, `git ls-tree -r --name-only <ref>` lista os arquivos do lado selecionado. Por padrão, esse lado é o snapshot do workspace ou o commit de destino resolvido. Arquivos sem extensão são ignorados, exceto
`Makefile`, `Dockerfile`, `LICENSE`, `Vagrantfile`, `Containerfile`,
`BUILD` e `WORKSPACE`.

### Saída {#output-3}

Uma lista de caminhos separados por quebra de linha:

```
src/main/java/com/example/UserService.java
src/test/java/com/example/UserServiceTest.java
src/main/java/com/example/internal/UserServiceImpl.java
```

Se nenhum nome de arquivo contiver `query_name` como foi escrito, a busca é
repetida ignorando `_`, `-`, `.`, espaços e maiúsculas/minúsculas, de modo que
`fileReader` também encontra `file_reader.go`; nesse caso, a lista é seguida de
uma nota que informa isso. Essa nova tentativa não é feita quando
`case_sensitive` é `true`.

Quando nada corresponde (ou `query_name` está em branco), a ferramenta retorna a
string literal `// The file was not found`. Se existirem nomes de arquivo
semelhantes, até cinco deles aparecem em seguida sob
`Closest file names (approximate, not matches):`, com uma dica para tentar
novamente com `fuzzy: true`.

Com `fuzzy: true`, a lista é encabeçada por
`Approximate matches for "<query>", closest first:`. A correspondência
aproximada tolera alguns erros de digitação e letras omitidas, compara o caminho
completo quando a consulta contém um separador de caminho, ignora consultas com
menos de três caracteres e pula imagens, mídia, arquivos compactados e outros
arquivos binários.

### Limites {#limits-2}

Retorna até **100** correspondências por chamada. Quando há mais, a lista é
seguida de `Showing 1-100 of <total> matches.` e do `offset` a ser passado para
a próxima página; refinar `query_name` costuma ser o melhor próximo passo. Se o
modelo precisar de uma busca mais ampla, deve recorrer ao `code_search`.

## `code_search` {#codesearch}

Busca de texto completo no repositório. Usa o `git grep` por baixo, então
entende a sintaxe de `pathspec` e respeita o `.gitignore`.

### Esquema {#schema-5}

```json
{
  "name": "code_search",
  "input": {
    "search_text": "TODO|FIXME",
    "file_patterns": ["*.go", ":(exclude)vendor/"],
    "case_sensitive": false,
    "use_perl_regexp": true
  }
}
```

| Campo             | Obrigatório | Padrão                  | Observações                                                  |
| ----------------- | ----------- | ----------------------- | ------------------------------------------------------------ |
| `search_text`     | sim         | —                       | String literal ou padrão PCRE (veja `use_perl_regexp`).      |
| `file_patterns`   | não         | repositório inteiro     | Array de entradas pathspec. Use `:(exclude)pat` para subtrair. |
| `case_sensitive`  | não         | `false`                 | —                                                            |
| `use_perl_regexp` | não         | `false`                 | Quando `true`, `search_text` é tratado como regex.           |

### Saída {#output-4}

Os resultados são agrupados por arquivo. Cada grupo começa com `File: <path>` e
`Match lines: <n>`. Cada linha com uma ou mais correspondências aparece uma única vez,
no formato `line|content`. Se a busca exibir apenas um trecho de uma linha longa,
um aviso aparece uma vez nos resultados. Para ver outra parte da linha, busque um texto desse trecho.

```
File: path/to/example.java
Match lines: 2
433|      String name = toolRequest.get().getName();
438|      logToolRequest(newPath, tool, toolRequest.get());

File: path/to/other.java
Match lines: 1
22|      var req = new ToolRequest();
```

Quando uma busca roda, mas não encontra nada, `No matches found` vem seguido do
modo de busca. No modo literal, a segunda linha também explica como ativar a busca
por regex. Se nenhuma busca rodou (por exemplo, em uma árvore vazia), nenhum modo é informado.

### Receitas de pathspec {#pathspec-cookbook}

| Objetivo                           | `file_patterns`                                                    |
| ---------------------------------- | ------------------------------------------------------------------ |
| Um único arquivo                   | `["src/main.go"]`                                                  |
| Todos os arquivos Go               | `["*.go"]`                                                         |
| Todo Go, exceto testes             | `["*.go", ":(exclude)*_test.go"]`                                  |
| Só um diretório                    | `["src/api/"]`                                                     |
| Vários tipos, sem vendor           | `["*.go", "*.ts", ":(exclude)vendor/", ":(exclude)node_modules/"]` |

### Limites {#limits-3}

- Na busca literal, `search_text` deve ter uma única linha de **até 256 bytes em UTF-8**.
  Se houver uma quebra de linha (inclusive o LF de um CRLF) ou o limite for excedido, a busca é
  rejeitada antes de executar o Git. Para buscar várias linhas, faça uma busca para cada uma. O limite de 256 bytes não se aplica ao padrão PCRE.
- Nos dois modos, linhas de **até 512 bytes** são exibidas por inteiro. Nos trechos de linhas mais longas, o prefixo `line|` não conta para o limite.
  Nenhum caractere UTF-8 válido é cortado ao meio, e a cota não usada de um lado não passa para o outro.
  - Busca literal: a primeira correspondência tem prioridade. Os bytes restantes são divididos igualmente antes e depois dela; se sobrar um byte, ele fica com o trecho posterior. Se a própria correspondência ultrapassar 512 bytes numa busca que ignora maiúsculas e minúsculas, só seu início é exibido.
  - Expressão regular: são exibidos até 256 bytes antes do início da primeira correspondência e até 256 bytes a partir desse ponto. O fim de uma correspondência longa pode ficar fora do trecho.
- Uma busca retorna **no máximo 100 linhas com correspondências no total**, somando todos os arquivos.
  Se houver mais, um aviso aparece no início da saída. Restrinja `file_patterns` para ver outros resultados.
- Um `search_text` vazio ou só com espaços retorna `Error: search_text is
blank`, em vez de expandir para todas as linhas.
- Por padrão, pesquisa o **snapshot capturado** nas revisões do workspace ou a
  ref de destino resolvida nos modos range / commit (o `FileReader.Ref` é
  passado como argumento posicional para o `git grep`).

## Execução das ferramentas e erros {#tool-execution-errors}

As ferramentas rodam de forma síncrona dentro do loop do agente, com duas exceções:

- `code_comment` é despachada para o **CommentWorkerPool**, para que o loop
  não fique bloqueado na resolução de linhas + reflexão.
- `task_done` encerra direto: retorna imediatamente, sem invocar
  nenhum provider.

Quando uma ferramenta dá erro (falha de rede, argumentos malformados, arquivo não encontrado),
o resultado é entregue ao modelo como um resultado de ferramenta comum, com um texto
como `file "src/missing.go" does not exist in the working tree.`. O modelo então decide
se tenta de novo, pede outro arquivo ou chama `task_done`.

Se o nome de uma ferramenta não estiver no registro, o OCR retorna a constante
`tool.NotAvailableMsg` em vez de travar, então uma chamada a uma ferramenta desconhecida é
informada ao modelo como ferramenta indisponível.

## Limites de personalização das ferramentas e migração {#customizing-tools}

O OCR usa um agente de revisão dedicado, cujo fluxo central e cujas ferramentas embutidas são
validados em conjunto por testes e benchmarks, em vez de um registro de ferramentas
definido pelo usuário.

**Migração:** `--tools` foi removida tanto do `ocr review` quanto do `ocr scan`.
Chamadas antigas agora falham com `unknown flag: --tools`; remova a flag e o
argumento de arquivo dela de scripts, jobs de CI e aliases do shell.

- Para orientações de revisão específicas do projeto, use [regras de revisão](../review-rules/)
  ou `--background` (o `review` também aceita `--background-file`).
- Para requisitos, bases de conhecimento ou outro contexto de negócio externo,
  configure [servidores MCP](../mcp/). O MCP está disponível nas revisões de commit e de intervalo, mas não nas revisões do workspace nem no `scan`. Não pode substituir ferramentas com nomes embutidos.
- Desativar ferramentas embutidas ou mudar as descrições, os esquemas ou a disponibilidade
  por fase delas não tem substituto em tempo de execução. Mudanças no núcleo exigem editar o código-fonte,
  recompilar e validar com os testes e benchmarks adequados.

`--max-tools` continua controlando o orçamento de rodadas de ferramentas. A configuração de MCP
`mcp_servers.<name>.tools` continua filtrando ferramentas externas; ela não tem relação com
a flag removida. Os arquivos de sessão existentes continuam legíveis, mas comece uma nova
revisão em vez de retomar uma sessão que usava definições de ferramentas personalizadas.

## Veja também {#see-also}

- [Arquitetura](../architecture/): como o loop do agente aciona as ferramentas.
- [Regras de revisão](../review-rules/): em que o LLM é instruído a se concentrar.
- [Visualizador de sessões](../viewer/): veja exatamente quais ferramentas foram acionadas em
  revisões anteriores.
