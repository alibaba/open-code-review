---
title: CI/CD
---

在拉取请求（PR）或合并请求（MR）中自动审查变更，把发现的问题直接标在对应代码行旁。选择你的平台：

[GitHub Actions](#github-actions) · [GitLab CI](#gitlab-ci) · [其他平台](#other-platforms)

## GitHub Actions {#github-actions}

### 安装工作流 {#github-setup}

将 [ocr-review.yml](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/ocr-review.yml) 保存到默认分支的 `.github/workflows/ocr-review.yml`。保留 `contents: read` 和 `pull-requests: write` 权限，以便读取变更和发布评论。

工作流监听 `pull_request_target` 的 `opened`、`synchronize` 和 `reopened` 事件。成员、所有者或协作者在 PR 中发表以 `/open-code-review` 或 `@open-code-review` 开头的评论，即可重新审查。

> 即使 PR 来自 Fork，`pull_request_target` 也能访问仓库密钥。保留模板中检出可信基线和检查评论者身份的步骤，不要在此任务中执行不受信任的 PR 代码。

### 配置模型 {#required-secrets}

**Settings → Secrets and variables → Actions**

| 位置 | 名称 | 值 |
|---|---|---|
| Secrets | `OCR_LLM_URL` | 模型 API 端点地址 |
| Secrets | `OCR_LLM_AUTH_TOKEN` | API 令牌 |
| Variables | `OCR_LLM_MODEL` | 模型 ID |
| Variables | `OCR_LLM_USE_ANTHROPIC` | `true`: Anthropic Messages · `false`: OpenAI Chat Completions |

创建一个包含少量代码变更的 PR。在 Actions 中查看 **OpenCodeReview PR Review** 的运行结果，再到 PR 中查看摘要和行内评论。

### 常用参数 {#action-inputs}

按需将下列参数加到 `alibaba/open-code-review@main` 已有的 `with:` 中。保留模型设置、`base_ref` 和 `head_sha`，确保评论触发的复审使用正确的提交。

```yaml
language: English
effort: medium
review_concurrency: '4'
stream_progress: 'true'
```

| 参数 | 用法 |
|---|---|
| `ocr_version` | 固定 CLI 版本，不改变 Action 引用。默认 `latest`，须使用 ≥ 1.9.6 的稳定版。 |
| `effort` | 审查轮数档位： `low` / `medium` / `high` · CLI ≥ 1.10.0 |
| `max_tokens_budget` | 输入与输出的 Token 总量软上限。`0` 表示不限；预算耗尽时检查覆盖范围。 |
| `stream_progress` | 在任务日志中显示实时进度。 `true` → CLI ≥ 1.9.8 |
| `background` | [本次审查的背景信息](../../reviewing-requirements/) |
| `rule` | [规则文件路径](../../review-rules/) |
| `llm_protocol` | `anthropic` / `openai` / `openai-responses` （优先于 `llm_use_anthropic`） |
| `llm_reasoning_effort` | `minimal` / `low` / `medium` / `high` / `max` · 仅适用于 OpenAI 兼容协议。`llm_extra_body` 中的 `reasoning_effort` 优先。 |
| `github_token` | 默认通过 `GITHUB_TOKEN` 发布评论。自定义评论身份见 [GitHub App 示例](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/README.md#customize-the-review-comment-author-with-github-app)。 |

[action.yml](https://github.com/alibaba/open-code-review/blob/main/action.yml) · [JSON / SARIF](../../cli-reference/#output) · [更多示例](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/README.md)

### 故障排查 {#github-troubleshooting}

- **没有触发？** 在 **Settings → Actions → Policies** 检查[工作流策略](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution#creating-a-workflow-execution-policy)。公开仓库需为此工作流明确允许 `pull_request_target`，评论触发还需允许 `issue_comment`。
- **结果不完整？** 下载运行产物，查看 `ocr-stderr.log` 和 `ocr-result.json` 中的 `manifest.coverage`。仅因预算耗尽而部分完成时，任务仍可能成功退出。

## GitLab CI {#gitlab-ci}

### 安装两个文件 {#gitlab-setup}

将两个文件放到仓库根目录：[`.gitlab-ci.yml`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/.gitlab-ci.yml) 在合并请求中运行 OCR，[`post_review.py`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/post_review.py) 负责发布摘要和行内讨论。

已有流水线时，将模板另存为 `ci/ocr-review.yml`，在现有配置中引入，并在 `stages` 中加入 `review`。脚本仍放在仓库根目录；若移动脚本，请同步修改任务中的调用路径。

```yaml
include:
  - local: 'ci/ocr-review.yml'
```

### 配置 CI/CD 变量 {#gitlab-variables}

**Settings → CI/CD → Variables**

设置 `OCR_LLM_URL`、`OCR_LLM_AUTH_TOKEN` 和 `OCR_LLM_MODEL`，并将令牌设为掩码变量。模板默认使用 OpenAI Chat Completions，通过 `llm.extra_body` 关闭思考模式。运行前按供应商要求确认 `llm.use_anthropic` 和 `llm.extra_body`。

建议用具备 `api` 权限的 `GITLAB_API_TOKEN` 发布评论。未设置时，脚本会尝试 `CI_JOB_TOKEN`，但它可能没有评论权限。只向可信任务提供凭据。

| 可选变量 | 用途 |
|---|---|
| `OCR_VERSION` | 固定 CLI 版本 · 默认值: `latest` |
| `OCR_LANGUAGE` | 审查语言 |
| `OCR_BACKGROUND` | `--background` |
| `OCR_RULE` | `--rule` |
| `OCR_REVIEW_CONCURRENCY` | `--concurrency` |

### 验证与排错 {#gitlab-results}

创建合并请求后，查看 `code-review` 任务。即使审查失败，任务也会尝试发布已有结果。下载任务产物，检查 `.ocr/ocr-result.json` 和 `.ocr/ocr-stderr.log`。

- `Cannot find merge-base` → 保留 `GIT_DEPTH: 0`，确保 Git 有足够历史查找共同祖先。
- `403` → 确认发布账号的项目权限、令牌范围和所属 GitLab 实例。

[GitLab 示例与高级设置](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/README.md)

## 其他平台 {#other-platforms}

[Bitbucket Pipelines](https://github.com/alibaba/open-code-review/blob/main/examples/bitbucket_pipelines/README.md) · [CodeUp](https://github.com/alibaba/open-code-review/blob/main/examples/codeup_ci/README.md) · [GitFlic](https://github.com/alibaba/open-code-review/blob/main/examples/gitflic_ci/README.md) · [Gerrit](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/README.md) · [Azure Pipelines](https://github.com/alibaba/open-code-review/blob/main/examples/azure_pipelines/README.md)

[CLI 参考](../../cli-reference/) · [模型配置](../../configuration/) · [高级配置](../../advanced-configuration/)
