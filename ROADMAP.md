# Roadmap

This roadmap reflects [v1.14.4](https://github.com/alibaba/open-code-review/releases/tag/v1.14.4)
(November 2026). Planning windows are targets, not release dates.

Feedback is welcome via
[GitHub Discussions](https://github.com/alibaba/open-code-review/discussions)
or [Issues](https://github.com/alibaba/open-code-review/issues).

## Available Today

- **Diff review and full-file scans.** `ocr review` checks Git changes against
  path-specific rules; `ocr scan` reviews whole files without needing a diff.
  Use `ocr review --round-effort high` for three review rounds.
- **Behavior and impact analysis.** For a single commit or a branch range,
  add `--analysis` to get a report alongside the line-level findings. It
  explains what behavior changes, which workflows are affected, and what
  evidence supports those conclusions. On the development branch, `ocr review --analysis`
  also covers uncommitted workspace changes. The [native skill](skills/open-code-review/SKILL.md)
  requests analysis by default for fresh workspace, commit, and range reviews;
  the [CLI](pages/src/content/docs/en/cli-reference.md) still requires the flag.
- **Native and delegated review.** Native review uses OCR's configured model
  provider. In [delegation mode](pages/src/content/docs/en/integrations/delegate.md),
  OCR selects files and resolves rules; the host coding agent performs the
  review using its own model. No separate OCR provider credentials are needed.
- **Editor, agent and CI integrations.** The [VS Code extension](extensions/vscode/README.md)
  and [IntelliJ IDEA plugin](extensions/idea/README.md) show findings inline.
  The IDEA plugin can be built and installed from disk. [Agent plugins and skills](plugins/open-code-review/README.md)
  and [CI examples](pages/src/content/docs/en/integrations/ci.md) cover workflows outside the editor.
- **External tools via MCP.** `ocr review` acts as an [MCP client](pages/src/content/docs/en/mcp.md):
  it calls tools on configured servers. It does not expose OCR as an MCP server.
- **Review sessions.** Resume an interrupted review or scan, compare findings
  between review sessions, or replay a run in the [session viewer](pages/src/content/docs/en/viewer.md).

## Experimental: ACP Adapter

The [ACP v1 stdio adapter](acp/README.md) lets an ACP client run `/review` or
`/scan`, follow progress, and cancel a run. It is available as a local source
build only, not as part of the CLI release.

## Next Priorities

### Review knowledge base (H1 2027)

Explore how OCR can learn from a team's review experience, understand why
past reviews caught or missed issues, and refine its guidance over time.

### Review against business rules

Today's `--analysis` explains what a change does. Explore how OCR can also
judge whether that behavior is correct for the business, using requirements,
documented domain rules, and validated lessons from past reviews. For example,
a payment service might check each partial refund against the original charge
but still allow several refunds to exceed the amount paid. A useful finding
would cite the refund limit and show the sequence of operations that breaks it.
If the intended rule is unclear, the reviewer should ask rather than invent one.

## Under Discussion

- **OCR as an MCP server.** Should MCP clients be able to start a review
  directly, or do the CLI, skills and ACP adapter cover that need? Share use
  cases in [discussion #2047](https://github.com/alibaba/open-code-review/discussions/2047).
- **Configurable redaction rules.** The [privacy FAQ](pages/src/content/docs/en/faq.md#can-i-redact-secrets-before-theyre-sent-to-the-llm)
  tracks the idea of masking sensitive content before it reaches the model.
  Current file exclusions skip entire files rather than masking text within them.

## Not Planned

The following are explicitly out of scope for the foreseeable future:

- **Automated code fixing without human review** — OCR is a review tool,
  not an auto-fix tool. While it can suggest fixes, applying changes always
  requires human approval.
- **General-purpose AI coding assistant** — OCR focuses exclusively on
  code review. Features like code generation, refactoring, or chat-based
  coding assistance are not planned.
- **Self-hosted LLM bundling** — OCR connects to external LLM providers
  but does not bundle or host models itself.
- **Native support for non-Git version control systems** — `ocr review` uses
  Git to compare revisions. Native diff review for systems such as Subversion
  or Mercurial is not planned. `ocr scan` can review files without Git history.
