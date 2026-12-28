---
title: Guia de contribuição
---

O OCR é open source, sob a licença Apache-2.0. Relatos de bugs, correções na documentação
e contribuições de código são todos bem-vindos. Esta página é uma referência rápida;
a versão oficial fica em
[`CONTRIBUTING.md`](https://github.com/alibaba/open-code-review/blob/main/CONTRIBUTING.md).

[Arquitetura](../architecture/) · [Ferramentas integradas](../tools/)

## Formas de contribuir {#ways-to-contribute}

Você não precisa escrever Go para ajudar:

- **Relatos de bugs**: abra uma [issue no GitHub](https://github.com/alibaba/open-code-review/issues/new/choose)
  com os passos para reproduzir.
- **Pedidos de funcionalidades**: comece uma conversa nas
  [Discussions](https://github.com/alibaba/open-code-review/discussions/categories/ideas)
  ou abra uma issue de feature request.
- **Documentação**: correções de digitação, exemplos que faltam, links quebrados; esses PRs
  costumam ser mesclados mais rápido.
- **Revisar outros PRs**: comentários de quem não é mantenedor ajudam a reduzir
  a carga dos revisores.
- **Código**: correções de bugs, melhorias de desempenho, novas funcionalidades.

## Ambiente de desenvolvimento local {#local-development-setup}

### Pré-requisitos {#prerequisites}

- [Go ≥ 1.26.10](https://go.dev/dl/)
- [Git](https://git-scm.com/)
- [Make](https://www.gnu.org/software/make/)

### Obtendo o código-fonte {#getting-the-source}

```bash
# Fork on GitHub, then:
git clone https://github.com/<your-username>/open-code-review.git
cd open-code-review
git remote add upstream https://github.com/alibaba/open-code-review.git

make build       # writes dist/opencodereview (dist/opencodereview.exe on Windows)
make test        # LC_ALL=C go test -v -race -count=1 ./...
```

> O remote `upstream` é somente leitura. Faça push para `origin` (o seu fork) e
> abra os PRs a partir dele.

### Executando o seu build local {#running-your-local-build}

```bash
./dist/opencodereview review --preview        # macOS / Linux
.\dist\opencodereview.exe review --preview   # Windows (PowerShell / cmd)
```

Por conveniência, crie um link simbólico em `~/bin/ocr-dev` apontando para
`dist/opencodereview`, para poder chamar `ocr-dev` a partir de qualquer repositório.

### Alvos do Make {#make-targets}

| Alvo | O que faz |
|---|---|
| `make build` | Compila para a plataforma atual → `dist/opencodereview` (`dist/opencodereview.exe` no Windows). |
| `make build-darwin-amd64` | Compilação cruzada para macOS Intel. |
| `make build-darwin-arm64` | Compilação cruzada para macOS Apple Silicon. |
| `make build-linux-amd64` | Compilação cruzada para Linux x86_64. |
| `make build-linux-arm64` | Compilação cruzada para Linux ARM64. |
| `make build-windows-amd64` | Compilação cruzada para Windows x86_64. |
| `make build-windows-arm64` | Compilação cruzada para Windows ARM64. |
| `make build-all` | Os seis binários de compilação cruzada (linux/darwin/windows × amd64/arm64). |
| `make sha256sum` | Gera o `sha256sum.txt` dos artefatos de build. |
| `make dist` | `clean → build-all → sha256sum`. É o que o CI executa. |
| `make test` | Roda os testes com o detector de race. |
| `make clean` | Remove `dist/`. |

## Convenções de branches e commits {#branching-and-commit-conventions}

### Prefixos de branch {#branch-prefixes}

| Prefixo | Finalidade |
|---|---|
| `feat/` | Nova funcionalidade |
| `fix/` | Correção de bug |
| `docs/` | Somente documentação |
| `refactor/` | Refatoração sem mudança de comportamento |
| `test/` | Alterações só em testes |
| `chore/` | Build / CI / ferramentas |

```bash
git checkout main
git pull upstream main
git checkout -b feat/anthropic-streaming
```

### Mensagens de commit {#commit-messages}

Formato [Conventional Commits](https://www.conventionalcommits.org/):

```
<type>(<scope>): <short summary>

[optional body explaining the why]
```

Exemplos:

```
feat(viewer): add session search
fix(llm): handle timeout errors in Anthropic API calls
docs(readme): clarify endpoint resolution priority
refactor(viewer): extract task-card rendering into helper
```

O mesmo formato é usado nos **títulos de PR**, para que apareçam de forma limpa no
changelog gerado.

O `PR Commit Policy` verifica o título do PR e a mensagem completa de cada commit,
incluindo o corpo, sem diferenciar maiúsculas de minúsculas. Não inclua `[skip ci]`, `[ci skip]`, `[no ci]`,
`[skip actions]`, `[actions skip]` nem uma linha `skip-checks: true` / `skip-checks:true`.

Para corrigir falhas, edite o título do PR ou reescreva as mensagens de commit afetadas na sua
branch de contribuição. Adicionar um novo commit limpo não remove as violações anteriores.
As descrições de PR podem mencionar estas instruções e não são verificadas.

## Estrutura do projeto {#project-layout}

```
open-code-review/
├── acp/                       # Independent ACP (Agent Client Protocol) adapter for the CLI
├── cmd/opencodereview/        # CLI entry point — flag parsing, dispatch
├── docs/                      # Localized README and contributing guides
├── imgs/                      # README images and logos
├── internal/
│   ├── agent/                 # Review agent logic, sub-agent dispatch
│   ├── chatgptauth/           # ChatGPT OAuth and credential management
│   ├── config/                # Template, rules, allowlist, embedded JSON
│   ├── delegate/              # Review specification generation without LLM calls
│   ├── diff/                  # Git diff parsing
│   ├── gitcmd/                # Git subprocess runner
│   ├── llm/                   # LLM clients and endpoint resolution
│   ├── llmloop/               # LLM tool-use loop shared by review and scan
│   ├── mcp/                   # MCP clients and tool adapters
│   ├── model/                 # Data structs (LlmComment, Diff, …)
│   ├── pathutil/              # Path utilities
│   ├── release/               # Release artifact naming consistency checks
│   ├── scan/                  # Full-file code review
│   ├── session/               # JSONL session writer
│   ├── stdout/                # Quiet-able stdout writer
│   ├── suggestdiff/           # Suggestion diff rendering
│   ├── telemetry/             # OpenTelemetry config + helpers
│   ├── tool/                  # Tool registry + provider impls
│   └── viewer/                # Embedded HTTP UI for browsing review sessions
├── pages/                     # Website landing page and docs (separate React app)
├── plugins/                   # Coding agent integrations (Claude Code, Codex, OpenCode, …)
├── extensions/                # VS Code and IntelliJ IDEA extensions, shared frontend
├── examples/                  # CI recipes (GitHub Actions, GitLab CI)
├── skills/                    # Review and delegation skill definitions
├── scripts/                   # Install, publish, and repository check scripts
├── npm/                       # Per-platform optional dependency packages
└── bin/                       # NPM wrapper (Node)
```

A maioria das contribuições mexe em `internal/agent/`, `internal/tool/` ou
`internal/llm/`. A interface da CLI em `cmd/opencodereview/` é
enxuta de propósito: apenas a interpretação das flags e o despacho dos comandos.

## Desenvolvimento com auxílio de IA {#ai-assisted-development}

Usar IA para ajudar no seu desenvolvimento é muito bem-vindo, e ficamos felizes se isso facilitar a sua contribuição. O que não podemos aceitar é código produzido por um modelo indo direto para um commit sem ser lido, sem que suas redundâncias ou erros tenham sido corrigidos. Contribuições assim atrasam a conversa de revisão e tornam mais difícil fazer um pull request avançar.

Se a IA participou da forma como você trabalhou, siga as regras abaixo.

### Regras: {#rules}

1. **Você deve informar, na sua issue ou no seu pull request inicial, que usou IA/LLM, além das ferramentas/modelos que usou.**
2. Você deve entender cada linha de código escrita pela IA e saber o que a IA fez.
3. Quando um revisor perguntar o motivo de uma alteração, você deve ser capaz de explicá-lo por conta própria, independentemente de ter sido você ou a IA quem escreveu. A substância das suas respostas às perguntas dos mantenedores e aos comentários de revisão deve vir do seu próprio entendimento: você pode usar IA/LLM apenas para traduzir ou polir a redação, não para gerar a resposta por você.
4. O seu PR não deve conter ciclos repetidos como `AI generated -> fixed -> fixed -> fixed`. Isso pode indicar que você não revisou o código gerado pela IA, mas deixou a IA corrigir os problemas à medida que apareciam, repetidamente.
5. Você deve revisar pessoalmente todo código, texto e outro conteúdo gerado por IA/LLM antes de pedir proativamente a revisão de qualquer membro.
6. Você não deve atribuir commits a IA/LLM, inclusive por meio de trailers como "Assisted-by", "Co-developed-by" ou semelhantes.
7. Não escreva mensagens de commit longas demais. Informações importantes devem ir na descrição do PR, e não em mensagens de commit que ficam recolhidas.
8. Se você não quiser ou não puder cumprir tudo o que está acima, feche a sua issue ou o seu pull request.

Obrigado!

## Cabeçalhos de licença {#license-headers}

Todo arquivo de código-fonte (`.go`, `.js`, `.mjs`, `.ts`, `.tsx`, `.kt`, `.kts`, `.sh`, `.py`, `.css`) deve incluir um cabeçalho de licença SPDX. Depois de criar arquivos novos, execute:

```bash
make license-add
```

Isso adiciona o cabeçalho exigido automaticamente. O CI rejeita PRs com cabeçalhos ausentes.

## Verificações de qualidade do código {#code-quality-checks}

Antes de abrir um PR:

```bash
make check      # format, lint, and verify license headers
make test       # race-enabled, runs in CI on every push
make build      # smoke test the binary builds
```

O CI executa o mesmo conjunto a cada push; nada de surpresas.

## Adicionando novas ferramentas {#adding-new-tools}

Esta seção trata de alterações no código-fonte do agente nativo, e não de configuração
em tempo de execução. Valide alterações nas ferramentas principais com testes e benchmarks. Para
contexto de negócio externo, use [servidores MCP](../mcp/).

Uma ferramenta tem duas partes:

1. **Definição em JSON** em
   [`internal/config/toolsconfig/tools.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json):
   o nome, a descrição e os parâmetros em JSON Schema que o LLM vê.
2. **Provider em Go** registrado em `internal/tool/definitions.go` com
   a implementação de fato.

As duas precisam existir para que o nome de uma nova ferramenta funcione. Veja [Ferramentas](../tools/)
para as seis existentes e use-as como modelo.

Selecione a ferramenta no array `MAIN_TASK.tools` de cada template aplicável. A revisão
e a varredura têm listas separadas; mantenha a ordem delas estável, porque ela afeta a
requisição ao modelo. Para descrever uma ferramenta durante o planejamento da revisão sem permitir
chamadas, adicione-a a `PLAN_TASK.tool_references`. As definições de ferramentas não
podem conter flags de pertencimento a tarefas, e o nome de uma definição deve coincidir com o
nome da entrada no catálogo.

Essas listas selecionam definições para as requisições ao modelo; elas não são um sandbox de execução.
A descoberta de MCP e os protocolos de conclusão/filtro específicos da revisão continuam sob
responsabilidade dos adaptadores de tarefa atuais. Outras tarefas auxiliares não usam esses vínculos
de catálogo; campos `tools` ou `tool_references` não suportados são rejeitados, em vez de
ignorados silenciosamente.

## Adicionando novos padrões de regras {#adding-new-rule-patterns}

Edite `internal/config/rules/system_rules.json` para associar um novo glob a um
documento de regras e adicione o markdown correspondente em
`internal/config/rules/rule_docs/`. Os documentos de regras são um arquivo por
padrão (em inglês). A configuração `language` só acrescenta ao prompt de sistema
uma diretiva que instrui o modelo a responder naquele idioma; ela
não troca os arquivos dos documentos de regras.

## Processo de PR {#pr-process}

1. **Abra primeiro uma issue para mudanças grandes.** Alinhar a abordagem
   antes é melhor do que descobrir o desalinhamento na revisão de código.
2. **Uma alteração lógica por PR.** Se você tem duas correções sem relação,
   envie dois PRs.
3. **Atualize os testes.** Mudanças de comportamento precisam de cobertura de testes; o `make test`
   tem que passar.
4. **Atualize a documentação.** Se a alteração afeta flags, chaves de configuração ou o
   pipeline de revisão, atualize este site de documentação (em [`pages/src/content/docs/`](https://github.com/alibaba/open-code-review/tree/main/pages/src/content/docs))
   e qualquer ajuda inline relevante.
5. **Preencha o template de PR.** Um mantenedor vai revisar, normalmente
   em alguns dias úteis.

## Como escrever guias de uso {#writing-guides}

Comece pela tarefa, um exemplo executável e o resultado esperado. Mantenha opções e padrões na referência e detalhes internos no guia de contribuição. Atualize as traduções em `pages/src/content/docs/` e preserve os IDs dos títulos vinculados.

## Dicas para revisões de PR mais rápidas {#tips-for-faster-pr-reviews}

Quer que o seu PR seja revisado e mesclado rapidamente? Estas práticas ajudam:

- **Assine o CLA logo**: muitos contribuidores de primeira viagem ficam travados porque não veem o comentário do bot do CLA. Assine o Contributor License Agreement assim que o bot pedir; o seu PR não pode ser mesclado sem isso.
- **Garanta que todas as verificações de CI passem**: PRs com verificações falhando não serão revisados. Execute `make test` e `make build` localmente antes do push para encontrar problemas cedo.
- **Mantenha as alterações focadas e pequenas**: um PR que faz bem uma única coisa é muito mais fácil de revisar do que um que mistura alterações sem relação entre si. PRs menores são revisados mais rápido e têm menos chance de precisar de várias rodadas de revisão.
- **Escreva uma descrição clara e precisa**: explique *o que* mudou e *por quê*. A descrição deve refletir o diff real; os revisores perdem a confiança quando os dois não batem. Se o escopo mudou durante o desenvolvimento, atualize a descrição antes de pedir revisão.
- **Inclua testes para mudanças de comportamento**: funcionalidades novas ou correções de bugs sem testes levantam dúvidas. Os testes demonstram a correção e ajudam os revisores a entender o comportamento pretendido.
- **Siga os padrões de código existentes**: acompanhe o estilo, as convenções de nomes e a arquitetura do código ao redor. A consistência reduz a carga cognitiva dos revisores e evita comentários de revisão apenas sobre estilo.
- **Responda aos comentários rapidamente**: quando um revisor pedir alterações, trate-as logo para manter o ciclo de revisão curto. Se discordar, explique o seu raciocínio em vez de ignorar o comentário.

## Contributor License Agreement (CLA) {#contributor-license-agreement-cla}

O projeto exige o Alibaba Open Source CLA. Na primeira vez que você
abrir um PR, um bot vai publicar um link; assine eletronicamente (leva um
minuto). Os PRs seguintes não exigem uma nova assinatura.

## Primeira contribuição? {#first-contribution}

Procure issues com as labels
[`good first issue`](https://github.com/alibaba/open-code-review/labels/good%20first%20issue)
ou [`help wanted`](https://github.com/alibaba/open-code-review/labels/help%20wanted).
A maioria é pequena, autocontida e tem contexto suficiente na descrição
da issue para você começar.
