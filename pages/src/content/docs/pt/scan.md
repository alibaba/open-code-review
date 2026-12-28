---
title: Varredura de arquivos
---

Use `ocr review` para alterações e `ocr scan` para arquivos inteiros, mesmo sem alterações. [Revisão de código](../review/)

## Comece por um diretório {#directory}

Troque `src` por um caminho relativo à raiz do repositório. Confira a quantidade de arquivos e linhas antes de enviar o conteúdo completo ao modelo.

```bash
ocr scan --path src --preview
```

Confira a seleção, configure o modelo e execute sem `--preview`. [Configuração do modelo](../configuration/)

```bash
ocr scan --path src
```

## Selecione arquivos ou diretórios {#paths}

```bash
ocr scan --path src/api,src/checkout.ts
```

## Exclua arquivos gerados {#exclude}

```bash
ocr scan --path src --exclude '**/generated/**,*.pb.go'
```

[Regras de revisão](../review-rules/)

## Examine todo o repositório {#repository}

Sem `--path`, o OCR examina todos os arquivos elegíveis. Em projetos grandes, confira a prévia e divida por diretório para controlar o uso de tokens.

Use `--max-tokens-budget` para limitar o total de tokens. Confira a cobertura e os avisos, pois o resultado pode ser parcial. [Referência da CLI](../cli-reference/)

```bash
ocr scan --preview
```

```bash
ocr scan
```

## Retome uma execução interrompida {#resume}

Encontre o ID da sessão e repita o escopo original. Se a entrada mudou, inicie uma nova execução.

```bash
ocr session list
ocr scan --path src --resume <session-id>
```

[Visualizador de sessões](../viewer/) · [Referência da CLI](../cli-reference/)
