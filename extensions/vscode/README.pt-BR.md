<p align="center">
  <a href="README.md">English</a> | <a href="README.zh-CN.md">简体中文</a> | <a href="README.ja-JP.md">日本語</a> | <a href="README.ko-KR.md">한국어</a> | <a href="README.ru-RU.md">Русский</a> | Português (Brasil)
</p>

# Open Code Review (extensão para VS Code)

Uma extensão de revisão de código para o VS Code construída sobre a CLI [`open-code-review`](https://www.npmjs.com/package/@alibaba-group/open-code-review) (`ocr`). Ela recria a experiência do protótipo com uma WebView em Preact e leva a revisão de código com IA para dentro do editor: inicie revisões pela barra lateral, acompanhe os logs em tempo real e aplique, descarte ou marque como falso positivo cada comentário direto no código, sempre sincronizado com a barra lateral nos dois sentidos.

---

## Recursos

- **Três modos de revisão**: alterações do workspace, comparação entre branches (`--from` / `--to`) e um único commit (`--commit`).
- **Seleção de projeto**: em um espaço de trabalho com várias pastas raiz, use **Projeto** acima dos modos de revisão para escolher uma pasta. A prévia dos arquivos, a revisão e os comentários em linha usam o repositório Git dessa pasta. A troca de projeto limpa os resultados e as seleções anteriores e fica desativada durante a revisão.
- **Prévia dos arquivos a revisar**: lista os arquivos alterados a partir do estado atual do Git; clique em um arquivo para ver as alterações na visualização de diff nativa.
- **Prompt de revisão personalizado**: opcionalmente, acrescente uma dica `--background` à revisão atual.
- **Logs em tempo real**: acompanhe a saída da CLI durante a revisão e cancele quando quiser.
- **Resultados com sincronização nos dois sentidos**: ao terminar, os cards de comentários aparecem na barra lateral enquanto as CommentThreads são exibidas no editor; as ações de aplicar, descartar e marcar como falso positivo ficam sincronizadas nos dois lados.
- **Estados vazio, cancelado e com falha**: telas próprias para quando não há problemas, quando o usuário cancela e quando a CLI falha (as falhas podem ser repetidas e mostram o erro real retornado pela CLI).
- **Gerenciamento da configuração**: veja e edite a configuração do provedor de LLM dentro da extensão (persistida via `ocr config set`).
- **Troca de modelo e teste de conectividade**: troque de modelo e teste a conexão com o LLM pela barra de status.

---

## Pré-requisitos

1. Instale a CLI `ocr` globalmente:

   ```bash
   npm i -g @alibaba-group/open-code-review
   ```

2. Configure um LLM funcional (endpoint, chave de API, modelo). Faça isso direto pela CLI ou na tela de configuração da extensão:

   ```bash
   ocr config set llm.url https://api.anthropic.com/v1/messages
   ocr config set llm.auth_token sk-...
   ocr config set llm.model claude-opus-4-6
   ocr config set llm.use_anthropic true
   ```

   A configuração é gravada em `~/.opencodereview/config.json`.

---

## Desenvolvimento

### Ambiente

- Node.js ≥ 18, com o **Yarn** como gerenciador de pacotes (o repositório inclui um `yarn.lock`).
- VS Code ≥ 1.74.
- A CLI `ocr` disponível globalmente (veja "Pré-requisitos" acima): a extensão é essencialmente uma interface gráfica para o `ocr`.

### Iniciar o ambiente de desenvolvimento

```bash
cd extensions/vscode
yarn install      # install dependencies
yarn watch        # watch-mode dev build (recommended: rebuilds out/ on change)
```

Depois, abra a pasta `extensions/vscode` no VS Code e pressione **F5** para iniciar o
Extension Development Host (a configuração de depuração está em `.vscode/launch.json`). Na nova
janela, abra um projeto com alterações no Git: o ícone do Open Code Review aparece na
barra de atividades e você já pode iniciar uma revisão.

> Depois de editar o código: alterações na WebView exigem **reabrir a barra lateral** na janela do host de desenvolvimento
> (ou executar `Developer: Reload Webviews`); alterações no Extension Host exigem **reiniciar a
> sessão de depuração** (o botão ⟳ na barra de depuração, ou `Cmd+R` na janela do host).

### Scripts

```bash
yarn compile      # one-off dev build (webpack development)
yarn watch        # watch-mode dev build
yarn build        # production build (webpack production; runs automatically before packaging)
yarn test         # run Jest unit tests
yarn lint         # ESLint
yarn package      # produce a distributable .vsix package (see "Build a release package")
```

### Dicas de depuração

- **Mensagens nos dois sentidos**: a WebView e o Extension Host se comunicam via `postMessage`; os
  tipos de mensagem ficam em `extensions/frontend/src/shared/messages.ts`. Os dois lados passam por `dispatch`
  / `handle`; comece por
  aí ao depurar.
- **Chamadas à CLI**: todos os subcomandos do `ocr` rodam via `child_process.spawn` em
  `src/extension/services/CliService.ts`. O `runRaw` rejeita quando a CLI sai com código diferente de zero e inclui
  o texto `Error:` do stderr, o que ajuda a diagnosticar "a revisão falhou / a conexão falhou".
- **Leitura e gravação da configuração**: o `ConfigService` lê `~/.opencodereview/config.json` e delega as gravações ao
  `ocr config set`. Os campos da WebView usam camelCase (por exemplo, `useAnthropic`), enquanto o disco e a CLI usam
  snake_case (por exemplo, `use_anthropic`); a conversão fica em `src/extension/services/configParse.ts`.

---

## Build

### Só compilar os artefatos

```bash
yarn build        # production build (webpack production)
```

Artefatos: `out/extension.js` (Extension Host) + `out/webview.js` (SPA da WebView).

### Gerar um pacote de release (.vsix)

```bash
yarn package      # = vsce package --no-yarn
```

Este comando:

1. Dispara o `vscode:prepublish`, que executa o build de produção `yarn build`;
2. Exclui o código-fonte, os testes e os arquivos de desenvolvimento conforme o `.vscodeignore`;
3. Gera `open-code-review-vscode-<version>.vsix` no diretório atual.

> A ferramenta de empacotamento é o `@vscode/vsce`, instalado como devDependency: não é preciso instalá-lo globalmente
> nem baixar nada. O `--no-yarn` pula a verificação padrão da árvore de dependências npm do vsce (este projeto usa Yarn).

O pacote de release contém só o essencial para rodar: `package.json`, `README.md`,
`resources/icon.svg`, `out/extension.js`, `out/webview.js`.

### Instalar e verificar localmente

```bash
code --install-extension open-code-review-vscode-<version>.vsix
```

Ou no VS Code: painel Extensions → `⋯` no canto superior direito → **Install from VSIX…** → escolha o arquivo `.vsix` gerado.

> Para publicar no Marketplace, use `vsce publish` (exige uma conta de publisher e um PAT);
> para a distribuição do dia a dia, o `.vsix` acima é suficiente.

---

## Arquitetura

A extensão usa um design de **WebView monolítica + Extension Host enxuto**:

- A **WebView** é uma SPA em Preact construída separadamente, a partir do frontend compartilhado em
  `extensions/frontend/` (também usado pelo plugin do IntelliJ IDEA).
- A camada do **Extension Host** é enxuta e cuida apenas das chamadas à CLI, do sistema de arquivos, das operações do Git
  e dos comentários no editor.
- As duas se comunicam via `postMessage`, com tipos TypeScript compartilhados em
  `extensions/frontend/src/shared/` para garantir a segurança de tipos.

```
src/
└── extension/          Extension Host (Node.js): services / providers / commands
```

A WebView e os tipos compartilhados são construídos a partir do frontend compartilhado em `extensions/frontend/` (também
usado pelo plugin do IntelliJ IDEA).

---

## Licença

Apache-2.0
