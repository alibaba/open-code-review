---
description: Run Open Code Review (OCR) and apply safe fixes for verified findings by default.
---

Use OCR's configured model provider to review the selected changes.

## Workflow

### Run Code Review

```bash
ocr review --audience agent --format json [user-args]
```

- Without revision flags, review staged, unstaged, and untracked changes.
  Pass through user-supplied CLI options, including `--commit` (or `-c`) and
  `--from`/`--to`. Treat review-only or no-edits requests as instructions
  for the host agent.
- Pass requirement context with `--background` when available. An explicit
  `--background-file` takes precedence over `--background`.
- Use JSON by default for structured findings and coverage. Honor an explicit
  `--format` (or `-f`) and `--output` (or `-o`). If output may be truncated
  and the user supplied neither `--output` nor `-o`, use a unique output path
  in an existing temporary directory outside the repository.
- `--analysis` requires a fresh commit or range review with text or JSON
  output. If the user requests it with an incompatible target, format,
  `--preview`, or `--resume`, explain the restriction.
- Allow for OCR's per-group timeout in minutes (`--timeout`, default 15)
  multiplied by the effort's review rounds (1 for low, 2 for medium, 3 for
  high). Use the configured effort unless `--effort` overrides it. The
  default effort is medium, so a group can take 30 minutes. Budget for all
  batches at the chosen concurrency and allow time for startup and reporting.
  If a tool call cannot wait long enough or `--timeout 0` leaves the group
  budget unlimited, use a background session and wait for the same run.
- If `ocr` is missing, install it with `npm i -g @alibaba-group/open-code-review`
  and rerun the command.

Read the full result from stdout or the output file and check stderr and the
exit status. Review any partial result and report the error or interruption.

If OCR created the file at the temporary path you chose, remove it after
OCR has exited and you have read everything it wrote, including preview
or partial output. Preserve files at user-specified output paths. Before
returning, report the path and reason for any temporary result you keep
or could not remove.

For `--preview` (or `-p`), report the planned scope and stop after the preview.

### Verify and Report Findings

Check every OCR finding against the reviewed workspace or exact Git revisions,
regardless of severity. Trace the trigger to the claimed effect. Compare with
the base when checking a regression. For an ordinary functional bug, use a
small, safe check when runtime evidence is needed. Keep verification read-only
in review-only runs and mark findings that require workspace edits to verify as
**Uncertain**.

- Mark a finding **Reproduced** when the check demonstrates the claimed
  behavior or the source establishes the claimed fact. Include the evidence.
- Mark a finding **Uncertain** when the available evidence leaves the claim
  unresolved. Describe what you checked and what would settle it.
- Mark a finding **Contradicted** only when specific evidence refutes the
  claim. Omit only these findings from the default report.

Report **Reproduced** and **Uncertain** findings separately. Group each by OCR's
original severity in Critical, High, Medium, Low order. Include verified Low
findings and give each finding's location, claim, and evidence for its
classification. If the requested output format omits the original severity,
retain the finding and say which severity information is unavailable.

Always include **Coverage**, even when there are no findings. Report
`review_status` when present, otherwise `status`. Use `manifest.coverage` to
summarize selected, completed, and reused items and explain failed, waived,
or excluded items. Include any coverage warnings. If coverage fields are
unavailable, use the CLI summary and state which details are missing.

When the user requests `--analysis`, present its Markdown separately from
Review. Distinguish Analysis execution status from the model's declared
completion when both are available. In JSON, render `analysis` and read
`analysis_meta.execution_status` and `analysis_meta.declared_completion`.
Report skipped, failed, or unverified Analysis alongside available Review results.

### Apply Fixes

By default, apply safe, well-defined fixes for Reproduced findings that warrant
a change when the reviewed code matches the affected code in the current working
tree of the reviewed repository and the fix preserves existing edits.
For review-only or no-edits requests, finish after reporting. Verify any changes
and report what was fixed.
