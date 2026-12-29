---
title: Revisão de código
---

Use `ocr review` para alterações e `ocr scan` para arquivos inteiros, mesmo sem alterações. [Varredura de arquivos](../scan/)

## Alterações locais {#workspace}

Confira os arquivos selecionados e as exclusões sem chamar o modelo:

```bash
ocr review --preview
```

Inclui alterações preparadas e não preparadas e arquivos não rastreados que o Git não ignora. Confira o motivo da exclusão antes de alterar as regras.

Configure um modelo antes da revisão nativa. O OCR envia as alterações selecionadas e o contexto relevante ao provedor. [Configuração do modelo](../configuration/)

```bash
ocr review
```

## Revisão de uma branch {#branch}

```bash
ocr review --from main --to HEAD
```

Revise os commits desde a divergência de `main`, sem alterações locais não confirmadas. Substitua `main` pela branch de base.

## Um único commit {#commit}

```bash
ocr review --commit HEAD
```

Para uma alteração anterior, troque `HEAD` pelo hash do commit.

## Analise o impacto das mudanças {#analysis}

A revisão procura defeitos. Adicione `--analysis` para investigar em paralelo **o que muda no comportamento, quem é afetado e o que verificar antes do merge**.

Por exemplo, um PR muda de `200` para `400` a resposta a uma tentativa de finalizar uma compra com o carrinho vazio. Mesmo que a mudança seja intencional, os clientes antigos conseguem tratar o erro?

Na branch do PR, execute o comando para comparar com a branch de destino, `main`:

```bash
ocr review --from main --analysis
```

Também é possível analisar alterações locais (`ocr review --analysis`) ou um único commit (`ocr review --commit HEAD --analysis`).

Execute `ocr viewer` e abra a sessão. A aba **Review** lista os problemas e a aba **Analysis** mostra o relatório de impacto. Clique no número de uma referência para conferir as evidências.

> A análise consome tokens adicionais e não pode ser combinada com `--preview`, `--resume` ou `--format sarif`. Verifique o status de **Analysis** separadamente, pois a revisão pode ser bem-sucedida sem que a análise termine.

## Forneça contexto {#context}

Descreva o comportamento esperado nesta revisão em uma frase ou em um arquivo de requisitos. Para convenções permanentes, use regras do projeto.

```bash
ocr review --background "Reject orders with an empty cart."
```

```bash
ocr review --background-file requirements.md
```

[Revisão com base em requisitos](../reviewing-requirements/) · [Regras de revisão](../review-rules/)

## Velocidade e profundidade {#effort}

Use `low` para uma resposta rápida. O padrão é `medium`. Em mudanças críticas, `high` permite mais rodadas, o que pode consumir mais tempo e tokens.

```bash
ocr review --effort low
```

## Entenda o resultado {#results}

Confira a contagem de arquivos e os avisos. Zero comentários não significa que todos os arquivos foram revisados. Se a revisão foi ignorada, confira a prévia. Se foi parcial, verifique o que faltou.

Confira cada sugestão pelo caminho e pela linha do código. Abra a sessão para comparar resultados e marcar correções. [Visualizador de sessões](../viewer/)

## Retome uma execução interrompida {#resume}

Encontre o ID da sessão e repita o escopo original. Se a entrada mudou, inicie uma nova execução.

```bash
ocr session list
ocr review --resume <session-id>
```

[Referência da CLI](../cli-reference/) · [FAQ](../faq/)
