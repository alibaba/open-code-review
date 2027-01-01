# OpenCodeReview - Azure Pipelines

This example reviews pull requests in [Azure Repos](https://azure.microsoft.com/en-us/products/devops/repos) with OpenCodeReview (OCR) and posts the findings back as inline comments and a summary.

## How It Works

```
PR Created/Updated → Azure Pipeline Triggered → OCR Reviews Diff → Comments Posted on PR
```

1. A Build validation policy starts the pipeline when a pull request is opened or updated.
2. The pipeline installs OCR via npm and runs `ocr review --from origin/<target> --to <source commit> --format json --audience agent`. The raw result is kept as the artifact `ocr-result` of the run.
3. [`post_review.py`](post_review.py), a Python script without dependencies, reads the result and posts it through the [pull request threads API](https://learn.microsoft.com/en-us/rest/api/azure/devops/git/pull-request-threads):
   - **An active thread** for each finding that has a line number. When several findings overlap by at least half, only the most severe one is posted. Suggested code can be applied from the pull request page.
   - **One closed summary thread** with the review status, the reviewed commit, the files whose review failed, the warnings, and the findings that could not be placed on a line, such as those about deleted code.

## Setup

### 1. Copy the pipeline and script files

Copy [`ocr-review.yml`](ocr-review.yml) and `post_review.py` into `.azure-pipelines/`, and commit them to the branch that your pull requests target:

```bash
mkdir -p /path/to/your/repo/.azure-pipelines
cp ocr-review.yml post_review.py /path/to/your/repo/.azure-pipelines/
```

If you place the script elsewhere, adjust its path in the last step of `ocr-review.yml`.

### 2. Create the pipeline

Under **Pipelines → New pipeline**, select **Azure Repos Git**, your repository, **Existing Azure Pipelines YAML file**, and `/.azure-pipelines/ocr-review.yml`. Then select **Run** to save the pipeline. This first run has no pull request to review, so its job is skipped, which is expected.

### 3. Configure the pipeline variables

Open the pipeline, select **Edit → Variables**, add these, and select **Save**:

| Variable | Required | Description |
|---|---|---|
| `OCR_LLM_URL` | Yes | LLM API endpoint with its full path, for example `https://api.openai.com/v1/chat/completions` |
| `OCR_LLM_TOKEN` | Yes | LLM API key. Select **Keep this value secret** |
| `OCR_LLM_MODEL` | Yes | Model name. OCR has no built-in default and fails when this is unset |
| `OCR_USE_ANTHROPIC` | For OpenAI-compatible endpoints | Set to `false`. For Anthropic endpoints, leave it unset; the default is `true` |
| `OCR_LANGUAGE` | No | Language of the findings, for example `Chinese` |
| `OCR_LLM_EXTRA_BODY` | No | JSON object to add to every LLM request, for example `{"thinking": {"type": "disabled"}}` to turn off thinking |

Azure Pipelines passes every variable that is not secret to the scripts, so the other environment variables that `ocr` reads, such as `OCR_LLM_TIMEOUT`, work the same way.

### 4. Allow the pipeline to comment

The script posts with the access token of the job, so it needs no personal access token. Under **Project settings → Repositories → your repository → Security**, set **Contribute to pull requests** to **Allow** for the build service account. Its name is `<project> Build Service (<organization>)`, or `Project Collection Build Service (<organization>)` if the [job authorization scope](https://learn.microsoft.com/en-us/azure/devops/pipelines/process/access-tokens#job-authorization-scope) is not limited to the project.

### 5. Add the Build validation policy

Under **Project settings → Repositories → your repository → Policies**, select the target branch and add this pipeline under **Build Validation**. Choose **Optional** unless a failed review should block the merge. With **Optional**, completing the pull request cancels a review that is still running. For the build expiration, avoid **Immediately when `<branch>` is updated**: it reviews every open pull request again each time the target branch changes.

## Customization

- **Review options**: add flags such as `--rule`, `--background`, or `--concurrency` to the `ocr review` command in `ocr-review.yml`.
- **OCR version**: the pipeline installs the latest release. To pin one, name it in the install step, for example `@alibaba-group/open-code-review@1.15.3`.
- **Self-hosted agents**: set `pool` to the name of your agent pool. The agents need Linux or macOS, Git 2.41 or later, Node.js, and Python 3.7 or later.

## Notes & Limitations

- **Re-reviews**: later reviews update the same summary. When a review posts new inline comments, it replaces the summary instead, so that the summary stays above them on the **Overview** tab. A summary that someone has replied to is kept, and the new one is posted above it. Rerunning the build of an older push posts nothing once a newer push has been reviewed.
- **Repeated findings**: a finding that overlaps one of the script's earlier comments by at least half is left out until the commented lines change, whatever the status of that comment. It can be posted again after that comment is deleted or its file is renamed, or when a later review puts the same problem on a wider or narrower range of lines. The summary counts the findings that were left out, and the artifact holds their text.
- **Incomplete reviews**: the findings are still posted, and the summary names the files whose review failed. A review that ends without a result, or exceeds the 30 minutes set by `timeoutInMinutes`, posts nothing. The build shows why.
- **Comment resolution**: the script never resolves a finding, so if the branch requires all comments to be resolved, someone has to do it before the merge. The summary does not block it.
- **Drafts and merge conflicts**: a pull request is not reviewed automatically until it is published and its merge conflicts are resolved.
- **Forks**: pull requests from forks are reviewed in the same way.
- **Trust**: a pull request, including one from a fork, can change the pipeline files that review it, so anyone who can open one can read the LLM key, and comment and vote as the build service account. **Strict Vote Mode** in the repository settings limits votes to accounts with the **Contribute** permission.
- **Azure DevOps Server**: this example has not been tested on it.

## Testing

From the root of your repository, test the posting step without touching a pull request. This needs a configured `ocr`, but no Azure DevOps token:

```bash
ocr review --from origin/main --to HEAD --format json > result.json
python3 .azure-pipelines/post_review.py result.json --dry-run
```

`--dry-run` prints the requests instead of sending them.

The unit tests in [`post_review_test.py`](post_review_test.py) use the standard-library `unittest` and need no network. To run them in this repository:

```bash
cd examples/azure_pipelines
python3 post_review_test.py
```
