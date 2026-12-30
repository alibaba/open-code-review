---
title: CI/CD
---

Run OCR on a pull request (PR) or merge request (MR) and post findings next to the changed lines. Choose your platform:

[GitHub Actions](#github-actions) · [GitLab CI](#gitlab-ci) · [Other platforms](#other-platforms)

## GitHub Actions {#github-actions}

### Install the workflow {#github-setup}

Save [ocr-review.yml](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/ocr-review.yml) as `.github/workflows/ocr-review.yml` on your default branch. Keep `contents: read` and `pull-requests: write` so the job can read changes and post comments.

The workflow runs on `pull_request_target` (`opened`, `synchronize`, `reopened`). To rerun it, a member, owner or collaborator can start a PR comment with `/open-code-review` or `@open-code-review`.

> `pull_request_target` can access repository secrets even for forks. Keep the trusted base checkout and comment author checks. Never run untrusted PR code in this job.

### Configure the model {#required-secrets}

**Settings → Secrets and variables → Actions**

| Where | Name | Value |
|---|---|---|
| Secrets | `OCR_LLM_URL` | Model API endpoint |
| Secrets | `OCR_LLM_AUTH_TOKEN` | API token |
| Variables | `OCR_LLM_MODEL` | Model ID |
| Variables | `OCR_LLM_USE_ANTHROPIC` | `true`: Anthropic Messages · `false`: OpenAI Chat Completions |

Open a PR with a small code change. Check the **OpenCodeReview PR Review** run in Actions, then look for the summary and any inline comments on the PR.

### Action inputs {#action-inputs}

Add the inputs you need to the existing `with:` block of `alibaba/open-code-review@main`. Keep the model settings, `base_ref` and `head_sha` so comment-triggered reviews use the correct commits.

```yaml
language: English
effort: medium
review_concurrency: '4'
stream_progress: 'true'
```

| Input | Usage |
|---|---|
| `ocr_version` | CLI version, not the Action ref. Default: `latest`. Stable releases ≥ 1.9.6. |
| `effort` | Review rounds: `low` / `medium` / `high` · CLI ≥ 1.10.0 |
| `max_tokens_budget` | Soft limit on total input and output tokens. `0` means unlimited. Check coverage if the budget runs out. |
| `stream_progress` | Show progress in the job log. `true` → CLI ≥ 1.9.8 |
| `background` | [Context for this review](../../reviewing-requirements/) |
| `rule` | [Path to a rules file](../../review-rules/) |
| `llm_protocol` | `anthropic` / `openai` / `openai-responses` (overrides `llm_use_anthropic`) |
| `llm_reasoning_effort` | `minimal` / `low` / `medium` / `high` / `max` · OpenAI-compatible protocols only. An explicit `reasoning_effort` in `llm_extra_body` takes precedence. |
| `github_token` | Token used to post comments. Defaults to `GITHUB_TOKEN`. See the [GitHub App example](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/README.md#customize-the-review-comment-author-with-github-app). |

[action.yml](https://github.com/alibaba/open-code-review/blob/main/action.yml) · [JSON / SARIF](../../cli-reference/#output) · [More examples](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/README.md)

### Troubleshooting {#github-troubleshooting}

- **No run?** Check the [workflow policy](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution#creating-a-workflow-execution-policy) under **Settings → Actions → Policies**. For public repositories, ensure it explicitly permits `pull_request_target` for this workflow. Reruns by comment need `issue_comment`.
- **Incomplete review?** Download the run artifacts and inspect `ocr-stderr.log` and `manifest.coverage` in `ocr-result.json`. A budget-limited run can exit successfully with partial coverage.

## GitLab CI {#gitlab-ci}

### Install both files {#gitlab-setup}

Copy both files to the repository root. [`.gitlab-ci.yml`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/.gitlab-ci.yml) runs OCR for merge requests. [`post_review.py`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/post_review.py) posts the summary and inline discussions.

If you already have a pipeline, save the template as `ci/ocr-review.yml` and include it in your existing file. Add `review` to your `stages` list. Keep the script at the repository root or adjust its path in the job.

```yaml
include:
  - local: 'ci/ocr-review.yml'
```

### CI/CD variables {#gitlab-variables}

**Settings → CI/CD → Variables**

Set `OCR_LLM_URL`, `OCR_LLM_AUTH_TOKEN` and `OCR_LLM_MODEL`. Mask tokens. The template uses OpenAI Chat Completions and disables thinking via `llm.extra_body`. Check `llm.use_anthropic` and `llm.extra_body` against your provider before running it.

For posting, use `GITLAB_API_TOKEN` with `api` scope. Without it, the script tries `CI_JOB_TOKEN`, which may lack permission to comment. Only expose credentials to trusted jobs.

| Optional variable | Purpose |
|---|---|
| `OCR_VERSION` | Pin the CLI version · Default: `latest` |
| `OCR_LANGUAGE` | Review language |
| `OCR_BACKGROUND` | `--background` |
| `OCR_RULE` | `--rule` |
| `OCR_REVIEW_CONCURRENCY` | `--concurrency` |

### Check the result {#gitlab-results}

Open a merge request and check the `code-review` job. The job attempts to post available results even when the review fails. Download the artifacts to inspect `.ocr/ocr-result.json` and `.ocr/ocr-stderr.log`.

- `Cannot find merge-base` → Keep `GIT_DEPTH: 0` so Git can find the common ancestor.
- `403` → Check the posting account's project membership, token scope and GitLab instance.

[GitLab examples and advanced settings](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/README.md)

## Other platforms {#other-platforms}

[Bitbucket Pipelines](https://github.com/alibaba/open-code-review/blob/main/examples/bitbucket_pipelines/README.md) · [CodeUp](https://github.com/alibaba/open-code-review/blob/main/examples/codeup_ci/README.md) · [GitFlic](https://github.com/alibaba/open-code-review/blob/main/examples/gitflic_ci/README.md) · [Gerrit](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/README.md) · [Azure Pipelines](https://github.com/alibaba/open-code-review/blob/main/examples/azure_pipelines/README.md)

[CLI Reference](../../cli-reference/) · [Model Configuration](../../configuration/) · [Advanced Configuration](../../advanced-configuration/)
