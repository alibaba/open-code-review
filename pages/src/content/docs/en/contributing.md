---
title: Contributing
sidebar:
  order: 13
---

OCR is open source under the Apache-2.0 license. Bug reports, doc fixes,
and code contributions are all welcome. This page is a quick reference;
the canonical version lives in
[`CONTRIBUTING.md`](https://github.com/alibaba/open-code-review/blob/main/CONTRIBUTING.md).

## Ways to contribute {#ways-to-contribute}

You don't have to write Go to be useful:

- **Bug reports** — open a [GitHub issue](https://github.com/alibaba/open-code-review/issues/new/choose)
  with reproduction steps.
- **Feature requests** — start a thread in
  [Discussions](https://github.com/alibaba/open-code-review/discussions/categories/ideas)
  or open a feature-request issue.
- **Docs** — typo fixes, missing examples, broken links — these PRs
  often merge fastest.
- **Reviewing other PRs** — comments from non-maintainers help reduce
  reviewer load.
- **Code** — bug fixes, performance work, new features.

## Local development setup {#local-development-setup}

### Prerequisites {#prerequisites}

- [Go ≥ 1.26.10](https://go.dev/dl/)
- [Git](https://git-scm.com/)
- [Make](https://www.gnu.org/software/make/)

### Getting the source {#getting-the-source}

```bash
# Fork on GitHub, then:
git clone https://github.com/<your-username>/open-code-review.git
cd open-code-review
git remote add upstream https://github.com/alibaba/open-code-review.git

make build       # writes dist/opencodereview (dist/opencodereview.exe on Windows)
make test        # LC_ALL=C go test -v -race -count=1 ./...
```

> The `upstream` remote is read-only. Push to `origin` (your fork) and
> open PRs from there.

### Running your local build {#running-your-local-build}

```bash
./dist/opencodereview review --preview        # macOS / Linux
.\dist\opencodereview.exe review --preview   # Windows (PowerShell / cmd)
```

For convenience, drop a symlink at `~/bin/ocr-dev` pointing at
`dist/opencodereview` so you can invoke `ocr-dev` from any repo.

### Make targets {#make-targets}

| Target | What it does |
|---|---|
| `make build` | Build for current platform → `dist/opencodereview` (`dist/opencodereview.exe` on Windows). |
| `make build-darwin-amd64` | Cross-compile for macOS Intel. |
| `make build-darwin-arm64` | Cross-compile for macOS Apple Silicon. |
| `make build-linux-amd64` | Cross-compile for Linux x86_64. |
| `make build-linux-arm64` | Cross-compile for Linux ARM64. |
| `make build-windows-amd64` | Cross-compile for Windows x86_64. |
| `make build-windows-arm64` | Cross-compile for Windows ARM64. |
| `make build-all` | All six cross-compiled binaries (linux/darwin/windows × amd64/arm64). |
| `make sha256sum` | Generate `sha256sum.txt` for build artifacts. |
| `make dist` | `clean → build-all → sha256sum`. What CI runs. |
| `make test` | Run tests with race detector. |
| `make clean` | Remove `dist/`. |

## Branching and commit conventions {#branching-and-commit-conventions}

### Branch prefixes {#branch-prefixes}

| Prefix | Purpose |
|---|---|
| `feat/` | New feature |
| `fix/` | Bug fix |
| `docs/` | Documentation only |
| `refactor/` | Refactor with no behaviour change |
| `test/` | Test-only changes |
| `chore/` | Build / CI / tooling |

```bash
git checkout main
git pull upstream main
git checkout -b feat/anthropic-streaming
```

### Commit messages {#commit-messages}

[Conventional Commits](https://www.conventionalcommits.org/) format:

```
<type>(<scope>): <short summary>

[optional body explaining the why]
```

Examples:

```
feat(viewer): add session search
fix(llm): handle timeout errors in Anthropic API calls
docs(readme): clarify endpoint resolution priority
refactor(viewer): extract task-card rendering into helper
```

The same format is used for **PR titles** so they show up cleanly in the
generated changelog.

`PR Commit Policy` checks the PR title and every commit's full message, including
the body, case-insensitively. Do not include `[skip ci]`, `[ci skip]`, `[no ci]`,
`[skip actions]`, `[actions skip]`, or a `skip-checks: true` / `skip-checks:true` line.

To fix failures, edit the PR title or rewrite affected commit messages on your
contribution branch. Adding a clean commit does not remove earlier violations.
PR descriptions may discuss these instructions and are not checked.

## Project layout {#project-layout}

```
open-code-review/
├── acp/                       # Independent ACP (Agent Client Protocol) adapter for the CLI
├── cmd/opencodereview/        # CLI entry point — flag parsing, dispatch
├── docs/                      # Localized README and contributing guides
├── imgs/                      # README images and logos
├── internal/
│   ├── agent/                 # Review agent logic, sub-agent dispatch
│   ├── chatgptauth/           # ChatGPT OAuth and credential management
│   ├── config/                # Template, rules, allowlist, embedded JSON
│   ├── delegate/              # Review specification generation without LLM calls
│   ├── diff/                  # Git diff parsing
│   ├── gitcmd/                # Git subprocess runner
│   ├── llm/                   # LLM clients and endpoint resolution
│   ├── llmloop/               # LLM tool-use loop shared by review and scan
│   ├── mcp/                   # MCP clients and tool adapters
│   ├── model/                 # Data structs (LlmComment, Diff, …)
│   ├── pathutil/              # Path utilities
│   ├── release/               # Release artifact naming consistency checks
│   ├── scan/                  # Full-file code review
│   ├── session/               # JSONL session writer
│   ├── stdout/                # Quiet-able stdout writer
│   ├── suggestdiff/           # Suggestion diff rendering
│   ├── telemetry/             # OpenTelemetry config + helpers
│   ├── tool/                  # Tool registry + provider impls
│   └── viewer/                # Embedded HTTP UI for browsing review sessions
├── pages/                     # Website landing page and docs (separate React app)
├── plugins/                   # Coding agent integrations (Claude Code, Codex, OpenCode, …)
├── extensions/                # VS Code and IntelliJ IDEA extensions, shared frontend
├── examples/                  # CI recipes (GitHub Actions, GitLab CI)
├── skills/                    # Review and delegation skill definitions
├── scripts/                   # Install, publish, and repository check scripts
├── npm/                       # Per-platform optional dependency packages
└── bin/                       # NPM wrapper (Node)
```

Most contributions touch `internal/agent/`, `internal/tool/`, or
`internal/llm/`. The CLI surface in `cmd/opencodereview/` is
intentionally thin — flag parsing and command dispatch.

## AI-Assisted Development {#ai-assisted-development}

Using AI to help with your development is perfectly welcome, and we are glad if it makes contributing easier. What we cannot accept is code that a model produced going straight into a commit unread, with none of its redundancy or mistakes cleaned up. Submissions like that slow down the review conversation and make a pull request harder to move forward.

If AI played a part in how you worked, please follow the rules below.

### Rules: {#rules}

1. **You must disclose in your initial issue or pull request that you used AI/LLM, as well as the tools/models you used.**
2. You should understand every line of code written by AI and know what the AI did.
3. When a reviewer asks about the reason for a change, you must be able to explain it yourself, regardless of whether you or the AI wrote it. The substance of your answers to maintainer questions and review comments must come from your own understanding — you may use AI/LLM only to translate or polish wording, not to generate the answer for you.
4. Your PR should not contain repeated cycles like `AI generated -> fixed -> fixed -> fixed`. This may indicate that you did not review the AI-generated code, but instead let the AI fix issues as they arise, over and over.
5. You must review all code, text, and other content generated by AI/LLM yourself before proactively requesting a review from any member.
6. You must not attribute commits to AI/LLM, including through "Assisted-by", "Co-developed-by", or similar trailers.
7. Do not write overly long commit messages. Important information should go in the PR description rather than in collapsed commit messages.
8. If you are unwilling or unable to do all of the above, please close your issue or pull request.

Thanks!

## License headers {#license-headers}

Every source file (`.go`, `.js`, `.mjs`, `.ts`, `.tsx`, `.kt`, `.kts`, `.sh`, `.py`, `.css`) must include an SPDX license header. After creating new files, run:

```bash
make license-add
```

This automatically adds the required header. CI will reject PRs with missing headers.

## Code quality checks {#code-quality-checks}

Before opening a PR:

```bash
make check      # format, lint, and verify license headers
make test       # race-enabled, runs in CI on every push
make build      # smoke test the binary builds
```

CI runs the same set on every push; nothing surprising.

## Adding new tools {#adding-new-tools}

This section covers source-level changes to the built-in agent, not runtime
configuration. Validate core tool changes with tests and benchmarks. For
external business context, use [MCP servers](../mcp/) instead.

A tool has two parts:

1. **JSON definition** in
   [`internal/config/toolsconfig/tools.json`](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json):
   the name, description, and JSON-schema parameters the LLM sees.
2. **Go provider** registered in `internal/tool/definitions.go` with
   the actual implementation.

Both have to be present for a new tool name to work. See [Tools](../tools/)
for the existing six and treat them as templates.

Select the tool in each applicable template's `MAIN_TASK.tools` array. Review
and scan own separate lists; keep their order stable because it affects the
model request. To describe a tool during review planning without enabling
calls, add it to `PLAN_TASK.tool_references` instead. Tool definitions must
not contain task membership flags, and a definition's name must match its
catalog entry name.

These lists select definitions for model requests, not an execution sandbox.
MCP discovery and review-specific completion/filter protocols remain owned by
their existing task adapters. Other helper tasks do not consume these catalog
bindings; unsupported `tools` or `tool_references` fields are rejected rather
than silently ignored.

## Adding new rule patterns {#adding-new-rule-patterns}

Edit `internal/config/rules/system_rules.json` to map a new glob to a
rule doc, and add the corresponding markdown under
`internal/config/rules/rule_docs/`. Rule docs are single-file per
pattern (English). The `language` config only appends a directive to the
system prompt instructing the model to respond in that language; it does
not switch rule-doc files.

## PR process {#pr-process}

1. **Open an issue first for big changes.** Aligning on the approach
   beats discovering misalignment in code review.
2. **One logical change per PR.** If you have two unrelated fixes,
   submit two PRs.
3. **Update tests.** Behaviour changes need test coverage — `make test`
   has to pass.
4. **Update docs.** If the change affects flags, config keys, or the
   review pipeline, update both this docs site (in [`docs/`](https://github.com/alibaba/open-code-review))
   and any relevant inline help.
5. **Fill in the PR template.** A maintainer will review, usually
   within a few business days.

## Tips for Faster PR Reviews {#tips-for-faster-pr-reviews}

Want your PR to be reviewed and merged quickly? These practices help:

- **Sign the CLA early** — Many first-time contributors get blocked because they miss the CLA bot comment. Sign the Contributor License Agreement as soon as the bot prompts you — your PR cannot be merged without it.
- **Ensure all CI checks pass** — PRs with failing checks will not be reviewed. Run `make test` and `make build` locally before pushing to catch issues early.
- **Keep changes focused and small** — A PR that does one thing well is far easier to review than one that mixes unrelated changes. Smaller PRs get reviewed faster and are less likely to require multiple rounds of revision.
- **Write a clear, accurate description** — Explain *what* changed and *why*. The description must reflect the actual diff — reviewers lose trust when the two don't match. If the scope shifted during development, update the description before requesting review.
- **Include tests for behavior changes** — New features or bug fixes without tests raise questions. Tests demonstrate correctness and help reviewers understand the intended behavior.
- **Follow existing code patterns** — Match the style, naming conventions, and architecture of the surrounding code. Consistency reduces cognitive load for reviewers and avoids style-only review comments.
- **Respond to feedback promptly** — When a reviewer requests changes, address them quickly to keep the review cycle short. If you disagree, explain your reasoning rather than ignoring the comment.

## Contributor License Agreement (CLA) {#contributor-license-agreement-cla}

The project requires the Alibaba Open Source CLA. The first time you
open a PR, a bot will post a link — sign electronically (takes a
minute). Subsequent PRs don't require re-signing.

## First contribution? {#first-contribution}

Look for issues labeled
[`good first issue`](https://github.com/alibaba/open-code-review/labels/good%20first%20issue)
or [`help wanted`](https://github.com/alibaba/open-code-review/labels/help%20wanted).
Most are small, self-contained, and have enough context in the issue
description to get started.

## See Also {#see-also}

- [Architecture](../architecture/) — the mental model you'll need
  before touching `internal/agent/`.
- [Tools](../tools/) — what the existing tools look like.
- Full contributing guide:
  [CONTRIBUTING.md](https://github.com/alibaba/open-code-review/blob/main/CONTRIBUTING.md)
