---
title: CI/CD
---

プルリクエスト（PR）やマージリクエスト（MR）の差分を OCR でレビューし、該当行に指摘を投稿します。利用する環境を選んでください。

[GitHub Actions](#github-actions) · [GitLab CI](#gitlab-ci) · [その他の環境](#other-platforms)

## GitHub Actions {#github-actions}

### ワークフローの導入 {#github-setup}

既定ブランチの `.github/workflows/ocr-review.yml` に [ocr-review.yml](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/ocr-review.yml) を保存します。差分の読み取りとコメント投稿に必要な `contents: read` と `pull-requests: write` は残してください。

`pull_request_target` の `opened`、`synchronize`、`reopened` で実行されます。メンバー、所有者、コラボレーターは `/open-code-review` または `@open-code-review` で始まる PR コメントで再実行できます。

> フォークからの PR でも `pull_request_target` はシークレットにアクセスできます。信頼できるベースのチェックアウトとコメント投稿者の確認を維持し、このジョブで信頼できない PR のコードを実行しないでください。

### モデルの設定 {#required-secrets}

**Settings → Secrets and variables → Actions**

| 設定先 | 名前 | 値 |
|---|---|---|
| Secrets | `OCR_LLM_URL` | モデルの API エンドポイント |
| Secrets | `OCR_LLM_AUTH_TOKEN` | API トークン |
| Variables | `OCR_LLM_MODEL` | モデル ID |
| Variables | `OCR_LLM_USE_ANTHROPIC` | `true`: Anthropic Messages · `false`: OpenAI Chat Completions |

小さなコード変更を含む PR を作成します。Actions で **OpenCodeReview PR Review** の実行結果を確認し、PR で概要と行コメントを確認します。

### アクションの入力 {#action-inputs}

`alibaba/open-code-review@main` の既存の `with:` に必要な入力を追加します。コメントからの再実行で正しいコミットを使うため、モデル設定、`base_ref`、`head_sha` を残します。

```yaml
language: English
effort: medium
review_concurrency: '4'
stream_progress: 'true'
```

| 入力 | 使い方 |
|---|---|
| `ocr_version` | CLI のバージョン。アクションの参照先とは別です。既定は `latest`、安定版 1.9.6 以上。 |
| `effort` | レビュー回数の設定： `low` / `medium` / `high` · CLI ≥ 1.10.0 |
| `max_tokens_budget` | 入出力トークン合計の目安。`0` は無制限。予算に達したら対象範囲を確認します。 |
| `stream_progress` | ジョブログに進捗を表示。 `true` → CLI ≥ 1.9.8 |
| `background` | [今回のレビューの背景情報](../../reviewing-requirements/) |
| `rule` | [ルールファイルのパス](../../review-rules/) |
| `llm_protocol` | `anthropic` / `openai` / `openai-responses` （`llm_use_anthropic` より優先） |
| `llm_reasoning_effort` | `minimal` / `low` / `medium` / `high` / `max` · OpenAI 互換プロトコルのみ。`llm_extra_body` の `reasoning_effort` が優先。 |
| `github_token` | 投稿には既定で `GITHUB_TOKEN` を使用。[GitHub App の例](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/README.md#customize-the-review-comment-author-with-github-app)を参照。 |

[action.yml](https://github.com/alibaba/open-code-review/blob/main/action.yml) · [JSON / SARIF](../../cli-reference/#output) · [その他の例](https://github.com/alibaba/open-code-review/blob/main/examples/github_actions/README.md)

### トラブルシューティング {#github-troubleshooting}

- **実行されない場合** **Settings → Actions → Policies** の[ワークフローポリシー](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution#creating-a-workflow-execution-policy)を確認します。公開リポジトリではこのワークフローに `pull_request_target` を明示的に許可し、コメントからの再実行には `issue_comment` も許可します。
- **レビューが不完全な場合** 成果物の `ocr-stderr.log` と `ocr-result.json` の `manifest.coverage` を確認します。予算の上限で一部しかレビューできなくても正常終了することがあります。

## GitLab CI {#gitlab-ci}

### 2 つのファイルを配置 {#gitlab-setup}

両方のファイルをリポジトリのルートに置きます。[`.gitlab-ci.yml`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/.gitlab-ci.yml) が MR で OCR を実行し、[`post_review.py`](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/post_review.py) が概要と行コメントを投稿します。

既存のパイプラインがある場合はテンプレートを `ci/ocr-review.yml` として保存し、既存の設定から読み込みます。`stages` に `review` を追加し、スクリプトはルートに置くかジョブのパスを変更します。

```yaml
include:
  - local: 'ci/ocr-review.yml'
```

### CI/CD 変数 {#gitlab-variables}

**Settings → CI/CD → Variables**

`OCR_LLM_URL`、`OCR_LLM_AUTH_TOKEN`、`OCR_LLM_MODEL` を設定し、トークンはマスクします。テンプレートは OpenAI Chat Completions を使用し、`llm.extra_body` で思考モードを無効にします。プロバイダーに合わせて `llm.use_anthropic` と `llm.extra_body` を確認してください。

投稿には `api` スコープを持つ `GITLAB_API_TOKEN` を推奨します。未設定時は `CI_JOB_TOKEN` を試しますが、投稿権限がない場合があります。認証情報は信頼できるジョブだけに渡してください。

| 任意の変数 | 用途 |
|---|---|
| `OCR_VERSION` | CLI のバージョンを固定 · 既定値: `latest` |
| `OCR_LANGUAGE` | レビュー言語 |
| `OCR_BACKGROUND` | `--background` |
| `OCR_RULE` | `--rule` |
| `OCR_REVIEW_CONCURRENCY` | `--concurrency` |

### 結果の確認 {#gitlab-results}

MR を作成し、`code-review` ジョブを確認します。レビューに失敗しても得られた結果の投稿を試みます。成果物をダウンロードして `.ocr/ocr-result.json` と `.ocr/ocr-stderr.log` を確認してください。

- `Cannot find merge-base` → 共通の祖先を取得できるように `GIT_DEPTH: 0` を維持します。
- `403` → 投稿アカウントのプロジェクト権限、トークンのスコープ、GitLab インスタンスを確認します。

[GitLab の例と詳細設定](https://github.com/alibaba/open-code-review/blob/main/examples/gitlab_ci/README.md)

## その他の環境 {#other-platforms}

[Bitbucket Pipelines](https://github.com/alibaba/open-code-review/blob/main/examples/bitbucket_pipelines/README.md) · [CodeUp](https://github.com/alibaba/open-code-review/blob/main/examples/codeup_ci/README.md) · [GitFlic](https://github.com/alibaba/open-code-review/blob/main/examples/gitflic_ci/README.md) · [Gerrit](https://github.com/alibaba/open-code-review/blob/main/examples/gerrit_ci/README.md) · [Azure Pipelines](https://github.com/alibaba/open-code-review/blob/main/examples/azure_pipelines/README.md)

[CLI リファレンス](../../cli-reference/) · [モデル設定](../../configuration/) · [詳細設定](../../advanced-configuration/)
