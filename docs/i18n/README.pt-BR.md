<div align="center">
  <a href="https://open-codereview.ai">
    <img src="../../imgs/logo-core.svg" alt="OpenCodeReview logo" width="180" />
  </a>
  <h1>OpenCodeReview</h1>
</div>

<p align="center">
  <a href="https://trendshift.io/repositories/41087?utm_source=repository-badge&amp;utm_medium=badge&amp;utm_campaign=badge-repository-41087" target="_blank" rel="noopener noreferrer">
    <img src="https://trendshift.io/api/badge/repositories/41087" alt="alibaba%2Fopen-code-review | Trendshift" style="width: 280px; height: 60px;" width="280" height="60" />
  </a>
</p>
<p align="center">
  <a href="https://trendshift.io/repositories/41087" target="_blank">
    <img src="https://trendshift.io/api/badge/trendshift/repositories/41087/weekly" alt="alibaba%2Fopen-code-review | Trendshift" style="width: 280px; height: 60px;" width="280" height="60" />
  </a>
  <a href="https://trendshift.io/repositories/41087" target="_blank">
    <img src="https://trendshift.io/api/badge/trendshift/repositories/41087/monthly?language=Go" alt="alibaba%2Fopen-code-review | Trendshift" style="width: 280px; height: 60px;" width="280" height="60" />
  </a>
</p>
<p align="center">
  <a href="https://www.npmjs.com/package/@alibaba-group/open-code-review"><img alt="npm" src="https://img.shields.io/npm/v/@alibaba-group/open-code-review?style=flat-square" /></a>
  <a href="https://github.com/alibaba/open-code-review/actions/workflows/release.yml"><img alt="Build status" src="https://img.shields.io/github/actions/workflow/status/alibaba/open-code-review/release.yml?style=flat-square" /></a>
  <a href="https://app.codecov.io/gh/alibaba/open-code-review"><img alt="Go test coverage" src="https://img.shields.io/codecov/c/github/alibaba/open-code-review/main?style=flat-square" /></a>
  <a href="https://github.com/alibaba/open-code-review/blob/main/LICENSE"><img alt="License" src="https://img.shields.io/github/license/alibaba/open-code-review?style=flat-square" /></a>
  <a href="https://deepwiki.com/alibaba/open-code-review"><img alt="Ask DeepWiki" src="https://img.shields.io/badge/Ask-DeepWiki-blue?style=flat-square" /></a>
  <a href="https://www.bestpractices.dev/projects/13328"><img alt="OpenSSF Best Practices" src="https://img.shields.io/badge/OpenSSF-Gold-D4AF37?style=flat-square" /></a>
</p>
<p align="center">
  <a href="#supported-platforms"><img alt="Windows" src="https://img.shields.io/badge/Windows-supported-blue.svg" /></a>
  <a href="#supported-platforms"><img alt="macOS" src="https://img.shields.io/badge/macOS-supported-blue.svg" /></a>
  <a href="#supported-platforms"><img alt="Linux" src="https://img.shields.io/badge/Linux-supported-blue.svg" /></a>
  <a href="#supported-agents"><img alt="Claude Code" src="https://img.shields.io/badge/Claude_Code-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Codex" src="https://img.shields.io/badge/Codex-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Copilot CLI" src="https://img.shields.io/badge/Copilot_CLI-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Cursor" src="https://img.shields.io/badge/Cursor-supported-blueviolet.svg" /></a>
  <a href="#supported-agents"><img alt="Kimi Code" src="https://img.shields.io/badge/Kimi_Code-supported-blueviolet.svg" /></a>
</p>
<p align="center">
  <a href="../../README.md">English</a> | <a href="README.zh-CN.md">简体中文</a> | <a href="README.ja-JP.md">日本語</a> | <a href="README.ko-KR.md">한국어</a> | <a href="README.ru-RU.md">Русский</a> | <a href="README.tr-TR.md">Türkçe</a> | <a href="README.fr-FR.md">Français</a> | <a href="README.vi-VN.md">Tiếng Việt</a> | <a href="README.id-ID.md">Bahasa Indonesia</a> | <strong>Português (Brasil)</strong>
</p>

---

## O que é o Open Code Review?

O Open Code Review é uma ferramenta de linha de comando (CLI) de revisão de código com IA. Ele nasceu como o assistente oficial interno de revisão de código com IA do Alibaba Group: nos últimos dois anos, atendeu dezenas de milhares de desenvolvedores e identificou milhões de defeitos de código. Depois de ser validado a fundo em escala massiva, foi transformado em um projeto de código aberto para a comunidade. Basta configurar um endpoint de modelo para começar.

Ele lê diffs do Git, envia os arquivos alterados para um LLM configurável por meio de um agente com capacidade de usar ferramentas e gera comentários de revisão estruturados com precisão de linha. O agente consegue ler o conteúdo completo dos arquivos, pesquisar o código-fonte, inspecionar outros arquivos alterados para obter contexto e produzir revisões profundas, e não apenas comentários superficiais sobre o diff. Além da revisão de diffs, o `ocr scan` revisa arquivos inteiros, para auditar bases de código desconhecidas ou diretórios sem um diff relevante.

Visite o [site oficial](https://open-codereview.ai) para mais detalhes.

![Highlights](../../imgs/highlights-pt.png)

## Benchmark

> Aprimoramos continuamente o Open Code Review com base no desempenho da ferramenta no conjunto de avaliação e nas revisões de código que dezenas de milhares de desenvolvedores realizam na Alibaba. Buscamos equilibrar a qualidade das revisões, o consumo de tokens e o tempo de revisão para tornar a ferramenta prática no uso diário em larga escala.

Usamos o [AACR-Bench](https://open-codereview.ai/benchmark) para avaliar a qualidade da revisão de código em pull requests reais de projetos de código aberto em várias linguagens de programação. O conjunto de dados reúne comentários de revisão escritos por desenvolvedores e comentários gerados por diferentes modelos de IA. Os comentários de ambas as fontes passam por uma etapa de limpeza, e engenheiros seniores fazem a validação cruzada das anotações de defeitos.

No AACR-Bench v2.1, usamos **Claude Sonnet 5.5** como modelo avaliador, com o prompt e os parâmetros padrão fornecidos pelo AACR-Bench. Consulte a [classificação](https://open-codereview.ai/benchmark) para ver os detalhes da avaliação de cada versão.

<a href="https://huggingface.co/datasets/Alibaba-Aone/aacr-bench"><img src="https://huggingface.co/favicon.ico" alt="Hugging Face" width="20" height="20" /> Explore o conjunto de dados AACR-Bench no Hugging Face</a>.

| Métrica | O que mede | Por que importa |
|--------|-----------------|----------------|
| **F1** | Média harmônica entre precisão e recall | O melhor número único para a qualidade geral da revisão |
| **Precisão** | Proporção dos problemas relatados que são defeitos reais | Maior = menos alarmes falsos para triar |
| **Recall** | Proporção dos defeitos reais que são encontrados | Maior = menos problemas escapam da revisão |
| **Tempo médio** | Tempo de relógio por revisão | Importa para a latência do pipeline de CI |
| **Tokens médios** | Total de tokens consumidos por revisão | Impacta diretamente o custo de API |

![Benchmark](../../imgs/benchmark-en.png)

## Por que o Open Code Review?

### O problema dos agentes de uso geral

Se você já usou agentes de uso geral, como o Claude Code com Skills, para revisar código, provavelmente já enfrentou estes problemas:

- **Cobertura incompleta**: em conjuntos de alterações maiores, os agentes tendem a "pegar atalhos", revisando só alguns arquivos e deixando outros de fora.
- **Desvio de posição**: os problemas relatados muitas vezes não correspondem ao local real no código, com números de linha ou referências de arquivo fora do alvo.
- **Qualidade instável**: Skills guiadas por linguagem natural são difíceis de depurar, e a qualidade da revisão varia bastante com pequenas mudanças no prompt.

A causa raiz: uma arquitetura guiada apenas por linguagem não impõe restrições rígidas ao processo de revisão.

### Design central: engenharia determinística × agente híbrido

A filosofia central do Open Code Review é combinar engenharia determinística com um agente, cada um cuidando do que faz melhor.

**Engenharia determinística: restrições rígidas**

Nas etapas da revisão que *não podem dar errado*, é a lógica de engenharia, e não o modelo de linguagem, que garante a correção:

- **Seleção precisa de arquivos**: determina exatamente quais arquivos precisam de revisão e quais devem ser filtrados, garantindo que nenhuma alteração importante fique de fora.
- **Agrupamento inteligente de arquivos**: reúne arquivos relacionados em uma única unidade de revisão (por exemplo, `message_en.properties` e `message_zh.properties` ficam juntos). Cada grupo roda como um subagente com contexto isolado, uma estratégia de dividir para conquistar que se mantém estável em conjuntos de alterações muito grandes e permite revisões concorrentes de forma natural.
- **Correspondência detalhada de regras**: associa as regras de revisão às características de cada arquivo, mantendo a atenção do modelo bem focada e eliminando ruído de informação na origem. Em comparação com a orientação de regras puramente por linguagem, a correspondência baseada em motor de templates é mais estável e previsível.
- **Módulos externos de posicionamento e reflexão**: módulos independentes de posicionamento e de reflexão sobre os comentários melhoram de forma sistemática tanto a precisão da localização quanto a precisão do conteúdo dos comentários da IA.

**Agente: tomada de decisão dinâmica**

Os pontos fortes do agente ficam concentrados onde mais importam, nas decisões dinâmicas e na obtenção dinâmica de contexto:

- **Prompts ajustados ao cenário**: templates de prompt profundamente otimizados para revisão de código, que melhoram a eficácia e reduzem o consumo de tokens.
- **Conjunto de ferramentas ajustado ao cenário**: destilado a partir de uma análise profunda dos rastros de chamadas de ferramentas em dados de produção em larga escala, incluindo a distribuição da frequência de chamadas, as taxas de repetição por ferramenta e o impacto de novas ferramentas na cadeia de chamadas como um todo. O resultado é um conjunto de ferramentas feito sob medida, mais estável e previsível para revisão de código do que o kit de ferramentas de um agente genérico.

## Como usar

<a id="supported-platforms"></a>

### Pré-requisitos

- **Sistema operacional:** Windows, macOS ou Linux.
- **Git >= 2.41**: o Open Code Review depende do Git para gerar diffs, pesquisar código e executar operações no repositório.

<a id="supported-agents"></a>

### Agent Skills

Use as skills no Claude Code, Codex, Copilot CLI, Cursor, Google Antigravity, Kimi Code ou em outro agente que suporte Agent Skills e consiga executar comandos locais. Os dois modos exigem **Git >= 2.41** e a **CLI `ocr`**; apenas o modo nativo exige um provedor de modelo para o OCR.

#### 1. Instale as Skills

Execute no projeto que você quer revisar e, no instalador, selecione as skills de que precisa e o seu agente:

```bash
npx skills add alibaba/open-code-review
```

As skills orientam o seu agente a instalar o `ocr` caso ele não esteja presente, de acordo com as permissões do seu ambiente. Você também pode instalá-lo antes com `npm install -g @alibaba-group/open-code-review`. Prefere instalar como plugin ou manualmente? Veja o [guia de configuração por agente](../../plugins/open-code-review/README.md) ou copie as pastas desejadas de [`skills/`](../../skills/) para o diretório de skills do seu agente.

#### 2. Escolha um modo de revisão

| | Modo nativo | Modo de delegação |
|---|---|---|
| Skill | [`open-code-review`](../../skills/open-code-review/SKILL.md) | [`open-code-review-delegate`](../../skills/open-code-review-delegate/SKILL.md) |
| Quem revisa? | O agente de revisão especializado e o pipeline do OCR | O seu agente de código atual, seguindo o pipeline de revisão e as salvaguardas do OCR |
| Modelo e autenticação | A configuração de provedor do próprio OCR | O modelo e a autenticação que o seu agente hospedeiro já usa |
| Escolha quando | Você tem um endpoint de modelo para o OCR e quer o pipeline de revisão completo | Você não tem uma chave de API separada ou quer usar a assinatura/configuração do agente que já tem |

**Não tem uma chave separada? Comece pelo modo de delegação.** Ele dispensa a configuração de provedor do OCR, mas não a autenticação, os limites de uso ou os custos do próprio agente hospedeiro. Uma assinatura do agente hospedeiro não é, automaticamente, uma credencial de API para o modo nativo. No modo de delegação, a CLI e a skill do OCR fornecem juntas o pipeline de revisão e as salvaguardas: seleção de arquivos, resolução de regras, requisitos de cobertura e relatórios estruturados. O agente hospedeiro faz a análise, o posicionamento e o relatório dentro desse fluxo; ele não executa o pipeline nativo completo do OCR.

Para o modo nativo, configure um provedor uma única vez com `ocr config provider` e `ocr config model`. A autenticação depende do provedor; veja [Configuração](https://open-codereview.ai/docs/configuration).

### CLI

#### Instalação

```bash
npm install -g @alibaba-group/open-code-review
```

Após a instalação, o comando `ocr` fica disponível globalmente.

Para outros métodos de instalação (script de instalação, binário do GitHub Release, a partir do código-fonte), veja [Instalação](https://open-codereview.ai/docs/installation).

#### Início rápido

**1. Configure o LLM**

Você precisa configurar um LLM antes de revisar código, a menos que use o [Modo de delegação](https://open-codereview.ai/docs/delegate).

- **O OCR chama o modelo:** `ocr review`, o comando `/open-code-review:review` e a skill `open-code-review` usam a configuração de provedor do próprio OCR, e não o login da sua assinatura Claude Code Team/Pro. Os requisitos de autenticação dependem do provedor; veja [Configuração](https://open-codereview.ai/docs/configuration).
- **O agente hospedeiro chama o modelo:** o comando `/open-code-review:delegate-review` e a skill `open-code-review-delegate` usam o modelo e a autenticação configurados no agente hospedeiro. Nenhuma configuração de LLM ou credencial separada é necessária no OCR. Veja os [passos de instalação do Claude Code](../../plugins/open-code-review/README.md#claude-code).

```bash
ocr config provider          # Select a built-in provider or add a custom one
ocr config model             # Pick a model for the active provider
```

![Model providers](../../imgs/providers.jpg)

A interface interativa guia você pela escolha do provedor, pela inserção da chave de API e pela configuração do modelo e, em seguida, testa a conectividade automaticamente.

Para configuração via CLI, variáveis de ambiente, provedores personalizados e outras configurações avançadas, veja [Configuração](https://open-codereview.ai/docs/configuration).

**2. Revise**

```bash
cd your-project

# Workspace mode — review all staged, unstaged, and untracked changes
ocr review

# Current branch — review changes since it diverged from main (--to defaults to HEAD)
ocr review --from main

# Branch range — reviews feature-branch's changes since it diverged from main (merge-base mode)
ocr review --from main --to feature-branch

# Single commit
ocr review --commit abc123

# Resume an interrupted range or commit review
ocr session list
ocr review --from main --to feature-branch --resume <session-id>

# Full-file scan — review whole files instead of a diff (no git history needed)
ocr scan                          # scan the entire repository
ocr scan --path internal/agent    # scan a directory or specific files
ocr scan --resume <session-id>   # resume an interrupted full-file scan

# Save results to a file (recommended for AI host agents)
ocr review --format json --output result.json

# Delegation mode — let your AI coding agent perform the review itself
# OCR handles file selection and rule resolution; no LLM configuration needed
ocr delegate preview
ocr delegate rule src/main.go src/handler.go
```

`ocr session list` armazena em cache as sessões concluídas. Nem toda alteração invalida o cache. Se você editar apenas o meio de um arquivo de log grande sem alterar o identificador do arquivo, o tamanho, as marcas de tempo nem os trechos verificados no início e no fim, a lista poderá exibir um resumo desatualizado. Exclua `.ocr-list-v1.cache` do diretório de sessões do repositório para recriar o cache na próxima vez que listar as sessões.

## Documentação

A documentação completa está em **[open-codereview.ai/docs](https://open-codereview.ai/docs)**:

- [Início rápido](https://open-codereview.ai/docs/quickstart): instale e faça sua primeira revisão
- [Instalação](https://open-codereview.ai/docs/installation): todas as plataformas e gerenciadores de pacotes
- [Referência da CLI](https://open-codereview.ai/docs/cli-reference): todos os comandos e flags
- [Regras de revisão](https://open-codereview.ai/docs/review-rules): personalize as regras de revisão com filtragem e direcionamento por caminho
- [Configuração](https://open-codereview.ai/docs/configuration): chaves de configuração e variáveis de ambiente
- [Servidor MCP](https://open-codereview.ai/docs/mcp): estenda o agente de revisão com ferramentas externas
- Integrações com agentes de código: escolha a plataforma que você usa
  - [Claude Code](../../plugins/open-code-review/README.md#claude-code): instale um plugin com slash commands de revisão
  - [Codex](../../plugins/open-code-review/README.md#codex): instale um plugin com skills de revisão invocáveis
  - [Copilot CLI](../../plugins/open-code-review/README.md#copilot-cli): instale um plugin com skills de revisão nativa e delegada
  - [Cursor](../../plugins/open-code-review/README.md#cursor): instale um plugin com skills de revisão portáveis
  - [Google Antigravity](../../plugins/open-code-review/README.md#google-antigravity): instale um plugin com skills de revisão nativa e delegada
  - [Kimi Code](../../plugins/open-code-review/README.md#kimi-code): instale um plugin com slash commands e skills de revisão
  - [MiniMax Code](../../plugins/open-code-review/README.md#minimax-code): instale as skills de revisão no MiniMax Code
  - [OpenCode](../../plugins/open-code-review/opencode/README.md): instale ferramentas de revisão nativas e slash commands
  - [QCA Forward](../../plugins/open-code-review/qca/README.md): execute o modo de delegação com o modelo hospedeiro do QCA e um template pronto para publicar
  - [Agentes compatíveis com Skills](https://open-codereview.ai/docs/agent-skill): instale a skill de agente portável
- Modos de execução da revisão: depois da integração, escolha qual LLM faz a revisão
  - [Padrão (gerenciado pelo OCR)](https://open-codereview.ai/docs/configuration): o OCR executa a revisão usando o LLM configurado nele
  - [Modo de delegação](https://open-codereview.ai/docs/delegate): o seu agente de código executa a revisão usando o próprio LLM; nenhuma chave de API do OCR é necessária
- [Integração com CI/CD](https://open-codereview.ai/docs/cicd): integração com GitHub Actions, GitLab CI, GitFlic CI, Gerrit e Azure Pipelines
- [Visualizador de sessões](https://open-codereview.ai/docs/viewer): navegue e reproduza sessões de revisão no navegador, marque comentários como corrigidos ou ignorados e oculte-os enquanto trabalha nos apontamentos
- [Telemetria](https://open-codereview.ai/docs/telemetry): integração com OpenTelemetry para observabilidade
- [FAQ](https://open-codereview.ai/docs/faq): perguntas frequentes e solução de problemas

## Como contribuir

Este projeto existe graças a todas as pessoas que contribuem com ele. Veja o [CONTRIBUTING.pt-BR.md](CONTRIBUTING.pt-BR.md) para configurar o ambiente de desenvolvimento, conhecer as diretrizes de código e saber como enviar pull requests.

<a href="https://github.com/alibaba/open-code-review/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=alibaba/open-code-review" />
</a>

## Licença

[Apache-2.0](../../LICENSE) — Copyright 2026 Alibaba
