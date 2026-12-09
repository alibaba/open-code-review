---
title: Revisão com base em requisitos
sidebar:
  order: 8
---

Informe ao OCR os critérios de aceitação de uma alteração para que ele revise o
comportamento de negócio junto com os defeitos de código. O fluxo recomendado
mantém os requisitos em um arquivo Markdown local e o passa com `--background-file`.

## Arquivo de requisitos de uma alteração {#requirements-file-for-a-change}

Para uma única alteração, salve um arquivo Markdown local e conciso, como
`docs/requirements/checkout.md`:

```markdown
# Checkout requirements

Scope: src/checkout/**
Review changes against these criteria and cite the requirement ID in findings.

- PAY-1: Reject checkout when the cart is empty.
- PAY-2: Calculate the total on the server; never trust a client-supplied total.
- PAY-3: A repeated idempotency key must not create a second charge.

Out of scope: refunds and subscription billing.
```

Na raiz do repositório, com o OCR configurado e a `main` disponível, execute:

```bash
ocr review --from main --to HEAD --background-file docs/requirements/checkout.md
```

O `--background-file` fornece contexto para a revisão inteira. Caminhos relativos são resolvidos
a partir da **raiz do repositório**, mesmo quando você executa o OCR em um subdiretório;
caminhos absolutos também funcionam. Se você também passar `--background`, o arquivo tem
prioridade e o texto inline é ignorado. Mantenha o arquivo focado: o OCR emite um aviso acima de
2.000 caracteres e rejeita conteúdo acima de 8.000 caracteres, contados depois da
sanitização. O arquivo de entrada deve ter no máximo 1 MiB e não pode ficar vazio depois da sanitização.

## Requisitos vindos de uma base de conhecimento interna {#requirements-from-an-internal-knowledge-base}

Para uma base de conhecimento interna, exporte os requisitos, as restrições e os
critérios de aceitação relevantes para um arquivo Markdown local e conciso e passe-o com
`--background-file`. Apenas citar um arquivo ou colocar um link remoto no texto de contexto
não carrega esse documento automaticamente nem segue os seus links. Inclua
os critérios de fato e confira os apontamentos com a especificação e os testes.

## Limitações {#limitations}

O OCR recebe os requisitos como contexto de uma única revisão. Hoje ele não tem uma
forma específica de associar documentos de referência a um módulo ou diretório
independentemente das regras de revisão: as regras por caminho escolhem qual texto de regra se aplica aos
arquivos correspondentes, então não são um mecanismo para anexar material de referência.
Se o caso de uso da base de conhecimento amadurecer, um suporte específico pode ser projetado
separadamente.

## Veja também {#see-also}

- [Referência da CLI](../cli-reference/): `ocr review --background-file` e as demais flags de revisão.
- [Regras de revisão](../review-rules/): as camadas de regras, as regras por caminho e a resolução de regras.
