---
title: Configuração do modelo
---

Configure uma vez para a CLI ou a skill nativa. Se delegar a revisão ao agente, pule a configuração. [Modo de delegação](../integrations/delegate/)

## Configurando um modelo {#configuring-a-model}

```bash
ocr config provider
```

Escolha o provedor, autentique-se e selecione o modelo. O OCR testa a conexão. Para trocar de modelo depois:

```bash
ocr config model
```

## Verificar a conectividade {#verify-connectivity}

```bash
ocr llm test
```

[FAQ](../faq/) · [Configuração avançada](../advanced-configuration/)

## Prévia do Sign in with ChatGPT {#sign-in-with-chatgpt-preview}

Esta prévia acrescenta o provedor embutido `chatgpt` para a Responses API pública. Ele não tem variável de ambiente de chave de API. Veja o [guia da prévia do ChatGPT](../chatgpt-preview/) para as restrições de login, consentimento e uso.

## Configurando o idioma da revisão {#configuring-the-review-language}

Para pedir japonês em uma revisão sem alterar o arquivo de configuração, deixe
`language` sem definir ou vazio nesse arquivo:

```bash
OCR_LANGUAGE=Japanese ocr review
```

Outra opção é salvar um idioma para as próximas revisões:

```bash
ocr config set language Chinese
```

Um `language` salvo e não vazio tem prioridade sobre `OCR_LANGUAGE`. Se nenhum dos
dois informar um idioma, os comentários da revisão saem em inglês por padrão.

- GitHub Actions: defina o input da Action `language: Japanese`.
- GitLab CI, Bitbucket Pipelines, CodeUp CI, GitFlic CI e Azure Pipelines: defina a variável de CI `OCR_LANGUAGE=Japanese`.
- Gerrit: no [exemplo do Jenkins](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/Jenkinsfile), execute `ocr config set language Japanese` antes da revisão.

## Provedores embutidos {#built-in-providers}

Execute `ocr llm providers` para consultar os provedores, protocolos e URLs base da CLI instalada. A tabela também lista as variáveis de ambiente das chaves de API.

Se `providers.<name>.api_key` não estiver definido, o OCR verifica a variável de ambiente correspondente. Para `chatgpt`, use `ocr auth login`.

<details>
<summary>Configurações dos provedores e variáveis de ambiente das chaves de API</summary>

| Nome                  | Protocolo         | Base URL                                                             | Variável da chave de API              |
| --------------------- | ----------------- | -------------------------------------------------------------------- | ------------------------------------- |
<!-- docs:provider-rows -->

</details>

## Gateways privados {#private-gateway}

Use a raiz da API e o ID do modelo do gateway. O exemplo usa OpenAI Chat Completions com chamadas de ferramentas. Troque o endereço e o modelo antes de testar.

```bash
ocr config set provider gateway
ocr config set custom_providers.gateway.url https://gateway.example.com/v1
ocr config set custom_providers.gateway.protocol openai
ocr config set custom_providers.gateway.model my-model
ocr config set custom_providers.gateway.api_key "$GATEWAY_API_KEY"
ocr llm test
```

[Configuração avançada](../advanced-configuration/) · [Referência da CLI](../cli-reference/)
