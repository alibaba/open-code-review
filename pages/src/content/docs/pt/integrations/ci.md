---
title: CI/CD
---

Use o OCR para revisar as alterações de um pull request (PR) ou merge request (MR) e publicar comentários nas linhas correspondentes. Escolha a plataforma:

[GitHub Actions](#github-actions) · [GitLab CI](#gitlab-ci) · [Outras plataformas](#other-platforms)

## GitHub Actions {#github-actions}

### Instalar o fluxo de trabalho {#github-setup}

Salve [ocr-review.yml](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/ocr-review.yml) como `.github/workflows/ocr-review.yml` na branch padrão. Mantenha `contents: read` e `pull-requests: write` para ler as alterações e publicar comentários.

O fluxo é executado em eventos `pull_request_target` (`opened`, `synchronize`, `reopened`). Membros, proprietários ou colaboradores podem iniciar um comentário no PR com `/open-code-review` ou `@open-code-review` para repetir a revisão.

> `pull_request_target` pode acessar segredos do repositório mesmo em PRs de forks. Mantenha o checkout da base confiável e a verificação do autor do comentário. Não execute código não confiável do PR neste job.

### Configurar o modelo {#required-secrets}

**Settings → Secrets and variables → Actions**

| Seção | Nome | Valor |
|---|---|---|
| Secrets | `OCR_LLM_URL` | Endpoint da API do modelo |
| Secrets | `OCR_LLM_AUTH_TOKEN` | Token da API |
| Variables | `OCR_LLM_MODEL` | ID do modelo |
| Variables | `OCR_LLM_USE_ANTHROPIC` | `true`: Anthropic Messages · `false`: OpenAI Chat Completions |

Abra um PR com uma pequena alteração de código. Confira a execução de **OpenCodeReview PR Review** em Actions e veja o resumo e os comentários em linha no PR.

### Parâmetros da Action {#action-inputs}

Adicione os parâmetros necessários ao bloco `with:` existente de `alibaba/open-code-review@main`. Mantenha as configurações do modelo, `base_ref` e `head_sha` para que as revisões por comentário usem os commits corretos.

```yaml
language: English
effort: medium
review_concurrency: '4'
stream_progress: 'true'
```

| Parâmetro | Uso |
|---|---|
| `ocr_version` | Versão da CLI, não a referência da Action. Padrão: `latest`. Use uma versão estável ≥ 1.9.6. |
| `effort` | Rodadas de revisão: `low` / `medium` / `high` · CLI ≥ 1.10.0 |
| `max_tokens_budget` | Limite flexível de tokens de entrada e saída. `0` significa sem limite. Se o orçamento acabar, confira a cobertura. |
| `stream_progress` | Exibir progresso no log do job. `true` → CLI ≥ 1.9.8 |
| `background` | [Contexto desta revisão](../../reviewing-requirements/) |
| `rule` | [Caminho do arquivo de regras](../../review-rules/) |
| `llm_protocol` | `anthropic` / `openai` / `openai-responses` (tem prioridade sobre `llm_use_anthropic`) |
| `llm_reasoning_effort` | `minimal` / `low` / `medium` / `high` / `max` · Somente para protocolos compatíveis com OpenAI. `reasoning_effort` em `llm_extra_body` tem prioridade. |
| `github_token` | Os comentários usam `GITHUB_TOKEN` por padrão. Veja o [exemplo com GitHub App](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/README.md#customize-the-review-comment-author-with-github-app). |

[action.yml](https://github.com/alibaba/open-code-review/blob/main/action.yml) · [JSON / SARIF](../../cli-reference/#output) · [Mais exemplos](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/README.md)

### Solução de problemas {#github-troubleshooting}

- **O fluxo não iniciou?** Confira a [política do fluxo](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution#creating-a-workflow-execution-policy) em **Settings → Actions → Policies**. Em repositórios públicos, permita explicitamente `pull_request_target` para este fluxo. Para repetir por comentário, permita também `issue_comment`.
- **Revisão incompleta?** Baixe os artefatos e confira `ocr-stderr.log` e `manifest.coverage` em `ocr-result.json`. Uma revisão parcial por limite de orçamento pode terminar com sucesso.

## GitLab CI {#gitlab-ci}

### Instalar os dois arquivos {#gitlab-setup}

Copie os dois arquivos para a raiz do repositório. [`.gitlab-ci.yml`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/.gitlab-ci.yml) executa o OCR nos MRs e [`post_review.py`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/post_review.py) publica o resumo e as discussões em linha.

Se já tiver um pipeline, salve o modelo como `ci/ocr-review.yml`, inclua-o na configuração existente e adicione `review` a `stages`. Deixe o script na raiz ou ajuste o caminho no job.

```yaml
include:
  - local: 'ci/ocr-review.yml'
```

### Variáveis de CI/CD {#gitlab-variables}

**Settings → CI/CD → Variables**

Defina `OCR_LLM_URL`, `OCR_LLM_AUTH_TOKEN` e `OCR_LLM_MODEL`. Mascare os tokens. O modelo de pipeline usa OpenAI Chat Completions e desativa o modo de raciocínio via `llm.extra_body`. Confira `llm.use_anthropic` e `llm.extra_body` de acordo com o provedor.

Para publicar, use `GITLAB_API_TOKEN` com escopo `api`. Sem ele, o script tenta `CI_JOB_TOKEN`, que pode não ter permissão para comentar. Disponibilize credenciais apenas para jobs confiáveis.

| Variável opcional | Finalidade |
|---|---|
| `OCR_VERSION` | Fixar a versão da CLI · Padrão: `latest` |
| `OCR_LANGUAGE` | Idioma da revisão |
| `OCR_BACKGROUND` | `--background` |
| `OCR_RULE` | `--rule` |
| `OCR_REVIEW_CONCURRENCY` | `--concurrency` |

### Conferir o resultado {#gitlab-results}

Abra um MR e confira o job `code-review`. Mesmo se a revisão falhar, o job tenta publicar os resultados disponíveis. Baixe os artefatos para consultar `.ocr/ocr-result.json` e `.ocr/ocr-stderr.log`.

- `Cannot find merge-base` → Mantenha `GIT_DEPTH: 0` para o Git encontrar o ancestral comum.
- `403` → Confira o acesso ao projeto, o escopo do token e a instância do GitLab.

[Exemplos e configurações avançadas do GitLab](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/README.md)

## Outras plataformas {#other-platforms}

[Bitbucket Pipelines](https://github.com/alibaba/open-code-review/blob/main/examples/bitbucket_pipelines/README.md) · [CodeUp](https://github.com/alibaba/open-code-review/blob/main/examples/codeup_ci/README.md) · [GitFlic](https://github.com/alibaba/open-code-review/blob/main/examples/gitflic_ci/README.md) · [Gerrit](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/README.md) · [Azure Pipelines](https://github.com/alibaba/open-code-review/blob/main/examples/azure_pipelines/README.md)

[Referência da CLI](../../cli-reference/) · [Configuração do modelo](../../configuration/) · [Configuração avançada](../../advanced-configuration/)
