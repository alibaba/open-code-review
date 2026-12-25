---
title: CI/CD
sidebar:
  order: 4
---

Rode o OCR em todo Pull Request ou Merge Request. O repositório upstream
traz dois pipelines prontos para você copiar e configurar: um para o
GitHub Actions e outro para o GitLab CI. Os dois são invólucros finos em torno do
comando principal documentado na [Referência da CLI](../cli-reference/#json).

## Como funciona a integração com CI/CD {#how-ci-cd-integration-works}

Todas as receitas desta página seguem o mesmo padrão; as seções de GitHub
Actions e GitLab CI abaixo são apenas implementações concretas
dele:

1. **Disparar em um evento de PR / MR.** Um novo pull request, um merge
   request atualizado ou um comentário manual `/open-code-review` inicia
   o job.
2. **Instalar o `ocr`** no runner, normalmente com
   `npm install -g @alibaba-group/open-code-review`. O runner é
   efêmero, então isso acontece a cada execução.
3. **Configurar o LLM** a partir dos segredos do CI via `ocr config set`
   (endpoint, token, modelo). Não há um `~/.opencodereview` persistido
   para usar como alternativa.
4. **Rodar a revisão no modo range** com saída legível por máquina, para que o
   stdout seja um envelope JSON limpo:

   ```bash
   ocr review \
     --from "origin/<base-branch>" \
     --to "origin/<head-branch>" \
     --format json \
     --audience agent
   ```

   `--format json` gera um payload fácil de interpretar; `--audience agent`
   suprime as linhas de progresso. Veja a
   [saída JSON](../cli-reference/#json) para o envelope que todas as
   receitas consomem.
5. **Interpretar o JSON** e percorrer `comments[]`.
6. **Publicar os comentários** no PR / MR pela API de revisão do
   provedor. Entradas sem informação de linha válida (apontamentos no nível do arquivo) são
   reunidas em uma nota de resumo em vez de publicadas inline; a
   etapa de publicação também recorre a um comentário de resumo simples se a
   API de envio inline em lote rejeitar a requisição.

Dois tipos de credenciais sempre entram em jogo: as **credenciais do LLM**,
que o OCR usa para gerar os apontamentos, e um **token de escrita no PR/MR**, que a
etapa de publicação usa para comentar. A receita do GitHub obtém este último
de graça via `GITHUB_TOKEN`; o GitLab recomenda um
`GITLAB_API_TOKEN` explícito, mas o `CI_JOB_TOKEN` embutido é usado como
alternativa em MRs de forks (ele consegue publicar discussões via `/discussions`);
um token dedicado é recomendado por confiabilidade.

## GitHub Actions {#github-actions}

O workflow upstream fica em
[`examples/github_actions/ocr-review.yml`](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/ocr-review.yml).

### O que ele faz {#what-it-does}

- Dispara em `pull_request_target` (`opened`, `synchronize`, `reopened`) **e** em eventos `issue_comment`
  cujo corpo começa com `/open-code-review` ou `@open-code-review`;
  este último permite que os revisores rodem o OCR de novo quando quiserem, comentando em um PR.
  (O [`pull_request_target`](https://docs.github.com/en/actions/reference/security/securely-using-pull_request_target) é usado no lugar de `pull_request` para que
  os segredos fiquem disponíveis até em PRs abertos a partir de forks; o OCR só lê
  o diff e não executa código do PR.)
- Instala o OCR via `npm install -g @alibaba-group/open-code-review`,
  grava a configuração com `ocr config set` e depois roda o comando principal no
  modo de intervalo entre branches.
- Interpreta o envelope JSON e publica cada apontamento como um comentário de revisão
  inline pela API de Pull Request Review do GitHub. Comentários sem
  informação de linha são reunidos no corpo do resumo. Se o envio em lote
  falhar, ele passa a publicar os comentários um a um e mostra
  estatísticas em um comentário de resumo.

### Instalação {#install}

Coloque o workflow no seu repositório:

```bash
mkdir -p .github/workflows
curl -o .github/workflows/ocr-review.yml \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/examples/github_actions/ocr-review.yml
```

A partir de [2 de dezembro de 2026](https://github.blog/changelog/2026-11-02-pull_request_target-blocked-by-default-december-2/), o GitHub vai bloquear `pull_request_target` por padrão nos repositórios públicos que hospeda, a menos que uma política de eventos do Actions aplicável o permita explicitamente. Se você precisa que o OCR continue rodando automaticamente quando um PR é aberto, atualizado ou reaberto, vá em **Settings → Actions → Policies** no seu repositório e [crie ou atualize uma política para o workflow](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution#creating-a-workflow-execution-policy).

- Para uma nova política, clique em **Add target** em **Target workflows** e informe `.github/workflows/ocr-review.yml`.
- Em **Restrict events**, permita `pull_request_target` para revisões automáticas e `issue_comment` para novas revisões disparadas por comentário.
- Defina **Enforcement status** como **Active** e salve a política.
- Observação: antes de atualizar uma política existente, confira se ela se aplica apenas a `.github/workflows/ocr-review.yml`.

### Segredos necessários {#required-secrets}

Defina em **Settings → Secrets and variables → Actions**:

| Segredo | Obrigatório | Descrição |
|---|---|---|
| `OCR_LLM_URL` | Sim | Endpoint da API do LLM (por exemplo, `https://api.openai.com/v1/chat/completions`). |
| `OCR_LLM_AUTH_TOKEN` | Sim | Token de autenticação da API do LLM. Este segredo de CI é passado para `ocr config set llm.auth_token`. (A variável de ambiente direta do OCR é `OCR_LLM_TOKEN`, e não `OCR_LLM_AUTH_TOKEN`.) |
| `OCR_LLM_MODEL` | Não | Nome do modelo. Não há padrão; precisa ser definido explicitamente. |
| `OCR_LLM_USE_ANTHROPIC` | Não | Defina como `true` para modelos Anthropic Claude. |

O `GITHUB_TOKEN` é fornecido automaticamente; o workflow declara
`pull-requests: write` para poder publicar comentários de revisão.

> O workflow também executa
> `ocr config set llm.extra_body '{"thinking": {"type": "disabled"}}'`
> na inicialização, o que desliga as requisições em modo thinking, por
> compatibilidade com provedores de LLM que não aceitam esse campo.
> Remova a linha se o seu provedor precisa do modo thinking ligado.

### Inputs da Action {#action-inputs}

O workflow upstream delega a revisão à action composta reutilizável
([`action.yml`](https://github.com/alibaba/open-code-review/blob/main/action.yml))
via `uses: alibaba/open-code-review@main`. Além das credenciais acima,
estes inputs ajustam a revisão em si; passe-os em `with:` na etapa da
action:

| Input | Padrão | Descrição |
|---|---|---|
| `effort` | `''` | Preset de esforço da revisão passado para `ocr review --effort`: `low`, `medium` ou `high` (sem diferenciar maiúsculas de minúsculas). Vazio mantém o padrão da CLI (o valor configurado, ou medium). Exige o OCR v1.10.0 ou mais recente; a action falha logo, com um erro claro, em versões anteriores. |
| `max_tokens_budget` | `''` | Limite total de tokens (entrada + saída) passado para `ocr review --max-tokens-budget`. Vazio ou `'0'` significa ilimitado. É verificado antes de cada rodada do LLM: uma subtarefa que já passou do limite ganha uma última rodada para enviar os apontamentos, nenhuma subtarefa nova é despachada, e os arquivos acima do orçamento e os pulados são informados como `failed(budget)`. Uma revisão parcial apenas por orçamento, com cobertura utilizável, sai com 0. Falhas operacionais (como timeouts ou erros do provedor) e revisões que falharam por completo (mesmo que só por orçamento) saem com código diferente de zero. A CLI emite os resultados disponíveis. A Action tenta publicar o relatório antes de retornar o mesmo código de saída. |
| `llm_reasoning_effort` | `''` | Profundidade de raciocínio para modelos com um campo de requisição `reasoning_effort` ajustável (por exemplo, GLM-5.x e modelos de raciocínio da OpenAI): `minimal`, `low`, `medium`, `high`, `max` (sem diferenciar maiúsculas de minúsculas). É mesclado no corpo da requisição via `llm_extra_body`, então funciona com todas as versões publicadas da CLI; uma chave `reasoning_effort` explícita em `llm_extra_body` tem prioridade sobre este input. Vazio (o padrão) não envia nada. Só para protocolos compatíveis com OpenAI: a API da Anthropic rejeita campos desconhecidos no corpo, então a action falha logo nesse protocolo; controle o thinking da Anthropic com uma chave explícita em `llm_extra_body`. |
| `stream_progress` | `'false'` | `'true'` transmite as linhas de progresso `[ocr]` ao vivo para o log do workflow (público humano, no stderr), em vez de ficar em silêncio até o fim da execução. Só afeta a exibição: o stderr continua sendo capturado em um arquivo para os artefatos e a publicação dos comentários. |

```yaml
- uses: alibaba/open-code-review@main
  with:
    llm_url: ${{ secrets.OCR_LLM_URL }}
    llm_auth_token: ${{ secrets.OCR_LLM_AUTH_TOKEN }}
    llm_model: ${{ vars.OCR_LLM_MODEL }}
    llm_use_anthropic: ${{ vars.OCR_LLM_USE_ANTHROPIC }}
    effort: high
    max_tokens_budget: '10000000'
    llm_reasoning_effort: low
    stream_progress: 'true'
```

Veja o [`action.yml`](https://github.com/alibaba/open-code-review/blob/main/action.yml)
para a lista completa de inputs, incluindo os modos de publicação (`sticky_summary`, `incremental`),
o roteamento por severidade/categoria e os checkpoints entre pushes.

### Personalização {#customization}

Tudo o que vem a seguir são edições no arquivo de workflow que você acabou de copiar
(`.github/workflows/ocr-review.yml`).

#### Contexto de background {#background-context}

`--background` é a flag de maior impacto; veja as
[dicas que valem para todos os padrões](../#tips-that-apply-to-every-pattern).
Passe o título do PR (funciona especialmente bem quando os títulos seguem uma
convenção semântica como `feat(auth): add OAuth2 support`):

```yaml
- name: Run OCR review
  env:
    PR_TITLE: ${{ github.event.pull_request.title }}
    BASE_REF: ${{ github.base_ref }}
    HEAD_REF: ${{ github.head_ref }}
  run: |
    ocr review \
      --background "$PR_TITLE" \
      --from "origin/$BASE_REF" \
      --to "origin/$HEAD_REF" \
      --format json --audience agent
```

Passe valores controlados pelo PR por `env:`, em vez de
interpolar `${{ }}` diretamente em `run:`. O GitHub substitui
`${{ }}` textualmente *antes* de o shell interpretar a linha, então um título de PR
ou um nome de branch com metacaracteres de shell seria
executado no seu runner.

#### Regras personalizadas {#custom-rules}

Passe um arquivo de regras específico do projeto com `--rule`:

```yaml
- name: Run OCR review
  env:
    BASE_REF: ${{ github.base_ref }}
    HEAD_REF: ${{ github.head_ref }}
  run: |
    ocr review --rule ./my-rules.json \
      --from "origin/$BASE_REF" \
      --to "origin/$HEAD_REF"
```

Veja [Regras de revisão](../../review-rules/) para o esquema.

#### Concorrência {#concurrency}

O padrão são 8 sub-agentes em paralelo, um por subtarefa. Reduza esse número em
PRs grandes para ficar abaixo dos limites de taxa do seu provedor de LLM:

```yaml
- name: Run OCR review
  env:
    BASE_REF: ${{ github.base_ref }}
    HEAD_REF: ${{ github.head_ref }}
  run: |
    ocr review --concurrency 5 \
      --from "origin/$BASE_REF" \
      --to "origin/$HEAD_REF"
```

#### Padrão de disparo {#trigger-pattern}

O workflow padrão dispara quando um PR é **aberto** e em comentários de PR
que começam com `/open-code-review` ou `@open-code-review`. Dois ajustes
comuns:

Rodar em mais eventos do ciclo de vida do PR (por exemplo, revisar de novo quando novos commits
são enviados):

```yaml
on:
  pull_request:
    types: [opened, synchronize, reopened, ready_for_review]
```

Usar outra palavra-chave no comentário:

```yaml
if: |
  github.event_name == 'pull_request' ||
  (github.event_name == 'issue_comment'
    && github.event.issue.pull_request
    && startsWith(github.event.comment.body, '/review'))
```

A verificação `github.event.issue.pull_request` garante que o comentário está
em um PR, e não em uma issue comum.

#### Fixar a versão do OCR {#pin-the-ocr-version}

O workflow padrão instala a versão publicada mais recente. Para fixar:

```yaml
- name: Install OpenCodeReview
  run: npm install -g @alibaba-group/open-code-review@1.0.0
```

#### Publicar com a identidade de um GitHub App {#post-under-a-github-app-identity}

Por padrão, os comentários de revisão vêm de `github-actions[bot]`. Para publicar
como um bot com marca própria, como `OpenCodeReview Bot`, troque o `GITHUB_TOKEN`
por um token de instalação de um GitHub App.

1. **Crie o app** em *Settings → Developer settings → GitHub
   Apps → New GitHub App*. Desative o webhook (não é necessário neste
   caso). Em *Repository permissions*, conceda:
   - **Pull requests**: Read and write
   - **Contents**: Read-only (para buscar os diffs)
   - **Metadata**: Read-only (obrigatório)

2. **Gere uma chave privada** na página de configurações do app e baixe
   o arquivo `.pem`. Anote o **App ID** na mesma página.

3. **Instale o app** nos repositórios que você quer que o OCR revise.
   O Installation ID aparece na URL após a instalação, por exemplo
   `https://github.com/settings/installations/12345` → o ID é `12345`.

4. **Adicione três segredos** em *Settings → Secrets and variables →
   Actions*:

   | Segredo | Valor |
   |---|---|
   | `GITHUB_APP_ID` | O App ID. |
   | `GITHUB_APP_PRIVATE_KEY` | O conteúdo completo do arquivo `.pem`, incluindo as linhas `-----BEGIN RSA PRIVATE KEY-----` e `-----END RSA PRIVATE KEY-----`. |
   | `GITHUB_APP_INSTALLATION_ID` | O Installation ID. |

5. **Gere um token e use-o** na etapa que publica os comentários:

   ```yaml
   - name: Get GitHub App Token
     id: app-token
     uses: actions/create-github-app-token@v1
     with:
       app-id: ${{ secrets.GITHUB_APP_ID }}
       private-key: ${{ secrets.GITHUB_APP_PRIVATE_KEY }}

   - name: Post review comments to PR
     uses: actions/github-script@v7
     with:
       github-token: ${{ steps.app-token.outputs.token }}
       script: |
         # ...existing post script...
   ```

As revisões agora aparecem como publicadas com o nome do seu app, em vez de
`github-actions[bot]`.

#### Enviar os apontamentos ao GitHub Code Scanning (SARIF) {#upload-findings-to-github-code-scanning-sarif}

`--format sarif` grava um relatório
[SARIF 2.1.0](https://docs.oasis-open.org/sarif/sarif/v2.1.0/sarif-v2.1.0.html)
no stdout. Redirecione-o para um arquivo e envie-o com a action
`upload-sarif` do CodeQL, para que os apontamentos apareçam em
**Security → Code scanning**:

```yaml
- name: Run OCR review
  env:
    BASE_REF: ${{ github.base_ref }}
    HEAD_REF: ${{ github.head_ref }}
  run: |
    ocr review \
      --from "origin/$BASE_REF" \
      --to "origin/$HEAD_REF" \
      --format sarif --audience agent > results.sarif

- uses: github/codeql-action/upload-sarif@v3
  with:
    sarif_file: results.sarif
```

O SARIF é legível por máquina, então o OCR suprime as linhas de progresso no stdout
e o `results.sarif` contém apenas o relatório. O `--preview` não
suporta `--format sarif`; rode uma revisão completa (ou `ocr scan`) para
gerar um relatório.

### Solução de problemas {#troubleshooting}

| Sintoma | Causa / Solução |
|---|---|
| `Cannot find merge-base` | A etapa de checkout usou um clone raso, mas a revisão no modo range precisa do histórico completo. O workflow upstream define `fetch-depth: 0` em `actions/checkout`; mantenha essa configuração se editar o arquivo. |
| `Failed to parse OCR output` | `OCR_LLM_URL` ou `OCR_LLM_AUTH_TOKEN` está ausente ou errado. Confira de novo os valores em *Settings → Secrets and variables → Actions*. |
| Os comentários de revisão caem nas linhas erradas | Normalmente significa que o diff mudou entre o início da revisão e a publicação dos comentários. Nesse caso, o script de publicação recorre a um comentário simples na issue; nada a fazer. |

> **Observação.** A variável de ambiente `OCR_DEBUG` **ainda não está implementada**
> no OCR; definir `OCR_DEBUG: "1"` não tem efeito. Ela está documentada
> aqui caso seja ligada no futuro. Para o relatório bruto e o stderr, baixe o artefato do workflow ou rode `ocr review` localmente.

## GitLab CI {#gitlab-ci}

O pipeline upstream fica em
[`examples/gitlab_ci/.gitlab-ci.yml`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/.gitlab-ci.yml).

### O que ele faz {#what-it-does-2}

- Dispara em eventos `merge_requests` (todos os eventos de MR: criação,
  atualizações, reabertura).
- Roda em uma imagem `node:24.22.1-trixie`, instala o OCR, configura-o via
  `ocr config set` e depois roda o comando principal no modo de diff do MR.
- Interpreta o envelope JSON com um script Python embutido e publica
  cada apontamento como uma Discussion do GitLab (inline no diff), usando
  o endpoint `versions` do MR para calcular os `base_sha` /
  `start_sha` / `head_sha` corretos e posicionar com precisão. Recorre a
  notas comuns do MR para qualquer comentário que não possa ser publicado inline e
  termina com uma nota de resumo.

### Instalação {#install-2}

Coloque o pipeline na raiz do seu repositório:

```bash
curl -o .gitlab-ci.yml \
  https://raw.githubusercontent.com/alibaba/open-code-review/main/examples/gitlab_ci/.gitlab-ci.yml
```

Se você já tem um `.gitlab-ci.yml` e quer mantê-lo, copie
a receita para outro caminho e inclua-a com `include:`:

```yaml
include:
  - local: 'ci/ocr-review.gitlab-ci.yml'
```

### Variáveis de CI/CD necessárias {#required-ci-cd-variables}

Defina em **Settings → CI/CD → Variables**:

| Variável | Obrigatória | Mascarada | Descrição |
|---|---|---|---|
| `OCR_LLM_URL` | Sim | Não | URL do endpoint da API do LLM. |
| `OCR_LLM_AUTH_TOKEN` | Sim | Sim | Token de autenticação da API. Esta variável de CI é passada para `ocr config set llm.auth_token`. (A variável de ambiente direta do OCR é `OCR_LLM_TOKEN`, e não `OCR_LLM_AUTH_TOKEN`.) |
| `OCR_LLM_MODEL` | Não | Não | Nome do modelo. Não há padrão; precisa ser definido explicitamente. |
| `GITLAB_API_TOKEN` | Não | Sim | Token de acesso de projeto / pessoal / de grupo com escopo `api`. Opcional: o `CI_JOB_TOKEN` embutido é usado como alternativa quando ele não existe (por exemplo, em MRs de forks). Um `GITLAB_API_TOKEN` dedicado é recomendado por confiabilidade. |
| `OCR_LLM_USE_ANTHROPIC` | Não | Não | Literal booleano válido para `ocr config set llm.use_anthropic` (por exemplo, `true`/`false`); padrão `false`. Deve ficar sem máscara. Um valor inválido faz o job falhar. |

> Deixe `OCR_LLM_USE_ANTHROPIC` sem máscara: `true`/`false` são mais curtos que o comprimento mínimo do GitLab para valores mascarados, e um booleano não é segredo. O pipeline usa `false` por padrão; use `true` para o formato da API Anthropic.

> O pipeline também executa
> `ocr config set llm.extra_body '{"thinking": {"type": "disabled"}}'`
> na inicialização, o que desliga as requisições em modo thinking, por
> compatibilidade com provedores de LLM que não aceitam esse campo.
> Remova a linha se o seu provedor precisa do modo thinking ligado.

> **Dica rápida para nomear o bot.** Em Project Access Tokens e Group
> Access Tokens, o **nome** do token é o que aparece ao lado das
> discussões do MR. Chamar o token de `OpenCodeReview Bot` é um jeito rápido
> de dar uma marca ao revisor sem configurar mais nada; prático
> quando você não precisa da configuração mais duradoura com conta de serviço
> documentada em [Publicar com a identidade de uma conta de serviço](#post-under-a-service-account-identity).

### Personalização {#customization-2}

Tudo o que vem a seguir são edições no `.gitlab-ci.yml` que você acabou de
copiar.

#### Contexto de background {#background-context-2}

Passe o título do MR para `--background`; é especialmente útil quando os títulos
seguem uma convenção semântica como `feat(auth): add OAuth2 support`:

```yaml
script:
  - |
    ocr review \
      --background "$CI_MERGE_REQUEST_TITLE" \
      --from "origin/$CI_MERGE_REQUEST_TARGET_BRANCH_NAME" \
      --to "${CI_COMMIT_SHA}" \
      --format json --audience agent
```

#### Regras personalizadas e concorrência {#custom-rules-and-concurrency}

As mesmas flags da receita do GitHub Actions: passe `--rule` para um
arquivo de regras específico do projeto e `--concurrency` para limitar os sub-agentes
em paralelo (padrão 8, um por subtarefa):

```yaml
script:
  - |
    ocr review --rule ./my-rules.json --concurrency 5 \
      --from "origin/$CI_MERGE_REQUEST_TARGET_BRANCH_NAME" \
      --to "${CI_COMMIT_SHA}"
```

Veja [Regras de revisão](../../review-rules/) para o esquema das regras.

#### Fixar a versão do OCR {#pin-the-ocr-version-2}

```yaml
script:
  - npm install -g @alibaba-group/open-code-review@1.0.0
```

#### Evitar revisar de novo a cada push {#avoid-re-reviewing-on-every-push}

`only: [merge_requests]` dispara em **toda** atualização do MR, o que pode
consumir muitos tokens do LLM em MRs de longa duração. O GitLab não tem um evento nativo
"só na criação", então o padrão recomendado é detectar
notas do OCR já existentes antes de rodar a revisão e desistir se houver
alguma. Substitua a chamada `ocr review` por um wrapper em Python:

```python
import json, os, sys, urllib.request

GITLAB_URL = os.environ.get("CI_SERVER_URL", "https://gitlab.com")
PROJECT_ID = os.environ["CI_PROJECT_ID"]
MR_IID     = os.environ["CI_MERGE_REQUEST_IID"]
API_TOKEN  = os.environ["GITLAB_API_TOKEN"]

url = (
    f"{GITLAB_URL}/api/v4/projects/{PROJECT_ID}"
    f"/merge_requests/{MR_IID}/notes?per_page=100"
)
req = urllib.request.Request(url, headers={"PRIVATE-TOKEN": API_TOKEN})
with urllib.request.urlopen(req) as resp:
    notes = json.loads(resp.read().decode())

if any("OpenCodeReview" in n.get("body", "") for n in notes):
    print("OCR already reviewed this MR. Skipping to save tokens.")
    sys.exit(0)

# ...otherwise call `ocr review ...` as usual, write the JSON, then run post_review.py.
# Exit with the review's non-zero status, or the poster's status when it passed.
```

Rode o `post_review.py` a partir do wrapper, depois da revisão, e remova a
etapa de publicação separada do template. Uma execução pulada não grava resultado, e
o `post_review.py` sai com código diferente de zero quando o resultado está ausente, então uma
etapa de publicação separada falharia em todo push para um MR já revisado.
Preserve os dois status: saia com o status diferente de zero da revisão ou com o
status do publicador quando a revisão passou. Quando a revisão é pulada, nenhum
relatório dotenv é gerado; jobs seguintes não devem presumir que as
variáveis `OCR_COMMENTS_*` ou `OCR_SUMMARY_URL` estão definidas.

Para forçar uma nova revisão depois disso, apague as notas anteriores do OCR
no MR; a próxima execução do pipeline não vai encontrar notas do OCR e seguirá em frente.

#### GitLab auto-hospedado {#self-hosted-gitlab}

Não é preciso mudar código. O script de publicação lê `CI_SERVER_URL`
(que o GitLab define automaticamente em todo runner), então ele fala com
a sua própria instância sem configuração extra. Só garanta que o
`GITLAB_API_TOKEN` foi emitido pela sua instância auto-hospedada, e não pelo
`gitlab.com`.

#### Publicar com a identidade de uma conta de serviço {#post-under-a-service-account-identity}

Por padrão, as discussões da revisão aparecem com o usuário dono do
`GITLAB_API_TOKEN`. Use uma conta de serviço do projeto para ter uma
identidade de bot com marca própria, como `OpenCodeReview Bot`.

1. **Crie a conta de serviço** em *Project → Settings → Service
   Accounts → New service account*. O nome que você escolher (por exemplo,
   `OpenCodeReview Bot`) é o que aparece ao lado das discussões do MR.

2. **Convide-a para o projeto** em *Settings → Members → Invite
   member*. Pesquise pelo nome da conta de serviço e atribua
   `Developer` ou `Maintainer`; os dois têm as permissões necessárias
   para publicar discussões.

3. **Emita um token de acesso** em *Settings → Service Accounts → (a
   conta) → Add new token*. Escopo necessário: `api`. Copie o token
   imediatamente; o GitLab só o mostra uma vez.

4. **Troque o valor do token** em *Settings → CI/CD → Variables*:
   substitua o valor atual de `GITLAB_API_TOKEN` pelo token da conta
   de serviço (mantenha o mesmo nome de variável).

Agora as discussões são publicadas com o nome da conta de serviço, e não
com o do usuário que criou o token originalmente.

### Solução de problemas {#troubleshooting-2}

| Sintoma | Causa / Solução |
|---|---|
| `Cannot find merge-base` | O runner usou um clone raso. O pipeline upstream define `GIT_DEPTH: 0` para forçar um clone completo; mantenha essa configuração se editar o arquivo. |
| `API error 403` ao publicar | O `GITLAB_API_TOKEN` não tem o escopo `api`, não é membro do projeto ou, em instâncias auto-hospedadas, foi emitido por outra instância. Emita de novo com escopo `api` e adicione-o novamente em *Settings → CI/CD → Variables*. |
| `Failed to parse OCR output` | `OCR_LLM_URL` ou `OCR_LLM_AUTH_TOKEN` está errado. Confira de novo os valores em *Settings → CI/CD → Variables*. |
| Os comentários inline caem nas linhas erradas | O GitLab exige correspondência exata de SHA para discussões inline; o script de publicação busca os metadados de `versions` para obter os `base_sha` / `start_sha` / `head_sha` corretos. Se ainda assim um apontamento não puder ser ancorado, ele vira uma nota simples no MR. |

O pipeline grava o JSON bruto da revisão em `/tmp/ocr-result.json` e
o stderr em `/tmp/ocr-stderr.log`. Use `cat` neles em uma etapa de depuração para inspecionar
o que o OCR retornou:

```yaml
script:
  - cat /tmp/ocr-result.json
  - cat /tmp/ocr-stderr.log
```

## Veja também {#see-also}

- [Referência da CLI](../cli-reference/#json): o formato da saída JSON que os dois pipelines
  consomem, útil ao escrever o seu próprio script de CI do zero.
- [Configuração](../../configuration/): todas as variáveis de ambiente e chaves
  de configuração que o OCR respeita.
