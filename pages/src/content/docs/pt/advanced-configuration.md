---
title: Configuração avançada
---

Configuração interativa: [Configuração do modelo](../configuration/) · [Opções comuns](../cli-reference/#shared-options)

## Arquivo de configuração e prioridade {#configuration-file}

`ocr config set` grava em `~/.opencodereview/config.json` por padrão. `--provider` e `--model` só valem para a execução atual.

`--provider` tem prioridade. Caso contrário, o OCR verifica a configuração salva, `OCR_LLM_*`, o ambiente do Claude Code e a configuração do shell, nessa ordem. Confira a origem com `ocr llm test`.

Salve com `ocr config set effort low` e restaure o padrão com `ocr config unset effort`.

## Configuração não interativa (CI / ambientes sem TUI) {#non-interactive-setup-ci-no-tui-environments}

Em CI sem configuração salva, informe URL, token e modelo juntos. Injete o token como segredo de CI. Selecione o protocolo do endpoint.

```bash
export OCR_LLM_URL="https://api.openai.com/v1/chat/completions"
export OCR_LLM_TOKEN="$OPENAI_API_KEY"
export OCR_LLM_MODEL="gpt-4.1"
export OCR_LLM_PROTOCOL=openai
ocr llm test
```

### Reaproveitar variáveis de ambiente existentes {#reuse-existing-environment-variables}

| Campo | Observações |
| --- | --- |
| `OCR_LLM_URL` | Endpoint da API |
| `OCR_LLM_TOKEN` | API key |
| `OCR_LLM_MODEL` | ID do modelo |
| `OCR_LLM_PROTOCOL` | `anthropic` / `openai` / `openai-responses` · Prevalece sobre `OCR_USE_ANTHROPIC`. |
| `OCR_LLM_AUTH_HEADER` | Anthropic: `x-api-key` / `Authorization` |
| `OCR_LLM_EXTRA_HEADERS` | `key=value,key2=value2` |
| `OCR_LLM_TIMEOUT` | Tempo por requisição em segundos. Substitui `timeout_sec`. |
| `OCR_LANGUAGE` | Idioma se `language` estiver vazio. |
| `OCR_HOME` | `~/.opencodereview` · Onde o OCR guarda o estado |

Claude Code: `ANTHROPIC_BASE_URL` + `ANTHROPIC_AUTH_TOKEN` + `ANTHROPIC_MODEL`.

## Ajustes por provedor {#provider-options}

Use `providers.<name>` para provedores internos e `custom_providers.<name>` para gateways próprios. Se o nome contém pontos, selecione o provedor antes de definir os campos.

### Correspondência de nomes de provedores {#provider-name-matching}

O `ocr config`, os seletores interativos e a opção `--provider` de `review` e `scan` usam as mesmas regras para localizar um provedor salvo.

- Uma chave com correspondência exata, incluindo maiúsculas/minúsculas, tem prioridade. Caso contrário, uma única correspondência sem diferenciar maiúsculas/minúsculas usa a chave salva e preserva sua grafia.
- Sem correspondência salva, continuam valendo as regras de criação ou de nome não encontrado. As primeiras configurações salvas de um provedor embutido usam a grafia do registro (`openai`); um novo provedor personalizado mantém a grafia digitada (`My-Gateway`).
- Com várias correspondências, use a grafia salva exata. Por exemplo, com entradas antigas `OpenAI` e `openai`, `OPENAI` informa ambiguidade com os nomes ordenados antes de qualquer gravação ou requisição ao modelo. A mesma regra vale para provedores personalizados.

Ler, selecionar ou editar uma entrada não é renomeá-la: o OCR nunca migra ou mescla chaves silenciosamente, e os IDs de modelo permanecem inalterados. A criação ou renomeação explícita de provedores personalizados rejeita colisões com outro provedor sem diferenciar maiúsculas/minúsculas; nomes embutidos são reservados para ambas as operações.

A aba Official da TUI tem uma linha por preset, não por chave antiga salva. Use `ocr config set provider <name>` com a grafia salva exata para alternar entre entradas embutidas antigas que diferem apenas em maiúsculas/minúsculas.

### Substituindo a Base URL de um provedor embutido {#overriding-a-built-in-provider-s-base-url}

O gateway recebe código e credenciais. Use apenas um gateway confiável. O endpoint do ChatGPT é fixo. [Prévia do login com ChatGPT](../chatgpt-preview/)

```bash
ocr config set providers.openai.url https://gateway.example.com/v1
```

### Provedores personalizados {#custom-providers}

| `protocol` | API | `url` |
| --- | --- | --- |
| `openai` | Chat Completions | `https://api.openai.com/v1` |
| `openai-responses` | Responses | `https://api.openai.com/v1` |
| `anthropic` | Messages | `https://api.anthropic.com` |
| `anthropic-bedrock` | Amazon Bedrock | `aws_region` |

Informe a raiz da API, sem o caminho da requisição. Exemplo com um modelo do Ollama que aceita ferramentas:

```bash
ocr config set provider ollama
ocr config set custom_providers.ollama.protocol openai
ocr config set custom_providers.ollama.url http://127.0.0.1:11434/v1
ocr config set custom_providers.ollama.model qwen3:32b
ocr config set custom_providers.ollama.api_key ollama
ocr llm test
```

### AWS Bedrock {#aws-bedrock}

O protocolo padrão `anthropic-bedrock` usa credenciais AWS em vez de chave de API. Escolha um modelo ou perfil de inferência da sua região.

| Campo | Significado |
| --- | --- |
| `providers.bedrock.aws_region` | Região cujo host `bedrock-runtime` atende a requisição. Recorre a `AWS_REGION` ou ao perfil ativo. |
| `providers.bedrock.aws_profile` | Perfil nomeado de onde as credenciais são obtidas. Recorre a `AWS_PROFILE` ou à cadeia do ambiente. |

<details>
<summary>AWS CLI · Bedrock</summary>

```bash
aws bedrock list-inference-profiles --region us-west-2
```

Defina `BEDROCK_MODEL_ID` com o ID do perfil escolhido.

```bash
ocr config set provider bedrock
ocr config set providers.bedrock.aws_region us-west-2
ocr config set model "$BEDROCK_MODEL_ID"
```

</details>

### Usando o CC-Switch {#using-cc-switch}

- Anthropic: `ocr config set providers.anthropic.url http://127.0.0.1:15721`
- OpenAI: `ocr config set providers.openai.url http://127.0.0.1:15721/v1`

## Chave de API obtida por um comando {#api-key-from-a-command}

Ordem da chave: `api_key` → `api_key_cmd` → variável do provedor interno. Provedores personalizados não buscam variáveis automaticamente.

Use só arquivos de configuração confiáveis: o comando roda no shell. Deve terminar com sucesso em 60 segundos e imprimir uma linha não vazia (até 64 KiB). Se falhar, outra chave não será usada.

```bash
ocr config set providers.anthropic.api_key_cmd "op read op://dev/anthropic/api-key"
```

<details>
<summary>macOS · Linux</summary>

macOS

```bash
ocr config set providers.anthropic.api_key_cmd "security find-generic-password -s ocr-anthropic -w"
```

Linux

```bash
ocr config set providers.anthropic.api_key_cmd "secret-tool lookup service ocr-anthropic"
```

</details>

## Timeouts {#timeouts}

Vale o menor prazo. Aumentar apenas `--timeout` não resolve `LLM request timeout`.

| Flag | Padrão | Descrição |
| --- | --- | --- |
| `--timeout` | 15 minutos | Por tarefa, inclui tentativas. Revisão: 15/30/45 minutos conforme o nível. `0` sem prazo. |
| `timeout_sec` | 300 segundos | Por requisição ao modelo. `0` usa o padrão. |
| `OCR_LLM_TIMEOUT` | — | Substitui o tempo limite do provedor em segundos. |

```bash
ocr config set providers.openai.timeout_sec 600
```

### Número de novas tentativas {#retry-attempts}

`max_retries` limita novas tentativas por requisição (0–10, padrão 5). `0` desativa. Não há repetição com o plano ChatGPT ou após timeout. Para modelos lentos aumente `timeout_sec`.

```bash
ocr config set providers.openai.max_retries 1
```

### Códigos de status adicionais para novas tentativas {#additional-retry-status-codes}

408, 409, 429 e 5xx já permitem novas tentativas. Adicione outros 4xx apenas se indicarem falhas temporárias no provedor.

`ocr config set custom_providers.gateway.retry_codes 400,403`

## Limite do prompt {#prompt-limit}

`max_tokens` limita a entrada por subtarefa, não a saída ou o custo total. A opção da CLI substitui o valor salvo só nessa execução.

Padrões: `review` 200.000 tokens e `scan` 58.888.

Revisão e análise têm limites flexíveis separados. `0` sem limite. Verifique se o resultado está completo.

```bash
ocr review --analysis --max-tokens-budget 100000 --analysis-max-tokens-budget 30000
```

### Esforço da revisão {#review-effort}

`low` / `medium` / `high` · [Revisão de código](../review/#effort)

```bash
ocr review --effort high
```

## Enviar campos específicos do fornecedor {#send-vendor-specific-fields}

`extra_body` recebe um objeto JSON e `extra_headers`, pares `chave=valor` separados por vírgulas. Use só campos aceitos pelo provedor.

### Afinidade de sessão para cache de prompt {#session-affinity-for-prompt-caching}

Use `{ocr_session_key}` em qualquer um dos campos para enviar uma chave estável por conversa.

```bash
ocr config set providers.openai.extra_body '{"prompt_cache_key":"{ocr_session_key}"}'
```

```bash
ocr config set custom_providers.gateway.extra_headers "x-session-affinity={ocr_session_key}"
```

## `ocr config unset` {#reset-settings}

Use `providers.<name>.<field>` para redefinir um campo, mesmo em provedores personalizados. `unset custom_providers.<name>` exclui a entrada inteira. `unset provider` limpa a seleção do provedor e modelo.

Em `ocr config unset custom_providers.<name>`, um nome salvo completo com correspondência exata tem prioridade, inclusive com pontos. Uma correspondência do nome completo sem diferenciar maiúsculas/minúsculas que concorra com um caminho de campo auxiliar válido de um provedor já salvo é rejeitada como ambígua; um preset ainda não configurado, por si só, não constitui um caminho de campo concorrente.

`timeout_sec` · `max_retries` · `retry_codes` · `extra_body` · `extra_headers`

```bash
ocr config unset providers.openai.timeout_sec
```

## Onde o OCR guarda o estado {#where-ocr-stores-state}

Defina o mesmo caminho absoluto em `OCR_HOME` para configuração, revisão e visualizador. Não há migração automática. Para o auxiliar de PRs do GitHub, deixe `OCR_HOME` vazio ou não definido.

| Campo | Observações |
| --- | --- |
| `config.json` | [Configuração do modelo](../configuration/) |
| `rule.json` | [Regras de revisão](../review-rules/) |
| `sessions/` | [Visualizador de sessões](../viewer/) |
| `raw/` | [`OCR_RAW_LOGGING`](../telemetry/#content-logging) |

`OCR_HOME` não move regras do projeto nem arquivos de atualização do npm. [Instalação](../installation/)
