---
title: Servidores MCP
sidebar:
  order: 10
---

O OCR pode atuar como **cliente do Model Context Protocol (MCP)** ao revisar um commit
ou um intervalo de commits. As ferramentas dos servidores MCP configurados
ficam disponíveis para o agente de revisão, lado a lado com as
[ferramentas nativas](../tools/), como `file_read` e `code_search`.

Por padrão, `ocr review` revisa um snapshot do espaço de trabalho. Como não há garantia de que
as ferramentas externas leiam esse mesmo snapshot, o OCR não inicia servidores MCP locais,
não executa seus comandos `setup` nem se conecta a servidores MCP remotos. `ocr scan` também não usa MCP.

Se precisar de MCP, use `ocr review --commit HEAD` para revisar apenas o commit atual ou
`ocr review --from main --to HEAD` para revisar as mudanças até `HEAD` desde o ponto de divergência com `main`.
Nos dois casos, o alvo da revisão muda: as alterações que ainda não fazem parte de um commit ficam de fora.

O MCP amplia o agente dedicado com contexto de negócio externo; ele não pode
substituir os nomes nem as definições das ferramentas nativas. Os resultados de benchmark valem para a configuração
de agente testada, e não para combinações arbitrárias de servidores MCP.

Prefira ferramentas de contexto somente leitura e uma lista de permissões `tools` mínima. O OCR não
impõe comportamento somente leitura às ferramentas MCP; revise as permissões e o acesso a dados
de cada servidor antes de ativá-lo.

## Quando usar {#when-to-use-it}

Recorra a um servidor MCP quando o revisor se beneficiar de contexto que
fica fora do diff:

- **Consulta de issues / tickets**: deixe o agente buscar a issue do Jira / GitHub
  vinculada para verificar se a alteração atende ao requisito descrito.
- **Documentação / base de conhecimento**: traga a documentação interna de APIs ou os padrões de código
  para que os comentários citem as regras reais da casa.
- **Análise personalizada**: exponha um linter, um validador de esquema ou um
  verificador de dependências como uma ferramenta que o revisor pode chamar quando precisar.

Se você só precisa ler o repositório, as ferramentas nativas já
cobrem isso: o MCP serve para ir além do checkout.

## Configuração {#configuration}

#### Adicionando um servidor MCP local {#adding-a-local-mcp-server}

O comando `ocr config set` grava estes campos de forma não interativa. Campos de
array (`args`, `env`, `tools`) recebem uma string com um array JSON:

```bash
# Minimal: just a command
ocr config set mcp_servers.docs.command npx

# Arguments
ocr config set mcp_servers.docs.args '["-y", "@acme/docs-mcp-server"]'

# Restrict which tools are exposed to the reviewer
ocr config set mcp_servers.docs.tools '["search_docs", "get_page"]'

# A setup command to run before the server starts
ocr config set mcp_servers.docs.setup "npm install -g @acme/docs-mcp-server"

# Environment variables (KEY=VALUE entries)
ocr config set mcp_servers.docs.env '["DOCS_TOKEN=secret", "DOCS_REGION=eu"]'
```

#### Adicionando um servidor MCP remoto {#adding-a-remote-mcp-server}

Para servidores que suportam **Streamable HTTP**, defina `type` como `remote` e
informe uma `url` em vez de um comando local. Definir só a `url` não
basta: o tipo padrão é `stdio`.

Use um nome de servidor novo para que estes comandos não sobrescrevam uma
conexão existente:

```bash
ocr config set mcp_servers.search.type remote
ocr config set mcp_servers.search.url https://mcp.example.com/mcp
ocr config set mcp_servers.search.tools '["search", "fetch"]'
```

Estes comandos apenas salvam as configurações do servidor, sem se conectar a ele.
Quando o OCR se conecta durante a revisão de um commit ou de um intervalo de commits,
o agente passa a ter acesso a `search` e `fetch`. A lista de permissões de ferramentas deixa
fora da revisão quaisquer outras ferramentas que o servidor ofereça. Os demais
servidores configurados e as suas configurações de revisão não mudam.

Após a conexão, o agente pode chamar essas ferramentas durante a revisão sem
pedir permissão a cada chamada. Os argumentos das ferramentas (consultas de pesquisa, URLs solicitadas
e qualquer contexto que o agente inclua) saem da sua máquina e chegam a quem
opera o endpoint. Como esta é uma configuração de usuário, ela vale para
todos os repositórios: ative-a só onde requisições externas forem permitidas
e não inclua segredos, código privado nem URLs internas nas requisições.
Leia a política de privacidade e os termos do operador antes de se conectar a um
serviço de terceiros.

#### Removendo um servidor MCP {#removing-an-mcp-server}

Remova um servidor com `unset`:

```bash
ocr config unset mcp_servers.docs
```

Os servidores MCP ficam na chave `mcp_servers` do seu arquivo de configuração de usuário (`~/.opencodereview/config.json`).

| Campo | Tipo | Obrigatório | Descrição |
|---|---|---|---|
| `type` | string | | `stdio` (padrão) para um subprocesso local, ou `remote` para Streamable HTTP. |
| `command` | string | Para `stdio` | Executável que inicia o servidor MCP (por exemplo, `npx`, `uvx` ou um caminho absoluto). |
| `args` | array de strings | | Argumentos passados ao `command` (só `stdio`). |
| `url` | string | Para `remote` | Endpoint MCP HTTP ou HTTPS. |
| `headers` | objeto | | Nomes de cabeçalhos HTTP e valores em string (só `remote`). Os valores expandem `$VAR` ou `${VAR}` a partir do ambiente do OCR no momento da conexão; um valor que expande para vazio **faz a conexão falhar**, em vez de ser enviado vazio ou descartado. Omita para acesso anônimo. |
| `tools` | array de strings | | Lista de permissões com os nomes das ferramentas a registrar. Vazia = registra todas as ferramentas que o servidor oferece. |
| `setup` | string | | Comando de shell executado uma vez antes de o servidor iniciar (só `stdio`, por exemplo, para instalar dependências). Roda na raiz do repositório com tempo limite de 5 minutos. |
| `env` | array de strings | | Variáveis de ambiente extras do subprocesso no formato `KEY=VALUE` (só `stdio`). |

Para servidores remotos que exigem autenticação, siga as instruções do
servidor para os `headers`. Use aspas simples ao redor do JSON passado ao
`ocr config set` quando ele contiver referências a variáveis de ambiente, para que
o seu shell não as expanda antes de o OCR salvar a configuração.
Servidores que permitem acesso anônimo não precisam de `headers`.

## Filtrando ferramentas {#filtering-tools}

Por padrão, todas as ferramentas anunciadas por um servidor são registradas. Defina `tools` como uma
lista de permissões quando um servidor expõe mais do que o revisor precisa: menos ferramentas,
e mais precisas, mantêm o agente focado e reduzem o custo em tokens. Nomes da lista
que o servidor não oferece de fato são ignorados com um aviso, então um
erro de digitação aparece no stderr em vez de silenciosamente não fazer nada.

## Conflitos de nomes {#name-conflicts}

Os nomes das ferramentas MCP compartilham um único namespace com as ferramentas nativas. Se um servidor
anunciar uma ferramenta cujo nome coincida com o de uma ferramenta **nativa/reservada**
(`file_read`, `code_search`, `task_done`, …) ou com o de uma ferramenta já
registrada por outro servidor MCP, o OCR a **ignora** e registra um aviso.
O primeiro registro vence; dê nomes distintos às ferramentas dos servidores para não perder
ferramentas dessa forma.

## O comando `setup` {#the-setup-command}

Na revisão de um commit ou de um intervalo de commits, o OCR executa `setup` uma vez
na raiz do repositório antes de iniciar o servidor local. Use-o para instalar ou compilar o servidor sob demanda:

```json
"setup": "npm install -g @acme/docs-mcp-server"
```

Ele tem um **tempo limite de 5 minutos**. Se sair com código diferente de zero, o OCR registra o comando,
o diretório de trabalho e a saída, ignora esse servidor e continua com
a revisão.

## Solução de problemas {#troubleshooting}

Todos os diagnósticos de MCP vão para o **stderr**, com o prefixo `[ocr]`, para nunca
poluírem a saída `--format json` no stdout:

- `MCP tools are unavailable for workspace snapshots`: o MCP está configurado, mas não é usado na revisão do espaço de trabalho. Não é uma falha de conexão.
- `Running setup for MCP server "x": …`: o comando de setup está em execução.
- `failed to start MCP server "x": …`: o subprocesso não se conectou
  dentro do tempo limite de inicialização de 30 segundos, ou o `command` não está no `PATH`.
- `remote MCP server "x" has no URL configured, skipping`: o `type` é
  `remote`, mas a `url` não foi definida; é o inverso de definir a `url` sem o
  `type`.
- `failed to connect to remote MCP server "x": …`: o endpoint não se
  conectou nem listou as ferramentas dentro do tempo limite de inicialização de 30 segundos. Confira a
  URL, o acesso à rede e os cabeçalhos obrigatórios.
- `MCP server "x" header "h" expanded to empty value`: uma `$VAR` em
  `headers` não está definida no ambiente do OCR. Isso faz a conexão falhar; não
  é tratado como um cabeçalho ausente.
- `remote MCP server "x" returned HTTP 401 Unauthorized`: confira a configuração do token
  ou do cabeçalho.
- `remote MCP server "x" returned HTTP 403 Forbidden`: as credenciais
  chegaram ao servidor, mas não têm as permissões necessárias.
- `tool "y" conflicts with built-in tool, skipping`: renomeie a ferramenta
  do servidor ou remova-a de `tools`.
- `allowed tool "y" not found in server's tool list`: o nome em `tools`
  não corresponde a nada que o servidor oferece; confira a grafia.

Um servidor que não consegue iniciar ou se conectar é ignorado; a revisão continua
sem as ferramentas dele.

## Veja também {#see-also}

- [Ferramentas](../tools/): as seis ferramentas nativas ao lado das quais ficam as ferramentas MCP.
- [Configuração](../configuration/): o arquivo de configuração completo e todas as chaves.
- [Referência da CLI](../cli-reference/): `ocr config` e as flags de revisão.
