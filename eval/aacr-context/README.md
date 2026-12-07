<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright 2026 alibaba/open-code-review Contributors -->

# AACR-Bench v2 context experiment harness

This harness supports one controlled comparison: OpenCodeReview with `--context diff`
versus `--context repo` on repository-disjoint AACR-Bench v2 partitions. It does not
reproduce the website leaderboard or compare other datasets, reviewers, or options.

- `aacr_context.py` freezes and verifies `aacr_bench_v2_dev.jsonl`,
  `aacr_bench_v2_heldout.jsonl`, and `manifest.json` using only the Python standard
  library. The `v2` names are required by the official cold-cache fallback.
- `verify_pairs.py` rejects missing, duplicate, partial, budget-truncated, resumed,
  reused, wrong-range, wrong-context, or configuration-mismatched review pairs before
  evaluation. It inspects the inner OCR review and run manifest, not just outer metadata.
- `ocr_context.py` is the official pipeline's `--ocr-command` wrapper. It requires
  `OCR_BINARY` and `OCR_CONTEXT=diff|repo`. `version` passes through unchanged.
  `review` adds `--effort low --no-filter --no-plan --no-llm-grouping --context
  "$OCR_CONTEXT"` before the official pipeline arguments.
- `compare_metrics.py` checks official aggregates against per-instance evidence, then
  reports full-repository-minus-diff micro scores, usage, and a repository-cluster
  bootstrap. Optional reviewer cost estimates use caller-supplied per-token rates.
- `test_aacr_context.py`, `test_verify_pairs.py`, and `test_compare_metrics.py` use
  synthetic records and local temporary checkouts only; they do not invoke OCR or a model.

The split keeps every PR from a repository in one partition. Repositories are sorted
by SHA-256 of `seed + NUL + repository`, with repository name as the tie-breaker. The
held-out count is `floor(repository_count / 5 + 0.5)`, clamped so both partitions are
non-empty; all others are development repositories. Partition files retain converted
JSONL order. The manifest records the official source commit, tracked source file and
input/output SHA-256 values, seed, repository languages and assignments, instance IDs,
and canonical raw and converted record hashes. It contains no annotation bodies.

Both `freeze` and `verify` require an explicit `--source-repo`. HEAD must equal
`--source-commit`; the raw data, converter, schema, and converter configuration must
byte-match tracked blobs at that commit. A working-tree patch limited to
`evaluation/judge.py` is intentionally permitted. Converted reference comments must
exactly reproduce every raw annotation in order: path, stripped text, normalized closed
line range, side, and list length. Modified, injected, missing, duplicated, reordered,
or extra-field comments are rejected.

`verify` requires the same seed, source checkout, and source commit used for `freeze`.
It regenerates the expected manifest and partition bytes, rejecting source changes,
malformed input, duplicate or missing IDs, raw/conversion mismatches, assignment changes,
repository leakage, reordering, and altered content.

## 1. Pin paths, inputs, and judge evidence

Use the official checkout and commit below. Install its documented evaluation
requirements separately; this harness adds no dependencies. Use an absolute path to
the exact OCR binary for both arms.

```bash
export AACR=/tmp/opencode/aacr-bench
export HARNESS=/home/gengwg/projects/worktrees/open-code-review-context/eval/aacr-context
export WORK=/tmp/opencode/aacr-v2-context
export SOURCE_COMMIT=f9d7b048b15fb3c9b063333e0141c350bd885fe0
export OCR_BINARY=/absolute/path/to/ocr
mkdir -p "$WORK"

test "$(git -C "$AACR" rev-parse HEAD)" = "$SOURCE_COMMIT"
sha256sum "$OCR_BINARY" | tee "$WORK/ocr.sha256"

git -C "$AACR" diff --binary HEAD -- evaluation/judge.py \
  > "$WORK/official-judge.patch"
test -s "$WORK/official-judge.patch"
sha256sum "$WORK/official-judge.patch" | tee "$WORK/official-judge.patch.sha256"
```

Preserve the official `judge.py` patch and its SHA-256 with the run evidence. Recheck the
patch hash before evaluation and stop if it changes. The parent workflow separately
patches official `judge.py` so judge transport and parse failures abort evaluation and
are never cached. Do not evaluate until that patch is present. A judge transport or
parse failure invalidates the affected evaluation; never turn it into an empty score,
fallback score, or reusable cache entry.

Record the same OCR binary hash immediately before both arms and stop if it changes.
Keep the OCR model, protocol, rules, prompts, timeouts, and other configuration fixed.
Do not put credentials in the manifest, patch evidence, or result notes.

## 2. Convert, freeze, and verify

Run the official converter without `--limit`, preserving every raw record. Its fixed
seed makes converted order reproducible; the independently fixed freeze seed controls
repository assignment. Freeze rejects any raw record omitted by conversion.

```bash
cd "$AACR/evaluation"
uv run python -m converters.aacr_bench --version v2 \
  --input "$AACR/dataset/v2/positive_samples.json" \
  --output data/aacr_bench_v2.jsonl --seed 42 --validate

uv run --no-project python "$HARNESS/aacr_context.py" freeze \
  --raw "$AACR/dataset/v2/positive_samples.json" \
  --converted data/aacr_bench_v2.jsonl \
  --source-repo "$AACR" \
  --output-dir "$WORK/frozen" --seed 42 --source-commit "$SOURCE_COMMIT"

uv run --no-project python "$HARNESS/aacr_context.py" verify \
  --raw "$AACR/dataset/v2/positive_samples.json" \
  --converted data/aacr_bench_v2.jsonl \
  --source-repo "$AACR" \
  --output-dir "$WORK/frozen" --seed 42 --source-commit "$SOURCE_COMMIT"
```

Use `aacr_bench_v2_dev.jsonl` for experiment development. Keep
`aacr_bench_v2_heldout.jsonl` untouched until the final confirmation run; do not select
models, prompts, rules, or options from held-out results.

## 3. Preview and inspect coverage

Run these host-pipeline commands sequentially. The shared repository cache is safe
here only because the arms do not run concurrently. A fresh HOME per arm prevents
configuration or session leakage. Preview calls no review model.

```bash
for CONTEXT in diff repo; do
  PREVIEW_HOME="$(mktemp -d "$WORK/home-preview-${CONTEXT}.XXXXXX")"
  env HOME="$PREVIEW_HOME" OCR_BINARY="$OCR_BINARY" OCR_CONTEXT="$CONTEXT" \
    uv run python -m pipeline run --stage review --reviewer ocr \
      --dataset "$WORK/frozen/aacr_bench_v2_dev.jsonl" \
      --repo-dir "$WORK/repo-cache" \
      --run-id "dev-preview-$CONTEXT" \
      --ocr-command "$HARNESS/ocr_context.py" \
      --concurrency 1 --timeout-minutes 30 --max-tools 50 --preview
done
```

Inspect every preview summary and per-instance result. Check changed-file coverage,
exclusion reasons, requested base/head commits, and checkout errors in both arms.
Resolve missing commits or unexplained coverage differences before review. Preview
is a workflow and coverage check, not a quality result and cannot satisfy the review
pair verifier.

## 4. Run staged paired reviews

Choose a new experiment ID and never reuse an arm's run directory. Do not pass OCR
`--resume`, resume sessions across arms, or copy results between arms. Each OCR
invocation starts a new review; the fresh per-arm HOME provides additional isolation.

```bash
export EXPERIMENT=v2-context-r1
export SPLIT=dev

for CONTEXT in diff repo; do
  ARM_HOME="$(mktemp -d "$WORK/home-${EXPERIMENT}-${SPLIT}-${CONTEXT}.XXXXXX")"
  test "$(sha256sum "$OCR_BINARY" | cut -d' ' -f1)" = \
    "$(cut -d' ' -f1 "$WORK/ocr.sha256")"
  env HOME="$ARM_HOME" OCR_BINARY="$OCR_BINARY" OCR_CONTEXT="$CONTEXT" \
    uv run python -m pipeline run --stage review --reviewer ocr \
      --dataset "$WORK/frozen/aacr_bench_v2_${SPLIT}.jsonl" \
      --repo-dir "$WORK/repo-cache" \
      --run-id "$EXPERIMENT-$SPLIT-$CONTEXT" \
      --ocr-command "$HARNESS/ocr_context.py" \
      --concurrency 1 --timeout-minutes 30 --max-tools 50
done
```

## 5. Verify every pair before evaluation

Run the verifier from the official `evaluation` directory after both review arms finish:

```bash
export DIFF_RESULTS="results/aacr_bench_v2_${SPLIT}/ocr/$EXPERIMENT-$SPLIT-diff"
export REPO_RESULTS="results/aacr_bench_v2_${SPLIT}/ocr/$EXPERIMENT-$SPLIT-repo"

uv run --no-project python "$HARNESS/verify_pairs.py" \
  --dataset "$WORK/frozen/aacr_bench_v2_${SPLIT}.jsonl" \
  --diff-results "$DIFF_RESULTS" \
  --repo-results "$REPO_RESULTS"
```

This requires every frozen ID exactly once in each summary and exactly one non-symlink
result file in the official `instances/` or legacy layout. Both inner review objects
must be parseable JSON objects with a comments array, zero OCR exit status, matching
outer identity and requested range, identical resolved merge-base/head and source
artifact across arms, fresh unique files and sessions, `terminal_state=complete`, no
failed or reused coverage, and valid exclusion reasons. Nonempty repository identities
must match the frozen repository; remote-less snapshots use the source-artifact hash.
Provider, model, rule and runtime hashes, OCR version, concurrency,
tool limit, grouping, and selected source artifact must match across arms. The diff arm
may execute only `task_done`, `code_comment`, and `file_read_diff`; `file_read`,
`file_find`, `code_search`, and every MCP tool are rejected.

**Partial or budget-truncated coverage is never eligible.** A zero pipeline exit code,
`status=ok`, or a complete-looking outer result is not enough. The verifier rejects
`terminal_state=partial|failed|skipped`, failed coverage (including budget failures),
`summary.budget_exceeded`, run failures, malformed/string reviews, incomplete pairs,
and duplicate results instead of dropping them. Fix the cause and rerun both arms under
a new experiment ID when completeness cannot be established.

## 6. Evaluate with a real semantic judge

Configure `JUDGE_BASE_URL`, `JUDGE_API_KEY`, and `JUDGE_MODEL` through the official
pipeline's protected environment or `.env`. Confirm from each evaluation log that a
real semantic judge is active. Use the same judge configuration and rounds for both
arms. Recheck and preserve the official judge patch hash as described in section 1.

```bash
for CONTEXT in diff repo; do
  EVAL_HOME="$(mktemp -d "$WORK/home-eval-${EXPERIMENT}-${SPLIT}-${CONTEXT}.XXXXXX")"
  env HOME="$EVAL_HOME" JUDGE_USE_MOCK=false \
    uv run python -m pipeline run --stage eval --reviewer ocr \
      --dataset "$WORK/frozen/aacr_bench_v2_${SPLIT}.jsonl" \
      --run-id "$EXPERIMENT-$SPLIT-$CONTEXT" \
      --eval-rounds 1
done
```

Preserve per-instance judge output with aggregate metrics. For final confirmation,
repeat the same staged procedure with `SPLIT=heldout`, a new experiment ID, unchanged
configuration, and a fresh successful pair verification.

**The local/mock judge is workflow-only and is never a quality result.** Missing judge
credentials or `JUDGE_USE_MOCK=true` selects local similarity in the official pipeline;
those scores must not be reported as semantic quality. Preview output, successful
wrapper tests, and pipeline completion are also not quality evidence. Judge transport
or parse failures must abort and must never be cached or reported as scores.

## 7. Compare verified official metrics

**Run `verify_pairs.py` successfully before this analysis.** The comparison is a later
check, not a substitute for pair verification. Point each metrics argument at the official
`metrics_ocr_*.json` file and each results argument at the directory recorded in that
file's `ex_info.results_dir`:

```bash
export DIFF_METRICS="/path/to/metrics/diff/metrics_ocr_TIMESTAMP.json"
export REPO_METRICS="/path/to/metrics/repo/metrics_ocr_TIMESTAMP.json"

uv run --no-project python "$HARNESS/compare_metrics.py" \
  --dataset "$WORK/frozen/aacr_bench_v2_${SPLIT}.jsonl" \
  --diff-metrics "$DIFF_METRICS" --repo-metrics "$REPO_METRICS" \
  --diff-results "$DIFF_RESULTS" --repo-results "$REPO_RESULTS"
```

The command fails on missing, duplicate, malformed, or incomplete instances and on
inconsistent counts, scores, result telemetry, or summaries. It recomputes micro counts
from official `eval_res` entries and checks the official rounded precision, recall, and
F1. JSON output contains aggregates only, never annotation or generated-comment bodies.
Differences are **full repository minus diff**. The token ratio is `null` when the diff
arm has zero tokens.

The bootstrap resamples whole repositories with replacement, retaining every instance
in each sampled repository; it never resamples PRs independently. Defaults are seed 42
and 2,000 repetitions, override with `--seed` and `--repetitions`. The percentile 95%
interval describes this frozen sample only: small pilots are not generalizable.

For optional reviewer cost estimates, pass `--pricing pricing.json` containing per-token
rates in one caller-chosen currency:

```json
{"prompt": 0.000001, "cache_read": 0.0000001, "completion": 0.00001}
```

Uncached input is `input_tokens - cache_read_tokens`. Cost is uncached input at `prompt`,
plus cache-read input at `cache_read`, plus output at `completion`. Cache-read tokens are
already part of input tokens and are not added to total tokens again. These are reviewer
estimates only; semantic judge cost is explicitly excluded.

## Tests

```bash
cd "$HARNESS"
UV_NO_CACHE=1 PYTHONDONTWRITEBYTECODE=1 \
  uv run --no-project python -B -m unittest -v
```

The tests do not read the official dataset, invoke the converter or OCR, access the
network, use credentials, or call a model. Temporary Git commits exist only inside
synthetic test directories and are removed after each test.
