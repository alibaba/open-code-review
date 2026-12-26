# Como contribuir com o OpenCodeReview

Obrigado pelo seu interesse em contribuir com o OpenCodeReview! Toda contribuição é importante, seja corrigir um erro de digitação, relatar um bug ou implementar uma nova funcionalidade.

[English Version](../../CONTRIBUTING.md) | [简体中文版](CONTRIBUTING.zh-CN.md) | [日本語版](CONTRIBUTING.ja-JP.md) | [한국어](CONTRIBUTING.ko-KR.md) | [Русский](CONTRIBUTING.ru-RU.md) | [Türkçe](CONTRIBUTING.tr-TR.md) | [Tiếng Việt](CONTRIBUTING.vi-VN.md) | [Bahasa Indonesia](CONTRIBUTING.id-ID.md) | Português (Brasil)

## Código de conduta

Ao participar deste projeto, você concorda em manter um ambiente respeitoso e inclusivo. Seja gentil e construtivo em todas as interações.

## Formas de contribuir

Há muitas formas de contribuir além de escrever código:

- **Relatar bugs**: encontrou algo quebrado? Abra uma issue com os passos para reproduzir o problema.
- **Sugerir funcionalidades**: tem uma ideia de melhoria? Você pode iniciar uma conversa no [GitHub Discussions](https://github.com/alibaba/open-code-review/discussions/categories/ideas) ou abrir uma issue de [Feature Request](https://github.com/alibaba/open-code-review/issues/new?template=feature_request.yml).
- **Melhorar a documentação**: corrija erros de digitação, deixe explicações mais claras ou adicione exemplos. Você também pode abrir uma [Documentation Issue](https://github.com/alibaba/open-code-review/issues/new?template=docs_report.yml) para relatar problemas.
- **Revisar pull requests**: ajude a revisar o código de outros contribuidores.
- **Escrever código**: corrija bugs, adicione funcionalidades ou melhore o desempenho.

## Primeiros passos

### Pré-requisitos

- [Go 1.26.10+](https://go.dev/dl/)
- [Git](https://git-scm.com/)
- [Make](https://www.gnu.org/software/make/)

### Configuração

```bash
# 1. Fork the repository on GitHub

# 2. Clone your fork
git clone https://github.com/<your-username>/open-code-review.git
cd open-code-review

# 3. Add upstream remote (for syncing updates from the main repo)
git remote add upstream https://github.com/alibaba/open-code-review.git

# 4. Build the project
make build

# 5. Run tests
make test
```

Se tudo passar, você está pronto para contribuir.

> **Observação:** o remote `upstream` é somente leitura para contribuidores: ele serve para trazer as últimas alterações do repositório principal. Não é possível fazer push direto para o upstream. Todos os commits devem ser enviados para o seu fork (`origin`) e submetidos por meio de Pull Request.

### Finais de linha

Este projeto exige finais de linha LF por meio do `.gitattributes`. Configure o Git para normalizar os finais de linha automaticamente:

```bash
git config core.autocrlf input
```

Isso garante que qualquer CRLF seja convertido em LF no commit, evitando problemas de final de linha no CI.

## Fluxo de desenvolvimento

### Branches

Crie uma branch de funcionalidade a partir da `main`:

```bash
git checkout main
git pull upstream main
git checkout -b feat/your-feature-name
```

Use prefixos para indicar o tipo de alteração:

| Prefixo     | Finalidade                                  |
| ----------- | ------------------------------------------- |
| `feat/`     | Nova funcionalidade                         |
| `fix/`      | Correção de bug                             |
| `docs/`     | Somente documentação                        |
| `refactor/` | Refatoração de código (sem mudar o comportamento) |
| `test/`     | Adição ou atualização de testes             |
| `chore/`    | Alterações de build, CI ou ferramentas      |

### Mensagens de commit

Siga o formato [Conventional Commits](https://www.conventionalcommits.org/):

```
<type>(<scope>): <short summary>

[optional body]
```

Exemplos:

```
feat(viewer): add session search
fix(llm): handle timeout errors in Anthropic API calls
docs(README): update configuration examples
```

O `PR Commit Policy` verifica o título do PR e a mensagem completa de cada commit,
incluindo o corpo, sem diferenciar maiúsculas de minúsculas. Não inclua `[skip ci]`, `[ci skip]`, `[no ci]`,
`[skip actions]`, `[actions skip]` nem uma linha `skip-checks: true` / `skip-checks:true`.

Para corrigir falhas, edite o título do PR ou reescreva as mensagens de commit afetadas na sua
branch de contribuição. Adicionar um novo commit limpo não remove as violações anteriores.
As descrições de PR podem mencionar estas instruções e não são verificadas.

### Cabeçalhos de licença

Todo arquivo de código-fonte (`.go`, `.js`, `.mjs`, `.ts`, `.tsx`, `.kt`, `.kts`, `.sh`, `.py`, `.css`) deve incluir um cabeçalho de licença SPDX. Depois de criar arquivos novos, execute:

```bash
make license-add
```

Isso adiciona o cabeçalho exigido automaticamente. O CI rejeita PRs com cabeçalhos ausentes.

### Qualidade do código

Antes de enviar suas alterações, garanta que elas passam em todas as verificações:

```bash
# Format, lint, and verify license headers
make check

# Run tests with race detection
make test

# Build successfully
make build
```

### Estrutura do projeto

```
├── acp/                  # ACP adapter for the CLI
├── bin/                  # NPM wrapper
├── cmd/opencodereview/   # CLI entry point
├── docs/                 # Localized README and CONTRIBUTING
├── examples/             # CI/CD integration examples
├── extensions/           # Editor extensions (VS Code and IDEA)
├── imgs/                 # Logo, benchmark, and highlight images
├── internal/
│   ├── agent/            # Review agent logic
│   ├── chatgptauth/      # ChatGPT OAuth and credential management
│   ├── config/           # Configuration management
│   ├── delegate/         # Delegation-mode review specs (no LLM)
│   ├── diff/             # Git diff parsing
│   ├── gitcmd/           # Bounded git subprocess runner
│   ├── llm/              # LLM API client (Anthropic, Bedrock & OpenAI)
│   ├── llmloop/          # Shared per-subtask tool-use loop
│   ├── mcp/              # MCP server client and tool adapter
│   ├── model/            # Data models
│   ├── pathutil/         # Canonical paths and containment checks
│   ├── release/          # Release asset URL naming checks
│   ├── scan/             # Full-file code review (ocr scan)
│   ├── session/          # Review session management
│   ├── stdout/           # Swappable stdout writer
│   ├── suggestdiff/      # Line-level diffs for suggestion rendering
│   ├── telemetry/        # OpenTelemetry integration
│   ├── tool/             # Built-in tools (file_read, code_search, etc.)
│   └── viewer/           # WebUI session viewer
├── npm/                  # Per-platform optional binary packages
├── pages/                # Landing page
├── plugins/              # Coding agent plugins
├── scripts/              # Install, publish, and check scripts
└── skills/               # Agent skill manifests
```

## Desenvolvimento com auxílio de IA

Usar IA para ajudar no seu desenvolvimento é muito bem-vindo, e ficamos felizes se isso facilitar a sua contribuição. O que não podemos aceitar é código produzido por um modelo indo direto para um commit sem ser lido, sem que suas redundâncias ou erros tenham sido corrigidos. Contribuições assim atrasam a conversa de revisão e tornam mais difícil fazer um pull request avançar.

Se a IA participou da forma como você trabalhou, siga as regras abaixo.

### Regras:

1. **Você deve informar, na sua issue ou no seu pull request inicial, que usou IA/LLM, além das ferramentas/modelos que usou.**
2. Você deve entender cada linha de código escrita pela IA e saber o que a IA fez.
3. Quando um revisor perguntar o motivo de uma alteração, você deve ser capaz de explicá-lo por conta própria, independentemente de ter sido você ou a IA quem escreveu. A substância das suas respostas às perguntas dos mantenedores e aos comentários de revisão deve vir do seu próprio entendimento: você pode usar IA/LLM apenas para traduzir ou polir a redação, não para gerar a resposta por você.
4. O seu PR não deve conter ciclos repetidos como `AI generated -> fixed -> fixed -> fixed`. Isso pode indicar que você não revisou o código gerado pela IA, mas deixou a IA corrigir os problemas à medida que apareciam, repetidamente.
5. Você deve revisar pessoalmente todo código, texto e outro conteúdo gerado por IA/LLM antes de pedir proativamente a revisão de qualquer membro.
6. Você não deve atribuir commits a IA/LLM, inclusive por meio de trailers como "Assisted-by", "Co-developed-by" ou semelhantes.
7. Não escreva mensagens de commit longas demais. Informações importantes devem ir na descrição do PR, e não em mensagens de commit que ficam recolhidas.
8. Se você não quiser ou não puder cumprir tudo o que está acima, feche a sua issue ou o seu pull request.

Obrigado!

## Contribuindo com a documentação

A documentação é uma parte essencial do OpenCodeReview. Recebemos com prazer melhorias nos arquivos README, nos comentários do código, nos exemplos de configuração e em qualquer texto voltado ao usuário.

### O que conta como contribuição de documentação

- Corrigir erros de digitação, erros gramaticais ou links quebrados
- Deixar mais claras explicações confusas ou adicionar contexto que falta
- Adicionar exemplos de uso para comandos ou opções de configuração
- Atualizar conteúdo desatualizado (por exemplo, depois de uma mudança de funcionalidade)
- Traduzir ou melhorar os arquivos README e os guias de contribuição localizados em `docs/i18n/`

### Fluxo da documentação

1. Se você encontrar um problema, mas não pretende corrigi-lo, abra uma [Documentation Issue](https://github.com/alibaba/open-code-review/issues/new?template=docs_report.yml).
2. Se quiser corrigi-lo, faça um fork do repositório, faça suas alterações e envie um PR com o prefixo de branch `docs/` (por exemplo, `docs/fix-config-example`).
3. PRs apenas de documentação não exigem alterações em testes, mas confira se os comandos ou trechos de código incluídos estão corretos.

### Arquivos de documentação

| Arquivo                           | Finalidade                                  |
| --------------------------------- | ------------------------------------------- |
| `README.md`                       | Documentação principal do projeto (inglês)  |
| `docs/i18n/README.zh-CN.md`       | Tradução para chinês                        |
| `docs/i18n/README.ja-JP.md`       | Tradução para japonês                       |
| `docs/i18n/README.ko-KR.md`       | Tradução para coreano                       |
| `docs/i18n/README.ru-RU.md`       | Tradução para russo                         |
| `docs/i18n/README.tr-TR.md`       | Tradução para turco                         |
| `docs/i18n/README.fr-FR.md`       | Tradução para francês                       |
| `docs/i18n/README.vi-VN.md`       | Tradução para vietnamita                    |
| `docs/i18n/README.id-ID.md`       | Tradução para indonésio                     |
| `docs/i18n/README.pt-BR.md`       | Tradução para português do Brasil           |
| `CONTRIBUTING.md`                 | Guia de contribuição (inglês)               |
| `docs/i18n/CONTRIBUTING.zh-CN.md` | Guia de contribuição (chinês)               |
| `docs/i18n/CONTRIBUTING.ja-JP.md` | Guia de contribuição (japonês)              |
| `docs/i18n/CONTRIBUTING.ko-KR.md` | Guia de contribuição (coreano)              |
| `docs/i18n/CONTRIBUTING.ru-RU.md` | Guia de contribuição (russo)                |
| `docs/i18n/CONTRIBUTING.tr-TR.md` | Guia de contribuição (turco)                |
| `docs/i18n/CONTRIBUTING.vi-VN.md` | Guia de contribuição (vietnamita)           |
| `docs/i18n/CONTRIBUTING.id-ID.md` | Guia de contribuição (indonésio)            |
| `docs/i18n/CONTRIBUTING.pt-BR.md` | Guia de contribuição (português do Brasil)  |

## Enviando alterações

### Abrindo uma issue

Antes de trabalhar em uma alteração significativa, abra primeiro uma issue para discutir a abordagem. Isso evita trabalho duplicado e garante que a sua contribuição esteja alinhada com a direção do projeto.

Ao relatar um bug, inclua:

1. A versão do OpenCodeReview (`ocr version`)
2. O sistema operacional e a arquitetura
3. Os passos para reproduzir
4. O comportamento esperado e o comportamento real
5. Logs ou mensagens de erro relevantes

### Processo de pull request

1. **Mantenha os PRs focados**: uma alteração lógica por PR. Se você tiver várias alterações independentes, envie PRs separados.
2. **Escreva testes**: adicione ou atualize testes para qualquer mudança de comportamento.
3. **Atualize a documentação**: se a sua alteração afeta o comportamento visível ao usuário, atualize a documentação correspondente.
4. **Assine o CLA**: todos os contribuidores devem assinar o Contributor License Agreement antes que o PR possa ser mesclado (veja abaixo).
5. **Preencha o template de PR**: descreva o que a sua alteração faz e por quê.

### Formato do título do PR

Use o mesmo formato Conventional Commits das mensagens de commit:

```
feat(viewer): add session search
```

### Processo de revisão

- Um mantenedor vai revisar o seu PR, normalmente em alguns dias úteis.
- Podemos pedir alterações: isso é normal e colaborativo, não uma disputa.
- Depois de aprovado, um mantenedor fará o merge do seu PR.

## Dicas para revisões de PR mais rápidas

Quer que o seu PR seja revisado e mesclado rapidamente? Estas práticas ajudam:

- **Assine o CLA logo**: muitos contribuidores de primeira viagem ficam travados porque não veem o comentário do bot do CLA. Assine o Contributor License Agreement assim que o bot pedir; o seu PR não pode ser mesclado sem isso.
- **Garanta que todas as verificações de CI passem**: PRs com verificações falhando não serão revisados. Execute `make test` e `make build` localmente antes do push para encontrar problemas cedo.
- **Mantenha as alterações focadas e pequenas**: um PR que faz bem uma única coisa é muito mais fácil de revisar do que um que mistura alterações sem relação entre si. PRs menores são revisados mais rápido e têm menos chance de precisar de várias rodadas de revisão.
- **Escreva uma descrição clara e precisa**: explique *o que* mudou e *por quê*. A descrição deve refletir o diff real; os revisores perdem a confiança quando os dois não batem. Se o escopo mudou durante o desenvolvimento, atualize a descrição antes de pedir revisão.
- **Inclua testes para mudanças de comportamento**: funcionalidades novas ou correções de bugs sem testes levantam dúvidas. Os testes demonstram a correção e ajudam os revisores a entender o comportamento pretendido.
- **Siga os padrões de código existentes**: acompanhe o estilo, as convenções de nomes e a arquitetura do código ao redor. A consistência reduz a carga cognitiva dos revisores e evita comentários de revisão apenas sobre estilo.
- **Responda aos comentários rapidamente**: quando um revisor pedir alterações, trate-as logo para manter o ciclo de revisão curto. Se discordar, explique o seu raciocínio em vez de ignorar o comentário.

## Contributor License Agreement (CLA)

Exigimos que todos os contribuidores assinem o Alibaba Open Source Contributor License Agreement antes de podermos mesclar as suas contribuições. Isso garante que o projeto possa ser distribuído nos termos da sua licença.

Quando você abrir o seu primeiro PR, um bot do CLA vai publicar um comentário com instruções. Basta seguir o link para assinar eletronicamente; leva só um minuto.

## Contribuidores de primeira viagem

É novo no projeto? Procure issues com as labels:

- [`good first issue`](https://github.com/alibaba/open-code-review/labels/good%20first%20issue): tarefas pequenas e bem delimitadas, ideais para começar.
- [`help wanted`](https://github.com/alibaba/open-code-review/labels/help%20wanted): issues em que a ajuda da comunidade é muito bem-vinda.

Algumas boas áreas para começar:

- Melhorar as mensagens de erro e a saída da CLI
- Escrever testes para trechos de código ainda não testados
- Melhorias na documentação

## Comunidade

- **Relatos de bugs**: [GitHub Issues](https://github.com/alibaba/open-code-review/issues)
- **Sugestões de funcionalidades**: [GitHub Discussions (Ideas)](https://github.com/alibaba/open-code-review/discussions/categories/ideas) ou uma [issue de Feature Request](https://github.com/alibaba/open-code-review/issues/new?template=feature_request.yml)
- **Dúvidas e ajuda**: se tiver qualquer dúvida sobre o uso do OpenCodeReview, fique à vontade para perguntar no [GitHub Discussions](https://github.com/alibaba/open-code-review/discussions)

## Licença

Ao contribuir com o OpenCodeReview, você concorda que as suas contribuições serão licenciadas sob a [Apache License 2.0](../../LICENSE).
