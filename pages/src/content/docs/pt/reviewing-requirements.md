---
title: Revisão com base em requisitos
---

Descreva o comportamento esperado nesta revisão em uma frase ou em um arquivo de requisitos. Para convenções permanentes, use regras do projeto.

```bash
ocr review --background "Reject orders with an empty cart."
```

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

O arquivo de requisitos vale apenas para esta execução. Ele não é anexado automaticamente a alterações futuras no mesmo diretório.

## Veja também {#see-also}

- [Referência da CLI](../cli-reference/): `ocr review --background-file` e as demais flags de revisão.
- [Regras de revisão](../review-rules/): as camadas de regras, as regras por caminho e a resolução de regras.
