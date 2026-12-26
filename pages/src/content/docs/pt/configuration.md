---
title: Configuração
sidebar:
  order: 5
---

Por padrão, o arquivo de configuração fica em `~/.opencodereview/config.json`. Em implantações da CLI em um
volume persistente, defina `OCR_HOME` com o caminho absoluto da montagem (por exemplo, `/data/ocr`).
Use a mesma raiz de armazenamento para `ocr config`, `ocr review` e `ocr viewer`, para que o visualizador
consiga ler as sessões salvas. O armazenamento personalizado está disponível pela CLI.

Comandos nativos como `ocr review`, `ocr scan` e `ocr viewer` aceitam `OCR_HOME` para armazenamento montado. O helper de PR do GitHub exige que `OCR_HOME` não esteja definida ou esteja vazia. Com armazenamento personalizado, o `ocr review` analisa alterações locais ou revisões explícitas e não aceita número de PR.

Há três formas de editar a configuração:

- **TUI interativa**: `ocr config provider` / `ocr config model`, com menus guiados.
- **Linha de comando**: `ocr config set <key> <value>` e `ocr config unset <key>`, ideais para scripts e CI.
- **Edição manual (não recomendada)**: o arquivo JSON diretamente (ele é reformatado na próxima gravação por `ocr config set`).

## Configurando um modelo {#configuring-a-model}

### Recomendado: configuração interativa {#recommended-interactive-setup}

```bash
ocr config provider
```

Ela permite escolher um provedor embutido ou personalizado, informar uma chave de API e escolher um modelo, salva tudo no arquivo de configuração e depois roda `ocr llm test` uma vez para verificar o endpoint. Para trocar de modelo depois:

```bash
ocr config model
```

### Configuração não interativa (CI / ambientes sem TUI) {#non-interactive-setup-ci-no-tui-environments}

Grave na mesma configuração com `ocr config set`:

```bash
ocr config set provider                    anthropic
ocr config set model                       claude-opus-5-5
ocr config set providers.anthropic.api_key sk-ant-xxxxxxxxxx
```

### Provedores embutidos {#built-in-providers}

Os provedores a seguir vêm com o OCR, com a Base URL e o protocolo
pré-configurados. A maioria exige uma chave de API. Se `providers.<name>.api_key` não estiver definida,
o OCR recorre à variável de ambiente correspondente. O provedor `chatgpt`
usa, em vez disso, as credenciais do ChatGPT criadas por `ocr auth login`.

| Nome                  | Protocolo         | Base URL                                                             | Variável da chave de API              |
| --------------------- | ----------------- | -------------------------------------------------------------------- | ------------------------------------- |
| `anthropic`           | anthropic         | `https://api.anthropic.com`                                          | `ANTHROPIC_API_KEY`                   |
| `bedrock`             | anthropic-bedrock | derivada de `aws_region`                                             | — (cadeia de credenciais da AWS)      |
| `chatgpt`             | openai-responses  | `https://api.openai.com/v1`                                          | não se aplica (Sign in with ChatGPT)  |
| `openai`              | openai            | `https://api.openai.com/v1`                                          | `OPENAI_API_KEY`                      |
| `openai-responses`    | openai-responses  | `https://api.openai.com/v1`                                          | `OPENAI_RESPONSES_API_KEY`            |
| `openrouter`          | openai            | `https://openrouter.ai/api/v1`                                       | `OPENROUTER_API_KEY`                  |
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
| `mimo`                | openai            | `https://api.xiaomimimo.com/v1`                                      | `MIMO_API_KEY`                        |
| `minimax`             | openai            | `https://api.minimax.io/v1`                                          | `MINIMAX_GLOBAL_API_KEY`              |
| `minimax-cn`          | openai            | `https://api.minimaxi.com/v1`                                        | `MINIMAX_API_KEY`                     |
| `baidu-qianfan`       | openai            | `https://qianfan.baidubce.com/v2`                                    | `QIANFAN_API_KEY`                     |
| `siliconflow`         | openai            | `https://api.siliconflow.com/v1`                                     | `SILICONFLOW_GLOBAL_API_KEY`          |
| `siliconflow-cn`      | openai            | `https://api.siliconflow.cn/v1`                                      | `SILICONFLOW_API_KEY`                 |
| `novita`              | openai            | `https://api.novita.ai/openai`                                       | `NOVITA_API_KEY`                      |
| `xai`                 | openai            | `https://api.x.ai/v1`                                                | `XAI_API_KEY`                         |

Para uma assinatura do Token Plan do Alibaba Cloud Model Studio em Pequim, selecione
`dashscope-tokenplan`. Para uma assinatura do Token Plan da QwenCloud em Singapura, selecione `qwen-cloud`.
Os dois presets sugerem `qwen4-max` primeiro. Você ainda pode selecionar `qwen3.6-flash` em qualquer um dos planos
ou `qwen3.7-max` no `qwen-cloud`, passando o ID do modelo para `--model`.

O seletor de modelos lista algumas opções atuais para cada provedor embutido. Use
`openai-responses` para revisões com GPT-6 usando chamadas de ferramentas.
[Checklist de implantação da API da OpenAI](https://developers.openai.com/api/docs/guides/deployment-checklist)

As listas de modelos dos provedores embutidos são sugestões para o `ocr config model`, e não
restrições ao `--model`. Uma substituição que não está nem na lista embutida nem em
`providers.<name>.models` gera um aviso no stderr; o provedor valida
o modelo quando a requisição é enviada. Os provedores personalizados mantêm as regras atuais
de validação do `--model`.

Para `minimax` e `minimax-cn`, novas seleções de modelo sugerem
`MiniMax-M4` primeiro, seguido de `MiniMax-M3` e `MiniMax-M3.1-Flash`. Modelos já salvos e
IDs de modelos legados ou personalizados informados explicitamente continuam aceitos pelo OCR. Os presets de gateway mantêm
os próprios IDs de modelo; um ID de modelo direto do MiniMax não significa que ele esteja disponível no gateway.

A requisição padrão ao MiniMax omite `thinking` e `reasoning_effort`, deixando que
os [padrões da API do MiniMax](https://platform.minimax.io/docs/api-reference/text-openai-api)
se apliquem. O M4 e o Flash exigem thinking adaptativo e usam por padrão o esforço `max`; configurações
explícitas de `extra_body` podem usar `thinking: {"type":"adaptive"}` com
`reasoning_effort` definido como `low`, `medium`, `high`, `xhigh` ou `max`. O M3 também
aceita `thinking: {"type":"disabled"}`. As configurações de `extra_body` salvas são
preservadas, então remova qualquer substituição `thinking: {"type":"disabled"}` ao trocar
para o M4 ou o Flash.

## Prévia do Sign in with ChatGPT {#sign-in-with-chatgpt-preview}

Esta prévia acrescenta o provedor embutido `chatgpt` para a Responses API pública. Ele não tem variável de ambiente de chave de API. Veja o [guia da prévia do ChatGPT](../chatgpt-preview/) para as restrições de login, consentimento e uso.

Configure o provedor e os campos de requisição opcionais suportados com `ocr config set`. Escolha um modelo em `ocr llm models` ou defina um slug de modelo explícito:

```bash
ocr auth login --provider chatgpt
ocr config set provider chatgpt
ocr config set providers.chatgpt.model <model-slug>
ocr config set providers.chatgpt.extra_body '{"reasoning":{"effort":"low"}}'
ocr llm test
```

O provedor aceita valores de modelo explícitos mesmo que o catálogo específico da conta não os inclua. Ele aceita os campos de `extra_body` `reasoning`, `text` e `prompt_cache_key`; rejeita substituições de endpoint, protocolo e credenciais.

### Substituindo a Base URL de um provedor embutido {#overriding-a-built-in-provider-s-base-url}

Todo provedor embutido tem uma Base URL pré-configurada (mostrada na tabela acima).
Para apontar um provedor embutido para outro endpoint (por exemplo, um
gateway LiteLLM auto-hospedado, que raramente fica no padrão pré-configurado
`http://localhost:4000/v1`), defina `providers.<name>.url`:

A prévia `chatgpt` é uma exceção: o endpoint público dela é fixo e substituições de URL são rejeitadas.

```bash
ocr config set provider                   litellm
ocr config set model                      openai/gpt-5.5
ocr config set providers.litellm.api_key  "$LITELLM_API_KEY"
ocr config set providers.litellm.url      https://gateway.internal:8000/v1
```

A `url` configurada tem prioridade sobre a Base URL pré-configurada. Quando
`providers.<name>.url` não está definida (ou é apagada), o OCR volta ao
padrão pré-configurado; então você só precisa defini-la quando o seu endpoint for diferente.

### AWS Bedrock {#aws-bedrock}

Com o protocolo padrão `anthropic-bedrock`, o `bedrock` usa a mesma Messages API que o `anthropic`, mas as requisições são
assinadas com SigV4 a partir da cadeia padrão de credenciais da AWS, em vez de levar uma chave
de API, e a região define o host. Não há `api_key` para definir, e nenhuma é
aceita como substituta de uma assinatura:

```bash
ocr config set provider                      bedrock
ocr config set model                         us.anthropic.claude-sonnet-5-5
ocr config set providers.bedrock.aws_region  us-west-2
ocr config set providers.bedrock.aws_profile example-profile
```

Se você definir `providers.bedrock.protocol` como `openai` para um gateway compatível com OpenAI, configure a URL do gateway em `providers.bedrock.url` e forneça a chave de API dele por `providers.bedrock.api_key` ou `providers.bedrock.api_key_cmd`. Selecionar outro modelo em `ocr config provider` preserva a chave de API salva.

| Campo                           | Significado                                                                                                   |
| ------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| `providers.bedrock.aws_region`  | Região cujo host `bedrock-runtime` atende a requisição. Recorre a `AWS_REGION` ou ao perfil ativo.            |
| `providers.bedrock.aws_profile` | Perfil nomeado de onde as credenciais são obtidas. Recorre a `AWS_PROFILE` ou à cadeia do ambiente.          |

Os dois campos são opcionais: sem eles, a cadeia padrão decide, como em qualquer
outra ferramenta da AWS. Fixá-los torna uma execução reproduzível sem exportar
`AWS_PROFILE` antes, o que importa principalmente em runners de CI com um
padrão diferente.

Os identificadores de modelo valem para uma conta **e** uma região, então a lista que o OCR
traz é um ponto de partida, e não um conjunto fechado: um ID de inference profile ou
um ARN de application inference profile válido para a sua conta é aceito mesmo
quando não está na lista. Rode `aws bedrock list-inference-profiles --region <region>`
para ver o que uma conta oferece; um sufixo de versão como `-v1:0` é inválido para
as famílias mais novas.

Com o protocolo padrão `anthropic-bedrock`, o `ocr llm test` mostra a região
e o perfil no lugar de uma URL. A região determina o host:

```
Source: provider:bedrock
Region: us-east-1
Profile: example-profile
Model:  us.anthropic.claude-sonnet-5-5
✓ Connection test successful
```

O Bedrock **não** está disponível via `llm.protocol` ou `OCR_LLM_PROTOCOL`. Esse
bloco descreve uma URL e um token, não tem onde colocar uma região ou um perfil,
e o bedrock não usa nenhum dos valores que ele traz, então a combinação é rejeitada
em vez de ser aceita e ignorada.

### Correspondência de nomes de provedores {#provider-name-matching}

Leituras, seleção e edição de campos resolvem as chaves salvas na seção de provedores correspondente:

- Uma chave com correspondência exata, incluindo maiúsculas/minúsculas, tem prioridade. Caso contrário, uma única correspondência sem diferenciar maiúsculas/minúsculas usa a chave salva e preserva sua grafia.
- Sem correspondência salva, continuam valendo as regras de criação ou de nome não encontrado. As primeiras configurações salvas de um provedor embutido usam a grafia do registro (`openai`); um novo provedor personalizado mantém a grafia digitada (`My-Gateway`).
- Com várias correspondências, use a grafia salva exata. Por exemplo, com entradas antigas `OpenAI` e `openai`, `OPENAI` informa ambiguidade com os nomes ordenados antes de qualquer gravação ou requisição ao modelo. A mesma regra vale para provedores personalizados.

Ler, selecionar ou editar uma entrada não é renomeá-la: o OCR nunca migra ou mescla chaves silenciosamente, e os IDs de modelo permanecem inalterados. A criação ou renomeação explícita de provedores personalizados rejeita colisões com outro provedor sem diferenciar maiúsculas/minúsculas; nomes embutidos são reservados para ambas as operações.

A aba Official da TUI tem uma linha por preset, não por chave antiga salva. Use `ocr config set provider <name>` com a grafia salva exata para alternar entre entradas embutidas antigas que diferem apenas em maiúsculas/minúsculas.

### Provedores personalizados {#custom-providers}

Nomes como `mimo-v2.6-flash` e `foo.api_key` são suportados. Antes de
definir campos em um nome novo que contém pontos, crie-o e selecione-o com
`ocr config set provider <name>`; isso muda o provedor ativo. Entradas existentes
com pontos podem ser editadas sem selecioná-las, por
`providers.<name>.<field>` ou `custom_providers.<name>.<field>`. Para
`ocr config set`, os novos nomes não podem começar ou terminar com ponto, conter
pontos consecutivos, segmentos vazios ou espaços no início ou no fim de um segmento.
Se uma chave antiga contiver esses espaços, digite-a exatamente como foi salva, incluindo os espaços.
Nomes sem pontos continuam aceitando a criação implícita.

Em `ocr config unset custom_providers.<name>`, um nome salvo completo com correspondência exata tem prioridade, inclusive com pontos. Uma correspondência do nome completo sem diferenciar maiúsculas/minúsculas que concorra com um caminho de campo auxiliar válido de um provedor já salvo é rejeitada como ambígua; um preset ainda não configurado, por si só, não constitui um caminho de campo concorrente. `providers.<name>.<field>` sempre remove apenas um campo.

Qualquer nome de provedor que não esteja na tabela acima é tratado como personalizado e precisa
fornecer pelo menos `url` e `protocol` (`protocol` é `anthropic`,
`openai`, `openai-responses` ou `anthropic-bedrock`):

Um provedor remoto compatível com OpenAI que implementa Chat Completions usa
`protocol openai`. Defina `url` com a raiz da API documentada, que normalmente termina em
`/v1`; o OCR acrescenta `/chat/completions` ao enviar as requisições. Por exemplo, este
alias personalizado usa o endpoint público de Chat Completions da OpenAI:

```bash
ocr config set provider                                      openai-chat-gateway
ocr config set custom_providers.openai-chat-gateway.url      https://api.openai.com/v1
ocr config set custom_providers.openai-chat-gateway.protocol openai
ocr config set custom_providers.openai-chat-gateway.model    gpt-4.1
ocr config set custom_providers.openai-chat-gateway.api_key  "$OPENAI_API_KEY"
```

Use os mesmos campos para qualquer serviço remoto compatível com OpenAI: troque a `url`
pela raiz da API documentada e o `model` pelo ID exato do catálogo de modelos que ele
aceita. O modelo e o endpoint selecionados precisam suportar chamadas de ferramentas nativas, porque
o OCR envia as ferramentas pelo Chat Completions. Os provedores personalizados não deduzem uma
variável de ambiente para chaves de API, então defina `api_key` explicitamente (ou configure
`api_key_cmd`). Selecionar um provedor com `ocr config set provider <name>` o torna
o provedor ativo e muda qual configuração de provedor o OCR usa.

Use `openai-responses` quando um provedor ou modelo exige a
Responses API da OpenAI (`/v1/responses`):

```bash
ocr config set provider                                               openai-responses-gateway
ocr config set custom_providers.openai-responses-gateway.url          https://api.openai.com/v1
ocr config set custom_providers.openai-responses-gateway.protocol     openai-responses
ocr config set custom_providers.openai-responses-gateway.model        gpt-6.2-sol
ocr config set custom_providers.openai-responses-gateway.api_key      "$OPENAI_API_KEY"
```

Um provedor personalizado no protocolo `anthropic-bedrock` não precisa de `url` (a
região define o host) e aceita os mesmos campos da AWS que o embutido. É
assim que uma segunda região ou um segundo perfil ganha a própria entrada:

```bash
ocr config set provider                                bedrock-eu
ocr config set custom_providers.bedrock-eu.protocol    anthropic-bedrock
ocr config set custom_providers.bedrock-eu.aws_region  eu-west-1
ocr config set custom_providers.bedrock-eu.aws_profile eu-profile
ocr config set custom_providers.bedrock-eu.model       eu.anthropic.claude-sonnet-5-5
```

A `url` pode ser tanto a URL base da API quanto o endpoint `/responses` completo; o OCR a normaliza nos dois casos.

Um modelo local servido pelo Ollama é só um provedor personalizado apontando para o
endpoint local compatível com OpenAI:

```bash
ocr config set provider                          ollama
ocr config set custom_providers.ollama.url       http://127.0.0.1:11434/v1
ocr config set custom_providers.ollama.protocol  openai
ocr config set custom_providers.ollama.model     qwen3:32b
ocr config set custom_providers.ollama.api_key   ollama
```

O Ollama ignora a chave de API, mas os provedores personalizados exigem uma `api_key`
não vazia (não há variável de ambiente alternativa para eles), então defina
qualquer valor fictício. O próprio modelo precisa suportar chamada de ferramentas
nativa; veja
["No tool calls parsed" (modelos locais / Ollama)](../faq/#no-tool-calls-parsed-local-models-ollama)
nas perguntas frequentes antes de escolher um.

### Timeouts {#timeouts}

Os timeouts de tarefa e de requisição são independentes:

- `ocr review --timeout` e `ocr scan --timeout` definem o orçamento das tarefas
  concorrentes em **minutos** (padrão **15**; `0` desativa o prazo da tarefa).
  Esse orçamento inclui todas as chamadas ao LLM, o trabalho das ferramentas e as esperas entre novas tentativas da tarefa.
  A revisão o multiplica pelo número de rodadas de esforço.
- O timeout HTTP por requisição é em **segundos** (padrão **300**).
  Aumentar `--timeout` não o altera; desativar o prazo da tarefa não
  desativa os timeouts de requisição. Um orçamento restante menor da tarefa sempre vence.

Cada requisição ao LLM tem um timeout HTTP, com padrão de **300 segundos**.
Modelos locais lentos (ou arquivos grandes) podem precisar de mais. Há três ajustes, em
ordem crescente de abrangência:

- `providers.<name>.timeout_sec` / `custom_providers.<name>.timeout_sec`:
  por provedor, em segundos.
- `llm.timeout_sec`: para a seção legada `llm`, em segundos.
- Variável de ambiente `OCR_LLM_TIMEOUT`: segundos inteiros; substitui
  o valor do arquivo de configuração em todos os caminhos de resolução.

As duas chaves `timeout_sec` podem ser definidas com `ocr config set`:

```json
{
  "custom_providers": {
    "ollama": {
      "url": "http://127.0.0.1:11434/v1",
      "protocol": "openai",
      "timeout_sec": 900
    }
  }
}
```

Por exemplo, `OCR_LLM_TIMEOUT=900 ocr review --timeout 30` permite que uma
requisição individual dure até 15 minutos dentro do orçamento da tarefa. Sem a
variável de ambiente ou um `timeout_sec` configurado, as requisições ainda expiram
após 5 minutos, mesmo com `--timeout 30`.

Um prazo por requisição expirado encerra a chamada sem repeti-la
automaticamente, inclusive durante a leitura do corpo ou do stream de uma resposta. Para requisições
consistentemente lentas, aumente o timeout da requisição em vez de tentar de novo com o mesmo
limite. A política de novas tentativas atual do SDK não muda: falhas de conexão e
HTTP que admitem nova tentativa usam até 5 novas tentativas com backoff e as dicas `Retry-After`
do provedor. O prazo por tentativa do SDK também limita a espera entre tentativas. O cancelamento
ou o esgotamento do prazo da tarefa interrompe tanto as requisições quanto as esperas entre tentativas.

Os diagnósticos distinguem `LLM request timeout` (confira `OCR_LLM_TIMEOUT` ou o
`timeout_sec` do provedor) de `caller deadline exceeded`, que significa que o
contexto da operação chamadora expirou. Para o prazo de uma tarefa de revisão/varredura,
confira `--timeout`; outras operações, como a compressão de memória em segundo plano
e o `ocr llm test`, têm os próprios prazos.

### Chave de API obtida por um comando {#api-key-from-a-command}

Em vez de guardar a chave no arquivo de configuração, `api_key_cmd` a busca em
tempo de execução em um gerenciador de segredos (1Password, `pass`, `gopass`, …). O stdout dele,
aparado e com uma única linha, vira a chave. A mesma opção existe para o
bloco legado `llm` como `auth_token_cmd`.

```bash
ocr config set providers.anthropic.api_key_cmd "op read op://dev/anthropic/api-key"
```

O keyring do seu sistema operacional funciona do mesmo jeito, pela ferramenta que já vem com ele, então
a chave fica no Keychain ou no Secret Service, e não no `config.json`:

```bash
# macOS Keychain
ocr config set providers.anthropic.api_key_cmd \
  "security find-generic-password -s ocr-anthropic -w"

# Linux (Secret Service: GNOME Keyring, KWallet, …)
ocr config set providers.anthropic.api_key_cmd \
  "secret-tool lookup service ocr-anthropic"
```

Precedência: uma `api_key` estática sempre vence (se as duas estiverem definidas, o comando é
ignorado e um aviso é mostrado); caso contrário, `api_key_cmd` roda; só quando
nenhuma das duas está definida o OCR recorre à variável de ambiente do provedor.

O comando roda uma vez por invocação do `ocr` e precisa ter sucesso: código de saída diferente de zero,
saída vazia, saída com várias linhas ou mais de 64KiB de saída é um erro fatal
(o OCR nunca recorre silenciosamente a outra opção). Ele precisa terminar em até 60 segundos, o que
inclui o tempo que você gasta respondendo a um prompt. O comando herda o stdin e o stderr
do seu terminal, então prompts interativos (pinentry, Touch ID) aparecem
e podem ser respondidos. Se o comando deixa um daemon em segundo plano segurando
o pipe do stdout (`gpg-agent`, um daemon do `op` no primeiro uso), a credencial ainda
chega, mas toda execução do `ocr` pausa 5 segundos extras esperando esse pipe
fechar; redirecione a saída do daemon (`>/dev/null 2>&1`) para eliminar a espera.

No Windows, o comando roda pelo `cmd.exe`, e não pelo `sh`, então um comando escrito
para um geralmente não funciona no outro: `%VAR%` e `^` são metacaracteres do `cmd.exe`,
enquanto a expansão `$VAR` e o escape com `\` não se aplicam ali.
Argumentos entre aspas são repassados literalmente, então
`op read "op://Private/My Vault/api-key"` funciona como está escrito.

Como o valor é executado como um comando de shell, o `config.json` é uma entrada
confiável: mantenha-o como seu e sem permissão de escrita para mais ninguém (o OCR o grava
com permissões `0600`).

### Códigos de status adicionais para novas tentativas {#additional-retry-status-codes}

Alguns provedores de LLM usam códigos de status 4xx fora do padrão para erros transitórios, como
retornar `403` ou `400` em limitação de taxa. Use `retry_codes` para que o OCR
tente essas requisições de novo usando o mecanismo de novas tentativas existente do SDK.

`retry_codes` é um array de inteiros. Pode ser definido como `llm.retry_codes` ou
`custom_providers.<name>.retry_codes`. Ao usar `ocr config set`, passe os códigos como
uma lista separada por vírgulas:

```bash
ocr config set llm.retry_codes 403,400
ocr config set custom_providers.my-gateway.retry_codes 403,400
```

Só códigos de status HTTP 4xx são aceitos. `408`, `409` e `429` já são
tentados de novo pelo SDK. Quando lidos do arquivo de configuração, esses códigos redundantes são
ignorados. Quando informados por `ocr config set`, o OCR também mostra um aviso e
os omite do valor salvo. Todas as respostas 5xx já são tentadas de novo pelo
SDK e não podem ser adicionadas a `retry_codes`.

### Número de novas tentativas {#retry-attempts}

`max_retries` limita as novas tentativas após a requisição inicial em cada
chamada do SDK, não na revisão inteira. Use um número inteiro de `0` a `10`
(padrão: `5`). O valor `0` desativa as novas tentativas e `1` permite uma
nova tentativa, totalizando no máximo duas. O mesmo limite se aplica aos
códigos de status em `retry_codes`. Requisições à API Responses pelo plano
ChatGPT nunca são repetidas, independentemente desta configuração.

Defina o limite para o endpoint legado de LLM, um provedor embutido ou um
provedor personalizado já configurado:

```bash
ocr config set llm.max_retries 1
ocr config set providers.openai.max_retries 1
ocr config set custom_providers.my-gateway.max_retries 1
```

Para voltar a usar o limite padrão de novas tentativas do OCR, remova o campo
salvo em vez de fixar o valor em `5`. As demais configurações, incluindo o
modelo selecionado, são mantidas. O prefixo `providers` funciona tanto para
provedores embutidos quanto para os personalizados. Use esse prefixo para
evitar remover a entrada inteira por engano se o nome contiver pontos.

```bash
ocr config unset llm.max_retries
ocr config unset providers.openai.max_retries
ocr config unset providers.my-gateway.max_retries
```

A mesma sintaxe permite remover `timeout_sec`, `retry_codes`, `extra_body` e
`extra_headers`. Para objetos e listas, o campo inteiro é removido, não apenas
um elemento.

### Limite do prompt {#prompt-limit}

`max_tokens` é o teto do **prompt** (entrada) de uma única subtarefa
(um arquivo ou um grupo de arquivos relacionados). Os templates
embutidos usam por padrão 200.000 tokens no `ocr review` e 58.888 no
`ocr scan`. Altere-o para um modelo com outra janela de contexto
salvando `max_tokens`:

```bash
ocr config set max_tokens 400000
```

A configuração vale tanto para o `ocr review` quanto para o `ocr scan`. Use `--max-tokens`
para uma substituição pontual sem mudar a configuração salva:

```bash
ocr review --max-tokens 400000
ocr scan --max-tokens 400000
```

A flag por execução tem prioridade sobre `max_tokens`; quando nenhuma das duas está definida, o OCR
usa o padrão do template de tarefa embutido. O limite é independente do
teto de **saída** do modelo (`MAX_COMPLETION_TOKENS`, `16384` nos dois templates)
e de `--max-tokens-budget`, que limita o uso total de tokens de uma execução inteira.
Restaure o padrão embutido com `ocr config unset max_tokens`.

### Esforço da revisão {#review-effort}

`effort` define quantas rodadas de revisão cada subtarefa recebe: `low` = 1,
`medium` (o padrão) = 2, `high` = 3. Mais rodadas encontram mais problemas, a um
custo proporcionalmente maior.

```bash
ocr config set effort high
ocr config unset effort      # back to the default medium
```

`--effort low|medium|high` substitui o valor salvo em uma única execução.

### Verificar a conectividade {#verify-connectivity}

```bash
ocr llm test
```

### Reaproveitar variáveis de ambiente existentes {#reuse-existing-environment-variables}

Se você já tem configuradas as variáveis de ambiente `ANTHROPIC_*` do Claude Code ou as `OCR_LLM_*`
do próprio OCR, o OCR as usa automaticamente, sem precisar de
arquivo de configuração.

### Usando o CC-Switch {#using-cc-switch}

Se você usa o [CC-Switch](https://github.com/farion1231/cc-switch) com o
[serviço de roteamento](https://www.ccswitch.io/en/docs?section=proxy&item=service)
ativado, aponte a `url` do provedor para o proxy local; nenhuma outra configuração é
necessária:

```bash
# Claude (Anthropic-compatible)
ocr config set providers.anthropic.url http://127.0.0.1:15721

# Codex / OpenAI-compatible — set that provider's url key instead
ocr config set providers.<name>.url http://127.0.0.1:15721/v1
```

A `api_key` pode ter qualquer valor. `extra_body` (e os outros campos por provedor)
continuam valendo normalmente.

### Enviar campos específicos do fornecedor {#send-vendor-specific-fields}

Alguns provedores exigem campos de requisição fora do padrão (como o `thinking`
no estilo do Bedrock). Use `extra_body` (mesclado em todas as requisições) para enviá-los
sem alterar o código-fonte:

```bash
ocr config set providers.anthropic.extra_body '{"thinking":{"type":"disabled"}}'
```

### Afinidade de sessão para cache de prompt {#session-affinity-for-prompt-caching}

O OCR deriva uma chave de afinidade de cache de prompt para cada conversa com o LLM, restrita
à sessão de revisão e à tarefa dentro dela
(`<session-id>-<task-type>-<scope-hash>`). Os caches de prompt correspondem por prefixos,
então chaves por conversa mantêm cada conversa em crescimento (como o loop de
ferramentas da revisão de um arquivo) em um nó de cache consistente, em vez de prender a execução
inteira a uma única chave sobrecarregada; o prefixo com o ID da sessão permite correlacionar os logs de cache
do provedor com os registros do `ocr session`.

Para ativar, inclua a variável de template `{ocr_session_key}` em valores de
`extra_headers` ou `extra_body`, onde o seu provedor espera a
chave; o OCR substitui pela chave da conversa a cada requisição e, caso contrário, não envia
nada:

```bash
# By OpenAI-style request body field (e.g. prompt_cache_key)
ocr config set providers.openai.extra_body '{"prompt_cache_key": "{ocr_session_key}"}'

# By HTTP header (e.g. x-session-affinity)
ocr config set custom_providers.my-gateway.extra_headers "x-session-affinity={ocr_session_key}"
```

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
- GitLab CI, Bitbucket Pipelines, CodeUp CI e GitFlic CI: defina a variável de CI `OCR_LANGUAGE=Japanese`. O exemplo do GitLab também a grava no arquivo de configuração, por compatibilidade com versões mais antigas da CLI.
- Gerrit: o exemplo fixa o OCR `1.14.0`, que não lê `OCR_LANGUAGE`. Use `ocr config set language Japanese` antes da revisão.

## Veja também {#see-also}

- [Início rápido](../quickstart/): configuração mínima e primeira revisão.
- [Referência da CLI](../cli-reference/): todas as flags que o comando de revisão aceita.
