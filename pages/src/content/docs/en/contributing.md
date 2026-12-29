---
title: Contributing
---

Pick a small change, run it locally and open a pull request against `main`. See [CONTRIBUTING.md](https://github.com/alibaba/open-code-review/blob/main/CONTRIBUTING.md) for the full project rules.

## Ways to contribute {#ways-to-contribute}

| Task | Start here |
|---|---|
| Report a bug with steps to reproduce | [Issues](https://github.com/alibaba/open-code-review/issues/new/choose) |
| Discuss a feature before building it | [Discussions](https://github.com/alibaba/open-code-review/discussions/categories/ideas) |
| Find a first task | [good first issue](https://github.com/alibaba/open-code-review/labels/good%20first%20issue) |
| Trace a review | [Architecture](../architecture/) · [Built-in Tools](../tools/) |
| Add a built-in rule pattern | [system_rules.json](https://github.com/alibaba/open-code-review/blob/main/internal/config/rules/system_rules.json) · [rule_docs](https://github.com/alibaba/open-code-review/tree/main/internal/config/rules/rule_docs) |
| Implement a built-in tool | [tools.json](https://github.com/alibaba/open-code-review/blob/main/internal/config/toolsconfig/tools.json) · [Go](https://github.com/alibaba/open-code-review/tree/main/internal/tool) · [Task templates](https://github.com/alibaba/open-code-review/tree/main/internal/config/template) |

## Local development {#local-development}

Install [Go 1.26.10+](https://go.dev/dl/), Git and Make. [Fork the repository](https://github.com/alibaba/open-code-review/fork), then replace `YOUR_USERNAME` with your GitHub username.

```bash
git clone https://github.com/YOUR_USERNAME/open-code-review.git
cd open-code-review
git remote add upstream https://github.com/alibaba/open-code-review.git
git switch -c docs/clarify-setup
make build
./dist/opencodereview review --commit HEAD --preview
```

The preview shows which files from the latest commit would be reviewed, without calling a model. On Windows run `dist\opencodereview.exe` instead.

| Command | Purpose |
|---|---|
| `make build` | Build the CLI in `dist/` |
| `make check` | Format and run static checks |
| `make test` | Run Go tests with the race detector |
| `make coverage` | Check the 90% coverage threshold |

For the website, work in `pages/` and run `npm install` then `npm run dev`. The VS Code and IntelliJ IDEA plugins live in `extensions/`.

## Writing documentation {#writing-guides}

- Start with the reader's task, a runnable example and the expected result.
- Document how OCR works today. Put breaking changes and migration steps in release notes. Mention them in the guide only when they affect current usage or data safety.
- Update all translations under `pages/src/content/docs/` and check incoming links. Run `npm test` in `pages/` to catch broken links.

## AI-assisted development {#ai-assisted-development}

- **Disclose AI use in the initial issue or PR**, including the tools and models used. Never credit AI in commits.
- Understand every line. Review all generated code and text yourself before requesting review; avoid repeated AI fix cycles.
- Answer maintainers from your own understanding. AI may only translate or polish your replies.

If you cannot meet these requirements, close your issue or PR.

## Submitting a PR {#pull-request}

1. Discuss large changes in an issue first. Keep each PR focused, with tests and docs for behavior changes.
2. Keep LF line endings. Run `make license-add` for new sources (SPDX), then `make check`, `make test` and `make build`.
3. Use short Conventional Commits for commits and the PR title, e.g. `docs(cli): clarify setup`. Never include CI skip directives.
4. Push to your fork, fill in the PR template and check CI. On your first PR, follow the bot's link to sign the Alibaba Open Source CLA.
