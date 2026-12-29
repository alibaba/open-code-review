---
title: Contribuir
---

Comece com uma pequena alteração, teste localmente e abra um PR para `main`. Consulte as regras completas em [CONTRIBUTING.md](https://github.com/alibaba/open-code-review/blob/main/docs/i18n/CONTRIBUTING.pt-BR.md).

## Formas de contribuir {#ways-to-contribute}

| Objetivo | Por onde começar |
|---|---|
| Relatar um bug com passos para reproduzi-lo | [Issues](https://github.com/alibaba/open-code-review/issues/new/choose) |
| Discutir uma funcionalidade antes de implementá-la | [Discussions](https://github.com/alibaba/open-code-review/discussions/categories/ideas) |
| Escolher a primeira tarefa | [good first issue](https://github.com/alibaba/open-code-review/labels/good%20first%20issue) |
| Entender o fluxo de revisão | [Arquitetura](../architecture/) · [Ferramentas integradas](../tools/) |
| Adicionar um padrão de regra integrada | [system_rules.json](https://github.com/alibaba/open-code-review/blob/main/internal/config/rules/system_rules.json) · [rule_docs](https://github.com/alibaba/open-code-review/tree/main/internal/config/rules/rule_docs) |
| Implementar uma ferramenta integrada | [tools.json](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json) · [Go](https://github.com/alibaba/open-code-review/tree/main/internal/tool) · [Modelos de tarefa](https://github.com/alibaba/open-code-review/tree/main/internal/config/template) |

## Desenvolvimento local {#local-development}

Instale [Go 1.26.10 ou superior](https://go.dev/dl/), Git e Make. [Faça um fork do repositório](https://github.com/alibaba/open-code-review/fork) e substitua `YOUR_USERNAME` pelo seu nome de usuário do GitHub.

```bash
git clone https://github.com/YOUR_USERNAME/open-code-review.git
cd open-code-review
git remote add upstream https://github.com/alibaba/open-code-review.git
git switch -c docs/clarify-setup
make build
./dist/opencodereview review --commit HEAD --preview
```

A prévia mostra quais arquivos do último commit seriam revisados, sem chamar o modelo. No Windows, use `dist\opencodereview.exe`.

| Comando | Finalidade |
|---|---|
| `make build` | Compilar a CLI em `dist/` |
| `make check` | Formatar e executar verificações estáticas |
| `make test` | Executar testes Go com detecção de condições de corrida |
| `make coverage` | Verificar o mínimo de 90% de cobertura |

Para trabalhar no site, execute `npm install` e `npm run dev` em `pages/`. Os plugins do VS Code e do IntelliJ IDEA ficam em `extensions/`.

## Como escrever a documentação {#writing-guides}

- Comece com a tarefa do leitor, um exemplo executável e o resultado esperado.
- Descreva o comportamento atual do OCR. Deixe as mudanças incompatíveis e as etapas de migração nas notas de versão. Mencione-as no guia apenas se afetarem o uso atual ou a segurança dos dados.
- Atualize todas as traduções em `pages/src/content/docs/` e os links para as páginas alteradas. Execute `npm test` em `pages/` para verificar os links.

## Desenvolvimento com IA {#ai-assisted-development}

- **Informe o uso de IA ao abrir a issue ou o PR**, incluindo ferramentas e modelos. Não atribua commits à IA.
- Entenda cada linha. Revise pessoalmente todo o código e texto gerados antes de pedir revisão. Evite ciclos repetidos de correções por IA.
- Responda aos mantenedores com base no que você entende. Use IA apenas para traduzir ou revisar a redação da resposta.

Se não puder cumprir esses requisitos, feche a issue ou o PR.

## Como enviar um PR {#pull-request}

1. Discuta mudanças grandes em uma issue antes de começar. Limite cada PR a um objetivo. Atualize testes e documentação se o comportamento mudar.
2. Use quebras de linha LF. Adicione cabeçalhos SPDX aos novos arquivos de código com `make license-add`. Execute `make check`, `make test` e `make build`.
3. Siga Conventional Commits nas mensagens de commit e no título do PR. Seja breve, como em `docs(cli): clarify setup`. Não use instruções para pular a CI.
4. Envie a branch para seu fork, preencha o modelo de PR e confira a CI. No primeiro PR, siga o link do bot para assinar o Alibaba Open Source CLA.
