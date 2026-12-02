# DeepSeek Harness plugin

This bundle exposes [Open Code Review](https://open-codereview.ai) (`ocr`) inside
[DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness) (DSH).

The first release covers installation and diagnostics only:

- `ocr_health` — a model-callable tool that reports whether the `ocr` CLI is
  installed and runnable, and which version it reports.
- `/ocr-health` — the same check as a slash command.

Review tools (`ocr_review`) and their commands follow in a separate change. A
missing `ocr` installation is reported as a diagnosis, so DSH keeps working and
the model learns what to install or configure.

## Prerequisites

- DSH 0.2.2-rc.5 or later within the 0.2 line.
- Node.js 24.9 or later.
- The `ocr` CLI on the `PATH` of the machine that runs DSH:

  ```bash
  npm install -g @alibaba-group/open-code-review
  ocr --version
  ```

A review additionally needs a configured OCR model (`ocr config provider`,
`ocr config model`). The health check does not contact a model, so it also
passes before that configuration exists.

## Install

Install into an interactive DSH profile:

```bash
dsh plugin --profile <profile> add @alibaba-group/dsh-open-code-review
```

Until the package is published, install a local checkout or a packed tarball:

```bash
dsh plugin --profile <profile> add /path/to/plugins/open-code-review/dsh
dsh plugin --profile <profile> add ./alibaba-group-dsh-open-code-review-0.1.0.tgz
```

Restart DSH with the same profile. The tool appears in the plugin's tool list
and `/ocr-health` in the slash-command menu.

Remove it with:

```bash
dsh plugin --profile <profile> remove @alibaba-group/dsh-open-code-review
```

## Use

Ask the model to check the OCR installation, or run `/ocr-health` directly. Both
report one of three outcomes:

| Status | Meaning |
|---|---|
| `ok` | The CLI ran; `version` carries what it reported. |
| `unavailable` | The CLI was not found on the `PATH`; the detail names the install command. |
| `error` | The CLI was found but could not run, timed out, or exited non-zero; the detail carries the diagnostic tail. |

`/ocr-health` takes no arguments.

## Configuration

This release reads no configuration: it resolves `ocr` from the `PATH` of the
DSH host and checks that the session's working directory exists.

## Development

```bash
npm ci
npm run typecheck
npm test        # builds, then runs the node:test suites
npm pack        # produces the installable tarball
```

Tests that touch `ocr` use a fake subprocess provider; no real CLI or model
call is needed. Installing the packed tarball into a profile is verified
manually because it requires a running DSH.
