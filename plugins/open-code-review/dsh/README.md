# DeepSeek Harness plugin

Run Open Code Review in the current DeepSeek Harness (DSH) session.

- `ocr_review` and `/ocr-review` run the local OCR CLI with its configured model.
- `ocr_health` — a model-callable tool that reports whether the `ocr` CLI is
  installed and runnable, and which version it reports.
- `/ocr-health` — the same check as a slash command.

The health check runs `ocr --version`. It does not contact a model, test the model
configuration or run a review. You can install the bundle before installing OCR.

## Prerequisites

- DSH `0.2.2-rc.5` or `0.3.0-rc.4` with a supported Node.js version
  (tested with `24.22.3`).
- Git and pnpm (tested with `10.32.1`) for `dsh plugin`.

## Install

Install the bundle directly from this repository. Replace `demo` with the name
of the profile you use. Keep the quotes around the Git URL: `&path:` selects
the plugin directory, not the OCR CLI at the repository root.

```bash
dsh plugin --profile demo add 'git+https://github.com/alibaba/open-code-review.git#main&path:/plugins/open-code-review/dsh'
```

To pin a revision, replace `main` with the full commit SHA. DSH loads the
JavaScript source directly, without a separate npm release or a build step.

If pnpm reports `Ignored build scripts` for `@alibaba-group/dsh-open-code-review`,
you do not need to run `pnpm approve-builds`. The CLI at the repository root
has a `postinstall` script, but this bundle has no install scripts.

Alternatively, link the plugin directory from the root of a local checkout.
Keep the checkout in place while the plugin is linked:

```bash
dsh plugin --profile demo add ./plugins/open-code-review/dsh
```

After either installation, restart DSH with the same profile and run
`/ocr-health`. If OCR is missing, install the **CLI** on the host running DSH
and make sure it is on that host's `PATH`:

```bash
npm install -g @alibaba-group/open-code-review
ocr --version
```

Remove the bundle with:

```bash
dsh plugin --profile demo remove @alibaba-group/dsh-open-code-review
```

## Use

Ask the model to check the OCR installation, or run `/ocr-health` without
arguments. The tool returns `status`, the resolved `executable` path, `version`
and a human-readable `detail`. Unavailable paths and versions are empty strings.
The command displays `detail` and succeeds only for `ok`.

| Status | Meaning |
|---|---|
| `ok` | The CLI exited successfully and reported an Open Code Review version. |
| `unavailable` | DSH found no executable `ocr` on `PATH`. |
| `error` | Directory or executable lookup failed, the command failed or timed out, or its output was not recognizable as Open Code Review. |

## Review changes

Run `/ocr-review --preview` to list files without calling a model. Run
`/ocr-review` to review the workspace, or select a commit or range:

```text
/ocr-review --commit HEAD
/ocr-review --from main --background "Check retry behavior"
/ocr-review --analysis --background-file docs/requirements.md
/ocr-review --from main --to HEAD --exclude *.gen.go
```

With `--from` alone, OCR compares the base with HEAD. Use either inline
background text or a file relative to the repository root. Quote values
containing spaces. Analysis is opt-in and cannot be combined with preview.

The `ocr_review` tool accepts `commit`, `from`, `to`, `exclude`, `background`,
`backgroundFile`, `preview` and `analysis`. Both use the session directory and OCR's
own configuration. DSH's subprocess environment may omit shell credentials.
Configure OCR on the host before running a full review.

The command displays the tool's `detail` summary. Review results include
`status`, `reviewStatus`, `findings`, `warnings` and, when available, `sessionId`,
`terminalState` and `coverage`. A nonzero exit sets `status` to `failed` while
retaining the report. Analysis has separate `analysisStatus` and `analysis`
fields. When the model reports a partial investigation, the summary flags it
as incomplete and `analysisDeclaredCompletion` is `partial`, even if execution
completed. Preview returns `status: preview` and the CLI's `preview` object.
A partial review may still contain findings. Runs time out after 30 minutes
and reports larger than 8 MiB are rejected.

## Development

Only contributors need the development dependencies. From this directory:

```bash
npm ci
npm run check
```

TypeScript checks the JSDoc types without emitting files. DSH supplies the
runtime peers, so they are optional for pnpm but installed for development.
CI runs the type checks and unit tests against the `0.2.2-rc.5` SDK, then
installs the Git subdirectory in a fresh `0.3.0-rc.4` profile. It checks the
missing-CLI hint and exercises both entries with a test executable in two
session directories. No model or API key is required.
