---
title: Perguntas frequentes
---

## Configuração e inicialização {#configuration-startup}

### `no valid LLM endpoint configured` {#no-valid-llm-endpoint-configured}

Execute `ocr config provider` no terminal. Para usar o modelo do agente, escolha o modo de delegação. [Configuração do modelo](../configuration/) · [Modo de delegação](../integrations/delegate/)

### `ocr llm test` mostra a origem errada {#ocr-llm-test-shows-the-wrong-source}

Confira `Source`. O provedor salvo tem prioridade sobre o endpoint do ambiente. Use `--provider` para trocar em uma execução. [Configuração avançada](../advanced-configuration/#configuration-file)

### 401 / 403 no `ocr llm test` {#401-403-from-ocr-llm-test}

Confira o provedor, a validade da credencial e o acesso ao modelo. Reconfigure localmente, não no chat do agente.

```bash
ocr llm test
```

### `not a git repository` {#not-a-git-repository}

Execute no repositório Git ou use `--repo /path/to/repo`.

### "No tool calls parsed" (modelos locais / Ollama) {#no-tool-calls-parsed-local-models-ollama}

Verifique se o modelo e o endpoint aceitam chamadas nativas de ferramentas. Para modelos locais lentos, confira o tempo limite. [Configuração avançada](../advanced-configuration/#timeouts)

## Filtragem e regras {#filtering-rules}

### Meu arquivo não está sendo revisado {#my-file-isn-t-being-reviewed}

Acrescente `--preview` ao mesmo comando para ver exclusões sem chamar o modelo. Para o último commit:

```bash
ocr review --commit HEAD --preview
```

[Regras de revisão](../review-rules/#how-files-are-filtered)

### Minha regra personalizada não está sendo aplicada {#my-custom-rule-isn-t-firing}

Confira `Source` e `Pattern`. A primeira regra correspondente vence. Coloque o caminho mais específico antes.

```bash
ocr rules check src/api/user.go
```

## Revisões {#reviews}

### Um arquivo aparece com zero comentários; ele foi mesmo revisado? {#a-file-shows-zero-comments-was-it-actually-reviewed}

Em `ocr viewer`, confira **Files Reviewed** na sessão. Um arquivo revisado pode não ter comentários. [Visualizador de sessões](../viewer/)

### Limite de tokens excedido {#token-threshold-exceeded}

Divida a alteração em commits menores ou exclua arquivos gerados. Tente um escopo menor antes de aumentar os limites.

### Como ativar o planejamento da revisão? {#how-do-i-enable-review-planning}

O planejamento da revisão vem desativado por padrão. Com `ocr review --plan`, o OCR decide se cada grupo precisa de planejamento. A opção vale apenas para esta execução.

### "Max tool requests reached" {#max-tool-requests-reached}

O modelo atingiu o limite de rodadas de ferramentas. Confira erros repetidos antes de aumentar `--max-tools`. [Visualizador de sessões](../viewer/)

### Por que o comando falhou mesmo mostrando resultados? {#some-sub-agents-fail-why-is-the-exit-code-non-zero}

Um timeout ou erro do provedor pode deixar alterações sem revisão. Confira avisos e `manifest.coverage.failed` antes de tentar de novo. [Códigos de saída](../cli-reference/#exit-codes)

## Saída e integração {#output-integration}

### `--audience agent` ainda mostra linhas de progresso {#audience-agent-still-has-progress-lines}

`--audience agent` oculta o progresso, não os erros em stderr. Para salvar o JSON separado:

```bash
ocr review --audience agent --format json -o review.json
```

### `comments: []` {#json-output-is-filesreviewed-0-comments}

`skipped` indica que nada foi revisado. Com `complete`, os arquivos selecionados foram revisados sem apontamentos. [JSON](../cli-reference/#json)

### Onde ficam os JSONLs das sessões? {#where-do-session-jsonls-live}

`<OCR_HOME>/sessions/` (`~/.opencodereview/sessions/`) · [Configuração avançada](../advanced-configuration/)

## Desempenho e custo {#performance-cost}

### Como sei quanto custa cada token? {#how-can-i-tell-what-tokens-cost-what}

`ocr viewer` → **Token Usage** · [Visualizador de sessões](../viewer/) · [Telemetria](../telemetry/)

### Como reduzo as chamadas ao LLM? {#how-do-i-reduce-llm-calls}

Exclua arquivos gerados e use `--effort low` para uma verificação rápida. Para grandes mudanças, limite os tokens e confira a cobertura. [Configuração avançada](../advanced-configuration/)

```bash
ocr review --effort low --exclude '**/generated/**'
```

## Privacidade e segurança {#privacy-security}

### O OCR envia meu código para algum lugar? {#does-ocr-send-my-code-anywhere}

`review` envia as mudanças e o contexto ao provedor; `scan` envia arquivos inteiros. A delegação usa o modelo do agente. Logs locais também podem conter código. [Telemetria](../telemetry/#content-logging)

### Posso ocultar segredos antes de enviá-los ao LLM? {#can-i-redact-secrets-before-they-re-sent-to-the-llm}

O OCR não mascara segredos nos arquivos automaticamente. Remova-os das alterações e do contexto antes do envio. Não publique logs confidenciais em issues.

## Diversos {#misc}

### Onde fica o changelog? {#where-s-the-changelog}

[GitHub Releases](https://github.com/alibaba/open-code-review/releases)

### Como desinstalo? {#how-do-i-uninstall}

[Instalação](../installation/) · [Configuração avançada](../advanced-configuration/)
