---
description: Run OCR in delegation mode — OCR handles file selection and rules, the host agent performs the actual review.
---

Use Open Code Review (OCR) to select files and resolve the applicable review rules. Perform the review with the host agent's model.

## Workflow

### Preview

```bash
ocr delegate preview --format json [flags]
```

- With no revision flags, review staged, unstaged, and untracked changes in the workspace.
- Use `--from <ref> [--to <ref>]` for a committed range from the merge base to the target. When `--to` is omitted, the target defaults to `HEAD`.
- Use `--commit <ref>` or `-c <ref>` for a single commit. Range and commit flags are mutually exclusive.
- Preserve any supplied `--repo`, `--rule`, and `--exclude` flags. Use `--background` (`-b`) or `--background-file` (`-B`) for requirement context and consult the returned background during review. The file takes precedence when both are supplied.

Use the returned `repository`, mode, and refs for Git and file reads. Create a checklist covering all `reviewable_files` entries, keyed by `(path, status)`. A staged deletion and an untracked recreation can share a path in the preview. Keep the entries distinct and record `excluded_files` separately.

If `ocr` is missing, install it with `npm install -g @alibaba-group/open-code-review` if the environment permits, then retry. Use JSON by default and honor an explicit `--format text` for both commands. If either subcommand reports `unknown flag: --format`, retry without the flag and use text output for the rest of that review. When using text, read the equivalent mode, refs, file entries, and rule groups and use the selected repository's Git root. Report any failure that prevents obtaining the review scope.

### Resolve rules

```bash
ocr delegate rule --format json [flags] -- "<path1>" "<path2>"
```

Pass the same revision, `--repo`, and `--rule` arguments as in the preview, from the same working directory. For example, if `ocr delegate preview --format json --from main` selects `src/app.py`, use `ocr delegate rule --format json --from main -- "src/app.py"`. Pass only the reviewable paths, one argument per distinct path. Match the returned rule groups to the checklist by path. If there are no reviewable entries, proceed to reporting coverage.

### Read and review the changes

Run Git commands from the selected repository root. Use `git --no-pager` and pass paths and refs as literal arguments using the host shell's quoting rules.

- **Range** uses `git --no-pager --literal-pathspecs diff --no-ext-diff --no-textconv --no-color --find-renames --end-of-options <merge_base>..<to> -- "<path>"`
- **Commit** uses `git --no-pager --literal-pathspecs show --no-ext-diff --no-textconv --no-color --find-renames --diff-merges=first-parent --end-of-options <commit> -- "<path>"`
- **Tracked workspace files** use `git --no-pager --literal-pathspecs diff --no-ext-diff --no-textconv --no-color --find-renames --end-of-options <base> -- "<path>"`. Use `HEAD` as `<base>`, or the hash from `git --no-pager hash-object -t tree --stdin` with empty input on a branch with no commits.
- **Untracked workspace files** also appear as `added`. Distinguish them from staged additions with `git --no-pager --literal-pathspecs ls-files -z --others --exclude-standard -- "<path>"`. Read an untracked file directly as entirely new content using `cat -- "<path>"` or an equivalent file-reading tool.

For a `renamed` entry, get its old path by running the same comparison with `--name-status -z` and without the path filter. Include both paths after `--` when retrieving its patch.

Read context from the same comparison. Use `git --no-pager show --no-ext-diff --no-textconv --no-color --end-of-options "<ref>:<path>"` for committed content and read the live file for workspace new-side context. To inspect history when needed, use `git --no-pager --literal-pathspecs log --no-color --oneline -- "<path>"` and `git --no-pager --literal-pathspecs blame --no-textconv -- "<path>"`. Use the old side of a file excluded solely as `deleted` when needed to understand a removed interface. Respect the other exclusions while following evidence.

For a large patch, add `--output="<absolute-diff-file>"` to the selected Git command, before `--end-of-options`, for example `git --no-pager --literal-pathspecs diff --no-ext-diff --no-textconv --no-color --find-renames --output="<absolute-diff-file>" --end-of-options <merge_base>..<to> -- "<path>"`. Use a unique path outside the repository and create its parent directory. After Git exits successfully, review the entire patch in chunks and remove the temporary file. Check unexpectedly empty output against a fresh preview.

Review every checklist entry against its resolved rule and the relevant context. Review large changes in batches as needed. Mark an entry `reviewed` after checking its full change, or `skipped` with a concrete reason if a diff, file, or rule remains unavailable.

### Findings and fixes

Keep findings tied to the reviewed change and verify them against any relevant callers, tests, or requirements. Give the path, a changed line when available, the trigger, and its consequence. Assign severity after verification.

- **Critical** for issues with catastrophic impact, such as widespread outages or irreversible data loss.
- **High** for serious correctness, security, or data loss issues.
- **Medium** for verified issues with a material but limited impact.
- **Low** for verified issues with a minor impact.

Report supported findings at every severity, including Low. List findings under **Uncertain** when the available evidence is inconclusive and state what additional evidence is needed.

Report material behavior or compatibility changes under **Impact**, including intentional changes. Describe what happens before and after for the affected workflow or caller and cite the supporting location. If a finding already explains the impact, report it there once.

By default, automatically apply safe, well-defined fixes for verified High and Medium findings when the reviewed code matches the affected code in the current workspace and the fix preserves existing edits. For an explicit review-only or no-edits request, use read-only checks and leave the workspace untouched. Treat the request as a host instruction. Report what was fixed and describe any remaining fixes.

### Coverage

Identify the delegation mode and target. Reconcile the checklist with the preview. Set the report's `total_files` to the number of reviewable entries (`reviewable_count` in the preview JSON). Report `reviewed_files`, `skipped_files`, and `coverage_rate` (reviewed divided by reviewable, or N/A for an empty checklist). List each skipped `(path, status)` and its reason. Summarize preview exclusions and their reasons separately.
