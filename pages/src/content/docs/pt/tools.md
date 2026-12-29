---
title: Ferramentas integradas
---

Os agentes de Review e Scan chamam estas ferramentas no ciclo principal. A etapa Plan não chama ferramentas. O prompt de planejamento de Review contém apenas as descrições delas.

## Visão geral {#tool-overview}

| Ferramenta | Finalidade | Review | Scan |
|---|---|:---:|:---:|
| [`file_read`](#fileread) | Ler linhas de um arquivo | ✓ | ✓ |
| [`file_read_diff`](#filereaddiff) | Consultar alterações | ✓ | — |
| [`file_find`](#filefind) | Buscar arquivos por nome | ✓ | ✓ |
| [`code_search`](#codesearch) | Pesquisar código | ✓ | ✓ |
| [`code_comment`](#codecomment) | Relatar achados | ✓ | ✓ |
| [`task_done`](#taskdone) | Encerrar o ciclo | ✓ | ✓ |

`--analysis` executa uma tarefa separada que lê as evidências coletadas com `context_read` e envia o relatório de impacto com `submit_analysis`.

[Definições das ferramentas](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json) · [Servidores MCP](../mcp/)

## `file_read`

Lê um arquivo com linhas numeradas, não um diretório. `IS_TRUNCATED` indica que o resultado foi truncado. Ao atingir o limite de 500 linhas ou 256 KiB, continue a partir da linha seguinte à última de `LINE_RANGE`. Cada linha tem um limite de 2.048 bytes. Reduzir o intervalo não recupera o trecho omitido da linha.

| Parâmetro | Tipo | Padrão | Descrição |
|---|---|---|---|
| `file_path` | string | Obrigatório | Caminho relativo à raiz do repositório. |
| `start_line` | integer | `1` | Linha inicial, a partir de 1. |
| `end_line` | integer | EOF | Linha final, inclusive. |
| `side` | string | `new` | [Apenas Review](#comparison-sides): `new` ou `old`. |

<details>
<summary>Exemplo de chamada: file_read</summary>

```json
{
  "name": "file_read",
  "input": {"file_path": "src/cart.go", "start_line": 10, "end_line": 12}
}
```

```text
File: src/cart.go (Total lines: 24)
IS_TRUNCATED: false
LINE_RANGE: 10-12
10|func first(items []Item) Item {
11|    return items[0]
12|}
```

</details>

## `file_read_diff`

Lê patches do mesmo conjunto de alterações. Os caminhos ausentes aparecem depois dos diffs encontrados. Cada linha mantém o prefixo do diff e até 2.048 bytes de texto. O trecho omitido pode conter alterações.

| Parâmetro | Tipo | Padrão | Descrição |
|---|---|---|---|
| `path_array` | string[] | Obrigatório | Um ou mais caminhos alterados. |

<details>
<summary>Exemplo de chamada: file_read_diff</summary>

```json
{
  "name": "file_read_diff",
  "input": {"path_array": ["src/cart.go", "src/cart_test.go"]}
}
```

</details>

## `file_find`

Retorna até 100 caminhos. Se nenhum nome de arquivo corresponder, pesquisa nos caminhos completos relativos à raiz do repositório.

| Parâmetro | Tipo | Padrão | Descrição |
|---|---|---|---|
| `query_name` | string | Obrigatório | Trecho de texto, não um glob. |
| `case_sensitive` | boolean | `false` | Diferenciar maiúsculas de minúsculas. |
| `side` | string | `new` | [Apenas Review](#comparison-sides): `new` ou `old`. |

<details>
<summary>Exemplo de chamada: file_find</summary>

```json
{
  "name": "file_find",
  "input": {"query_name": "src/cart"}
}
```

</details>

## `code_search`

Pesquisa o conteúdo com `git grep`. Retorna até 100 linhas correspondentes no total, com trechos de até 512 bytes por linha. Restrinja `file_patterns` para ver mais resultados.

| Parâmetro | Tipo | Padrão | Descrição |
|---|---|---|---|
| `search_text` | string | Obrigatório | Não pode estar em branco. Texto literal: uma linha de até 256 bytes em UTF-8. |
| `file_patterns` | string[] | Todos os arquivos | Git pathspec |
| `case_sensitive` | boolean | `false` | Diferenciar maiúsculas de minúsculas. |
| `use_perl_regexp` | boolean | `false` | Usar PCRE em vez de texto literal. |
| `side` | string | `new` | [Apenas Review](#comparison-sides): `new` ou `old`. |

<details>
<summary>Exemplo de chamada: code_search · Git pathspec</summary>

```json
{
  "name": "code_search",
  "input": {
    "search_text": "first(",
    "file_patterns": ["*.go", ":(exclude)vendor/"]
  }
}
```

| Objetivo                           | `file_patterns`                                                    |
| ---------------------------------- | ------------------------------------------------------------------ |
| Um único arquivo                   | `["src/main.go"]`                                                  |
| Todos os arquivos Go               | `["*.go"]`                                                         |
| Todo Go, exceto testes             | `["*.go", ":(exclude)*_test.go"]`                                  |
| Só um diretório                    | `["src/api/"]`                                                     |
| Vários tipos, sem vendor           | `["*.go", "*.ts", ":(exclude)vendor/", ":(exclude)node_modules/"]` |

</details>

## `code_comment`

Envie um ou mais achados em `comments`, um array de objetos. A tabela descreve cada objeto. Ler um arquivo para obter contexto não o torna alvo da revisão.

| Parâmetro | Tipo | Padrão | Descrição |
|---|---|---|---|
| `path` | string | Obrigatório | Arquivo alvo deste grupo. |
| `content` | string | Obrigatório | Condição e impacto. |
| `existing_code` | string | Obrigatório | Copie sem alterações o código que localiza o comentário. Em Review, use apenas linhas consecutivas adicionadas no diff. Em Scan, use linhas do arquivo analisado. |
| `category` | string | Obrigatório | `bug`, `security`, `performance`, `maintainability`, `test`, `style`, `documentation`, `other` |
| `severity` | string | Obrigatório | `critical`, `high`, `medium`, `low` |
| `suggestion_code` | string | — | Substituição opcional, sem aplicação automática. |

<details>
<summary>Exemplo de chamada: code_comment</summary>

```json
{
  "name": "code_comment",
  "input": {
    "comments": [
      {
        "path": "src/cart.go",
        "content": "An empty cart causes an index-out-of-range panic.",
        "existing_code": "return items[0]",
        "category": "bug",
        "severity": "high"
      }
    ]
  }
}
```

</details>

## `task_done`

Encerra o ciclo atual de ferramentas, não a revisão inteira.

| Parâmetro | Tipo | Padrão | Descrição |
|---|---|---|---|
| `state` | string | Obrigatório | `DONE` ao concluir, `FAILED` se não for possível concluir. |

<details>
<summary>Exemplo de chamada: task_done</summary>

```json
{"name": "task_done", "input": {"state": "DONE"}}
```

</details>

## Lados da comparação {#comparison-sides}

`file_read`, `file_find` e `code_search` usam as mesmas [versões fixadas](../architecture/#review-inputs) do diff. Apenas Review aceita `side`. Scan rejeita esse parâmetro.

| `side` | Versão | Uso |
|---|---|---|
| `new` | Depois (padrão) | Novos caminhos e números de linha |
| `old` | Antes | Arquivos excluídos e caminhos anteriores à renomeação |

## Execução e erros {#execution}

As ferramentas não trocam de lado se o arquivo não existir. Um caminho ou argumento inválido retorna um erro ao modelo, que pode corrigir a solicitação. Uma busca sem resultados não é erro. `code_comment` envia o achado para [validação](../architecture/#findings). O sucesso da chamada não garante inclusão no relatório.

## Como estender o OCR {#extending-ocr}

As ferramentas integradas fazem parte do OCR. Não é possível desativá-las ou alterá-las em tempo de execução, nem substituí-las por ferramentas MCP de mesmo nome.

| Objetivo | Como fazer |
|---|---|
| Definir regras de revisão para o projeto | [Regras de revisão](../review-rules/) |
| Fornecer contexto para uma revisão | `--background` ou, no `ocr review`, `--background-file` |
| Conectar uma base de conhecimento ou serviço externo | [Servidores MCP](../mcp/) · Apenas para revisões de commit ou intervalo |
| Adicionar ou alterar uma ferramenta integrada | [Contribuir](../contributing/) · Altere o código-fonte, recompile e execute testes e benchmarks. |
