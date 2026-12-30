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
| `anthropic`           | anthropic         | `https://api.anthropic.com`                                          | `ANTHROPIC_API_KEY`                   |
| `bedrock`             | anthropic-bedrock | derivada de `aws_region`                                             | — (cadeia de credenciais da AWS)      |
| `chatgpt`             | openai-responses  | `https://api.openai.com/v1`                                          | não se aplica (Sign in with ChatGPT)  |
| `openai`              | openai            | `https://api.openai.com/v1`                                          | `OPENAI_API_KEY`                      |
| `openai-responses`    | openai-responses  | `https://api.openai.com/v1`                                          | `OPENAI_RESPONSES_API_KEY`            |
| `openrouter`          | openai            | `https://openrouter.ai/api/v1`                                       | `OPENROUTER_API_KEY`                  |
| `edenai`              | openai            | `https://api.edenai.run/v3`                                          | `EDENAI_API_KEY`                      |
| `gemini`              | openai            | `https://generativelanguage.googleapis.com/v1beta/openai`            | `GEMINI_API_KEY`                      |
| `dashscope`           | openai            | `https://dashscope.aliyuncs.com/compatible-mode/v1`                  | `DASHSCOPE_API_KEY`                   |
| `dashscope-tokenplan` | openai            | `https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1` | `DASHSCOPE_TOKENPLAN_KEY`             |
| `qwen-cloud`          | openai            | `https://token-plan.maas.qwencloudapi.com/compatible-mode/v1`        | `QWEN_CLOUD_API_KEY`                  |
| `volcengine`          | openai            | `https://ark.cn-beijing.volces.com/api/v3`                           | `ARK_API_KEY`                         |
| `deepseek`            | openai            | `https://api.deepseek.com`                                           | `DEEPSEEK_API_KEY`                    |
| `tencent-tokenhub`    | openai            | `https://tokenhub.tencentmaas.com/v1`                                | `TENCENT_TOKENHUB_API_KEY`            |
| `hy-tokenplan`        | openai            | `https://tokenhub.tencentmaas.com/plan/v3`                           | `TENCENT_HUNYUAN_TOKENPLAN_KEY`       |
| `iflytek`             | openai            | `https://spark-api-open.xf-yun.com/v1`                               | `SPARK_API_KEY`                       |
| `kimi`                | openai            | `https://api.moonshot.cn/v1`                                         | `MOONSHOT_API_KEY`                    |
| `kimi-global`         | openai            | `https://api.moonshot.ai/v1`                                         | `MOONSHOT_GLOBAL_API_KEY`             |
| `z-ai`                | openai            | `https://open.bigmodel.cn/api/paas/v4`                               | `Z_AI_API_KEY`                        |
| `z-ai-coding`         | openai            | `https://open.bigmodel.cn/api/coding/paas/v4`                        | `Z_AI_CODING_API_KEY`                 |
| `mimo`                | openai            | `https://api.xiaomimimo.com/v1`                                      | `MIMO_API_KEY`                        |
| `minimax`             | openai            | `https://api.minimax.io/v1`                                          | `MINIMAX_GLOBAL_API_KEY`              |
| `minimax-cn`          | openai            | `https://api.minimaxi.com/v1`                                        | `MINIMAX_API_KEY`                     |
| `baidu-qianfan`       | openai            | `https://qianfan.baidubce.com/v2`                                    | `QIANFAN_API_KEY`                     |
| `ollama-cloud`        | openai            | `https://ollama.com/v1`                                              | `OLLAMA_API_KEY`                      |
| `siliconflow`         | openai            | `https://api.siliconflow.com/v1`                                     | `SILICONFLOW_GLOBAL_API_KEY`          |
| `siliconflow-cn`      | openai            | `https://api.siliconflow.cn/v1`                                      | `SILICONFLOW_API_KEY`                 |
| `mistral`             | openai            | `https://api.mistral.ai/v1`                                          | `MISTRAL_API_KEY`                     |
| `novita`              | openai            | `https://api.novita.ai/openai`                                       | `NOVITA_API_KEY`                      |
| `xai`                 | openai            | `https://api.x.ai/v1`                                                | `XAI_API_KEY`                         |
| `litellm`             | openai            | `http://localhost:4000/v1`                                           | `LITELLM_API_KEY`                     |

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
