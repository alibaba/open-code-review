---
title: Agent Skills
---

Choose your platform, then decide which model will review the code. Both modes use Git 2.41+ and the `ocr` CLI. [Coding Agents](../integrations/coding-agents/)

## Install

Run from inside the project where you want the skill available:

```bash
npx skills add alibaba/open-code-review --skill open-code-review
```

This installs the skill directory from the
[skills registry](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md)
and drops it into the project so any coding agent that respects the
skills convention picks it up on the next invocation. Re-run the
command to update the skill to the latest version.

> **Prerequisites:** native mode needs an OCR model provider configured
> locally; do not paste credentials into the conversation. If `ocr` is
> missing, the skill's troubleshooting instructions cover installation via
> `npm install -g @alibaba-group/open-code-review`. Only GitHub PR mode also
> needs Python 3 and authenticated `gh`. See [Configuration](../../configuration/).

## Run a review {#usage}

```text
Use open-code-review to review my local changes.
```

To use your agent’s subscription, ask for `open-code-review-delegate`. Your agent’s usage limits and fees still apply.

```bash
npx skills add alibaba/open-code-review --skill open-code-review-delegate
```

```text
Use open-code-review-delegate to review my local changes.
```

[GitHub PR](https://github.com/alibaba/open-code-review/blob/main/skills/open-code-review/SKILL.md) · [FAQ](../faq/)

<details>
<summary>Install manually</summary>

If you'd rather install the skill globally instead of per-project, copy
the folder into your skills directory:

```bash
mkdir -p ~/.claude/skills
cp -R /path/to/open-code-review/skills/open-code-review ~/.claude/skills/
```

This makes the skill available to every project on the machine.

</details>

### Google Antigravity

Both skills require Git 2.41 or later and the `ocr` CLI.

```bash
agy plugin install https://github.com/alibaba/open-code-review
```

To install from a local checkout, run `bash .antigravity-plugin/install-local.sh` from the OCR repository root (Git Bash on Windows). The script extracts the plugin files from `HEAD` and installs them.

Run `agy plugin list --json` to check that both skills are installed. Start `agy` in the project you want to review. If the commands are missing in an existing CLI session, run `/skills reload`.

- `/open-code-review` runs the review with the model configured in OCR.
- `/open-code-review-delegate` uses the Antigravity session's model to review changes and report findings. In [delegation mode](https://open-codereview.ai/docs/delegate), the local `ocr` CLI selects files and supplies the review rules.

[Coding Agents](../integrations/coding-agents/) · [Delegation Mode](../integrations/delegate/)
