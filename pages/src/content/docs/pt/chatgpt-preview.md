---
title: Prévia do login com ChatGPT
---

O OpenCodeReview pode usar o consumo elegível do plano ChatGPT por meio da Responses API pública da OpenAI. Esta prévia opcional está disponível na CLI de código aberto. O OpenCodeReview não cobra uma assinatura separada por ela. A elegibilidade de conta, workspace, região e modelo é definida pela OpenAI.

O provedor `chatgpt` usa o fluxo documentado Sign in with ChatGPT. O Sign in with ChatGPT é o padrão para `ocr auth login`, `status` e `logout`. O `--provider chatgpt` explícito continua suportado.

## Faça login e selecione um modelo {#sign-in-and-select-a-model}

```bash
ocr auth login --provider chatgpt
ocr config set provider chatgpt
ocr llm test
```

<details>
<summary>ocr llm models · extra_body</summary>

```bash
ocr llm models
ocr config set providers.chatgpt.model <model-slug>
```

O provedor aceita valores de modelo explícitos mesmo que o catálogo específico da conta não os inclua. Ele aceita os campos de `extra_body` `reasoning`, `text` e `prompt_cache_key`; rejeita substituições de endpoint, protocolo e credenciais.

</details>

O comando de catálogo mostra sugestões e nomes de exibição específicos da conta, na ordem do servidor. Sem um modelo configurado, o provedor seleciona o primeiro modelo visível na lista. Um slug configurado explicitamente ou passado em `--model` é enviado sem alterações à OpenAI, mesmo que não esteja no catálogo. A OpenAI decide se a conta selecionada pode usar esse modelo. O OpenCodeReview não tem restrições de modelo nem aliases embutidos para este provedor.

O esforço de raciocínio em `extra_body` é um parâmetro da API. A flag de revisão `--effort`, que é separada, controla as rodadas de revisão e os orçamentos de ferramentas do OpenCodeReview.

O login abre o navegador do sistema e escuta apenas em `127.0.0.1`. Use `--no-browser` para, em vez disso, mostrar uma URL local de uso único. A CLI nunca mostra uma URL de autorização que contenha uma dica de ID token guardada. A autenticação por device code não é suportada nesta prévia.

Esta prévia se destina ao uso local por uma pessoa com uma conta ChatGPT elegível. Não a use para revenda compartilhada ou hospedada, para CI compartilhado com credenciais pessoais nem como alternativa ao faturamento da API. A OpenAI define a elegibilidade de conta e de uso; esta documentação não promete economia nem disponibilidade.

Se o login der certo sem a permissão do plano ChatGPT, o OpenCodeReview guarda a identidade da conta e informa que o uso do plano está desativado. Solicite uma tela de consentimento para o registro ativo guardado com:

```bash
ocr auth login --provider chatgpt --enable-plan
# For another retained registration:
ocr auth login --provider chatgpt --enable-plan --account <saved-client-id>
```

Esta ação explícita envia `prompt=consent`, todos os escopos e o recurso solicitados e os IDs de cliente e de host salvos. Ela não pode ser combinada com `--new-account`. Um login comum de retorno não força o consentimento. A inferência continua desativada até que a concessão retornada permita o uso do plano. Em vez disso, você pode configurar um provedor com chave de API; o OpenCodeReview não troca a forma de faturamento automaticamente.

## Contas e logout {#accounts-and-sign-out}

```bash
ocr auth login --provider chatgpt --new-account
ocr auth status --provider chatgpt
ocr auth select <saved-client-id> --provider chatgpt
ocr auth login --provider chatgpt --account <saved-client-id>
ocr auth logout --provider chatgpt --account <saved-client-id>
```

Cada client ID emitido continua associado ao emissor e ao subject verificados, mesmo que vários registros compartilhem um e-mail. Um login de retorno reutiliza esse client ID. Depois de um `invalid_grant` na troca do código, o login reinicia a autorização uma vez, com o client ID emitido pelo callback e novos state, nonce e PKCE. Esse registro pendente nunca é ativado antes da validação da identidade assinada. Uma segunda falha interrompe o login e mantém as credenciais anteriores intactas.

O banco de credenciais é `~/.opencodereview/auth/chatgpt/accounts.json`. O `host.json`, separado, guarda um host ID estável da instalação. Os arquivos de credenciais são substituídos de forma atômica.

No Unix, os arquivos de credenciais usam permissões `0600` (somente o dono) e o diretório de armazenamento usa `0700`. No Windows, o acesso depende das ACLs herdadas do perfil de usuário local; o OpenCodeReview não define nem verifica uma DACL. No Windows, o [`os.Chmod`](https://pkg.go.dev/os#Chmod) do Go altera apenas o atributo de somente leitura. Use um perfil de usuário cujas ACLs restrinjam o acesso à sua conta, confira essas permissões antes de fazer login e evite locais de armazenamento compartilhados ou de acesso amplo. Um diretório dentro do perfil de usuário não garante acesso privado.

As alterações no armazenamento e a rotação do refresh compartilham um lock de arquivo do sistema operacional, mas a autorização no navegador roda fora dele, para que as outras contas continuem utilizáveis. Ao concluir, o armazenamento é recarregado e a revisão do registro guardado é verificada. Um logout, um refresh ou outro login concluído nesse registro invalida o resultado pendente. Atualizações de contas sem relação são preservadas. Os access tokens são renovados antes de expirar, com refresh tokens rotativos.

Se um refresh retornar novos tokens, mas a verificação for interrompida por um cancelamento ou por uma falha temporária ao buscar as chaves públicas para verificar o ID token, o OCR mantém os tokens recebidos. Execute o comando original de novo. A próxima requisição retoma a verificação, mesmo depois de reiniciar a CLI.

Se o ID token renovado falhar na validação da assinatura ou da identidade, o OCR para de tentar e pede que você faça login novamente. Execute o comando mostrado no erro, usando o client ID salvo:

```bash
ocr auth login --provider chatgpt --account <saved-client-id>
```

Um login bem-sucedido substitui as credenciais rejeitadas.

O logout tenta revogar a sessão renovável usando o refresh token mais recente, inclusive um substituto que esteja aguardando a verificação do ID token. Ele apaga os access, refresh e ID tokens e mantém o registro da conta e o host ID. Os logins seguintes omitem o `id_token_hint` após o logout. Se a revogação remota não puder ser confirmada, a CLI informa que os tokens locais foram apagados e orienta você a desconectar o app nas configurações do ChatGPT.

## Transporte e uso {#transport-and-usage}

Este provedor envia requisições apenas para `https://api.openai.com/v1/responses`. Substituições de endpoint, protocolo e credenciais são rejeitadas. Ele usa streaming com `store: false`, envia o histórico completo, agrupa as funções locais no namespace `ocr` e preserva os IDs de chamada e o raciocínio criptografado para os turnos seguintes. Só `response.completed` conta como sucesso. Streams com falha, incompletos ou interrompidos encerram a requisição, inclusive erros de limite de uso recebidos depois que a saída começou.

Os campos de requisição da prévia se limitam ao subconjunto suportado pela OpenAI. O `extra_body` aceita `reasoning`, `text` e `prompt_cache_key`; ele não pode substituir o modelo, o histórico, as ferramentas, o modo de stream nem a política de armazenamento. O uso bruto informado pelo provedor continua disponível na resposta, e a captura bruta opcional da revisão, que já existe, registra o stream sem os cabeçalhos de credenciais.

**Usando o plano ChatGPT:** as requisições elegíveis usam o plano ChatGPT da conta selecionada. [Gerencie o uso nas configurações do ChatGPT](https://chatgpt.com/settings/usage). Um erro de limite de uso pode refletir um limite de todo o plano ou específico do app; a CLI não deduz um horário de reinício.

Veja a [visão geral do SIWC para open source](https://developers.openai.com/siwc/token-sharing-open-source), o [contrato de login](https://developers.openai.com/siwc/token-sharing-open-source/sign-in) e as [limitações da prévia](https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations) da OpenAI para conhecer os requisitos atuais.

Veja a [Referência da CLI](../cli-reference/) para os comandos `ocr auth` e `ocr llm models`, e [Configuração](../configuration/) para as configurações do provedor.

<details>
<summary>OAuth / OpenID Connect</summary>

O OAuth solicita o conjunto completo e documentado de escopos do OpenID Connect e da OpenAI: `openid` verifica a identidade; `profile` e `email` fornecem as claims da conta; `offline_access` permite renovar o refresh token enquanto você está ausente; `resource.invoke` autoriza a invocação de recursos; e `chatgpt.tokens.use.direct` permite o uso direto da capacidade do plano ChatGPT. O registro dinâmico inicial inclui `agent_name_hint=OpenCodeReview`. O fluxo não solicita concessões de conectores e não reutiliza o registro de cliente da Codex CLI. Ele solicita apenas esses escopos documentados, e não permissões adicionais arbitrárias.

O registro do cliente é emitido pela OpenAI no primeiro login e fica guardado para aquela conta. No registro inicial, o app envia `OpenCodeReview` como nome do aplicativo. Esse valor é o mesmo em todas as instalações e não é enviado nos logins seguintes. Ele também envia, em todo login, um `ext_agent_host_id` estável e opaco desta instalação local. A mesma instalação mantém o mesmo host ID.

A autorização usa valores novos de state, nonce e PKCE. O state do callback é verificado antes da troca do código. A assinatura do ID token é verificada com o RSA JWKS do emissor; emissor, audiência, subject, validade e nonce são validados antes que a identidade retornada ou os escopos concedidos sejam considerados confiáveis.

</details>
