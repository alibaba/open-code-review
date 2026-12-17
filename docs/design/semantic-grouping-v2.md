# Semantic grouping V2 for `ocr review`

**Status:** The development CLI resolves clear partitions locally. Otherwise it
requests one complete partition with optional evidence and workload hints. Native builds use a Tree-sitter worker.
The release matrix, native safety qualification and live quality comparison are pending.

**Decision:** Use the official Go binding for native Tree-sitter in a short-lived worker.
Keep a diff-only path without CGO and use saved baseline builds for comparison. Do not
maintain a second syntax engine. Prove the value of syntax separately from the value of
better diff evidence before making native builds the default.

## Outcome and scope

Give each review agent the files it needs to catch a defect, without crowding out
unrelated work. The primary outcome is recall on defects that require evidence from
multiple files. Parser throughput and the number of groups are diagnostic metrics.

For example, a change edits a payment interface, its implementation, a caller, a test,
and two unrelated logging files. Keep the payment contract and its consumers together
when they fit. If they do not, prefer two related pairs over four singletons. Do not
attach logging files just because both changes call `Save` or share a directory.

Scope is native `ocr review` grouping only. Do not change file selection, review rules,
review prompts, agent concurrency, `ocr scan`, or delegated review. No whole-repository
index, language servers, persistent AST cache, file duplication, or sub-file dispatch.

## Running the planner

Run `ocr review` normally. Use `CGO_ENABLED=1 make build` for the native planner or
`CGO_ENABLED=0 make build` for the same planner without syntax evidence. The latter
is not the historical baseline. The cross-platform release targets are unchanged.
Compare with the saved B-tool and pre-P1 (A) builds. Use fresh sessions with the
same provider, model, settings, rules and input range. Never use resume to compare
planners. Record any other differences between builds and the production baseline.

Local analysis looks for matching tests and implementations, headers and sources,
unique quoted file references, and changed definitions with possible uses. Scores
rank edges for local grouping and hard-limit repair, not for vetoing model output.
A directory match alone never creates an edge. Strong links (80 or higher) form the
fallback partition, with unlinked files kept separate.

`GROUPING_MIN_FILES` is the minimum eligible file count, not a requirement to call
the model. It defaults to two. One file always bypasses extraction and grouping.
An explicit higher minimum keeps smaller sets local: below the configured line
threshold try one bundle, otherwise use the strong-link fallback. A non-positive
line threshold disables the small-change shortcut.

For eligible inputs, choose locally only when the whole partition is clear:

- Bundle a compact two- or three-file change below `GROUPING_BUNDLE_LINE_THRESHOLD`
  (strictly fewer than 200 added and deleted lines by default), a connected strong
  component, or a coordinated move. A move needs two distinctive names with the
  same one-way addition/removal pattern across every file. Import-only names,
  prose and mixed-side occurrences cannot establish a move. Check estimated
  work and hard limits.
- Separate self-contained test/source or header/source pairs in distinct top-level
  directories with no competing links. A separate documentation change and code
  change in different roots can also stay separate. Missing edges alone do not
  establish independence.
- If no pair fits the prompt budget, skip the request. An oversized singleton is
  still subject to the final review budget check.

Otherwise send **every** eligible file with its original zero-based index. This
includes files already paired locally, so the model can combine or separate pairs.
The request does not include patches. It can include **actual symbol names and
configuration keys** as untrusted data. The viewer accepts both the original
numbered list and lines ending in `work=N`. If even the full metadata and tool
schema do not fit, use the fallback rather than truncating the candidate list.

The syntax contribution starts at `S = 4*functions + 2*branches + 8*typeDeclarations`.
Use `ceil(sqrt(churn)) + 2*hunks + min(S, ceil(weight*sqrt(S)))`, with weight 2
for additions and 3 for edits. A new file exposes its entire syntax tree, so repeated
structures would otherwise dominate the score. Without syntax the estimate stays
`ceil(2*sqrt(churn)) + 4*hunks`. Tests and documentation receive a 25% discount.
The target of 100 is a local confidence check and a guide for the model, not a
post-submission limit. After index repair, preserve model membership. Only the
10-file cap and estimated diff budget with a 2,000-token prompt reserve can split
a group. Prefer stronger links **within that group** when a split is unavoidable.
Order files and dispatched groups by their original indices.

## Change evidence in the grouping prompt

Keep the numeric graph and addition/removal counts local. For the model, describe
specific file relationships instead. For example:

```text
[0] MODIFIED   gateway.go (+8/-2) work=15
[1] MODIFIED   payments.go (+17/-4) work=22
[2] MODIFIED   settings.json (+1/-1) work=7

Suggested workload: 100 units per group (soft guideline).

## Change evidence

- [0] possibly references [1]: SubmitPayment
- [0 -> 1] Possible migration: PaymentOptions
- [2] Changed config keys: PAYMENT_MODE
```

An arrow indicates a name on removed lines of one file and added lines of
another, not a proven move. Added and removed labels refer to occurrences in
changed lines, not necessarily new or deleted declarations. Definition hints
come from changed syntax scopes. Name matching is not symbol resolution.
Avoid repeating these matches as shared identifiers or standalone definitions.
Keep declaration names even without a matching caller when space permits.

The lexical index skips lines over 4 KiB and patches over 256 KiB. It tracks
both sides for the first 512 names per file, skips names spanning more than eight files, and
omits shared patterns above 256 files or 4 MiB of eligible patches. Prefer short
ASCII identifiers (up to 64 characters) and filter generic names. Use only
key-shaped prefixes on JSON lines and simple top-level YAML lines, not their
values. Recognize changes consisting of line comments in supported languages.
Skip ambiguous block delimiters for lexical hints. Diff-only evidence is
heuristic: hunk context may not contain the start of a multi-line construct.

Limit a named relationship to three symbols, file summaries to five names and
the entire evidence list to 24 rows. Budget at most 800 estimated input tokens
above the plain numbered list, including work estimates. Preserve direct links
ahead of work estimates and drop trailing rows whole. Neither presentation
filtering nor token trimming changes local routing or selected files. The
session can contain the rendered prompt; replay diagnostics log row counts,
not the identifier strings.

The grouping request offers only `submit_review_groups` and leaves `tool_choice`
unset. The prompt asks for one call with the complete partition, for example
`{"groups":[{"label":"auth","files":[0,1]}]}`. The arguments are the final answer:
there is no tool execution loop or follow-up request. Text is never parsed as a
partition. Missing, multiple, wrong or malformed submissions preserve the local
partition. If no index is valid, fall back as well. Otherwise discard duplicate
and out-of-range indices and recover missing files as singletons. A valid
proposal may override local pairs.
The viewer can display archived text responses without using them for dispatch.

For offline replay, set `OCR_GROUPING_REPLAY` to an absolute path to a private JSONL
file. Each record needs `case_id`, `mode` and ordered `files` with `diff` (one full
unified patch including file headers) and `fingerprint` (the review item SHA-256).
For native replay, also supply each file's verified head as `new_file_content`.
Use only selected, non-deleted text files. From the checkout root:

```sh
mkdir -p "$PWD/dist/.go-tmp"
GOTMPDIR="$PWD/dist/.go-tmp" \
GIT_CEILING_DIRECTORIES="$PWD/dist${GIT_CEILING_DIRECTORIES:+:$GIT_CEILING_DIRECTORIES}" \
OCR_GROUPING_REPLAY="$PWD/dist/grouping-v2/replay.jsonl" \
GOFLAGS='-run=^TestGroupingReplay$' make test PACKAGES=./internal/agent
```

By default the fake client submits one group containing every index, exercising the
actual post-processing limits. An optional `proposal` array of `{label, files}` objects
can replay a prior partition as a tool submission on the model path. Use only
submissions indexed against the complete ordered fixture; never reuse indices from
an older subset request without mapping them back to the original paths.
The test checks call eligibility,
exact coverage, ordering, merged token budgets and deterministic messages. Each
`metrics` record reports individual and group work, diff-only estimates, indices with
syntax evidence, singleton count, retained and total strong edges, and cut cost (sum
of scores of edges crossing group boundaries). Compare the same graph when measuring
the effect of packing; changing the extractor can change the edge denominator.
Both the metadata-only and enriched local prompt
estimates include the same tool schema. The replay does not
predict how a model would regroup the files. Keep the fixtures outside version control
and back them up before `make clean`.

## Integration contract

At development snapshot `9cb5ae13`, [dispatchSubtasks](../../internal/agent/agent.go) registers
coverage and applies resume before [groupDiffs](../../internal/agent/grouping.go).
The [template](../../internal/config/template/template.go) decides when to bypass the
grouping LLM. The pre-P1 planner uses metadata, splits groups above ten files by
position, and splits over-budget groups into singletons.

- Keep the existing entry point, `FileGroup`, stable file indices, CLI JSON shape, session
  records and usage accounting. Every eligible, non-deleted, non-reused input index
  must occur exactly once. Validate the partition before dispatch. This does not assert
  that later review execution succeeded or override the aggregate budget gate.
- Preserve the zero/one-file shortcut without a worker or model call. Test local
  planning, threshold boundaries and overrides on larger sets.
- Use selected, frozen [diff inputs](../../internal/model/diff.go) only. Do not reopen
  workspace paths, fetch missing source, or send the worker excluded files. Preserve
  existing review behavior for deleted files, renames, binary inputs and resume.
- Keep native types inside the worker. The planner consumes bounded Go values keyed by
  input index: evidence, confidence, complexity inputs and degradation reason.
- Keep final rendered-prompt and aggregate budget checks authoritative. Respect parent
  cancellation immediately; a user cancellation is not a parser timeout to retry.

## Original delivery sequence and qualification gates

Each row is an independently reviewable change or small series. Start with P0, then
run the quality track (P1-P3) and platform feasibility spike (F) in parallel. Only use
trusted offline fixtures before the worker safety checks. Keep release builds unchanged
until P6. The estimates below are planning ranges for one engineer, not measurements.

| Step | Deliverable | Exit condition |
| --- | --- | --- |
| P0. Baseline | Audit the archived production runs, recover fingerprint-checked patches, and add partition assertions, labeled fixtures and cost reporting. | Reconcile the production baseline with the experiment branch, measure variation and freeze evaluation criteria before tuning. |
| P1. Diff evidence and submission | Enrich grouping evidence, then switch to single-tool submission in a separate comparison. | B-tool runs with CGO disabled. CLI output, skip paths, session accounting and fallback tests pass. |
| F. Build spike | Build a minimal binding and representative scanner on all six release targets. Prioritize Windows ARM64 and Linux libc compatibility. | Record compiler, SDK, build time, linked libraries and actual target execution, or an explicit blocker for each target. No publishing. |
| P2. Native vertical slice | Add a build-gated worker, bounded protocol, failure handling and Go, Java, TypeScript/TSX adapters. | C runs end to end. Test worker death, timeout and malformed output. Compare C with B on supported cases. |
| P3. Hybrid grouping | Add deterministic affinity edges, local clusters and one optional ambiguity-only LLM call. | D improves labeled grouping quality; replay D with and without native signals to check their interaction. |
| P4. Workload balancing | Introduce complexity scoring and affinity-preserving budget splits. | E passes hard constraints, reduces avoidable splits and meets review quality and cost gates. Repeat E without native signals. |
| P5. Language and safety qualification | Expand adapters, run native memory checks, fuzzing, resource and privilege tests, and review dependency licenses. | Every advertised adapter has fixtures and fallback coverage. Security review accepts the residual risk before untrusted use. |
| P6. Release qualification | Update build, CI, assurance and install documentation; test actual packaged CLI artifacts. | All six targets pass, including runtime and rollback drills. Publish only through the normal release process. |
| P7. Native and hybrid rollout | Compare shadow and active planning before changing the diff-only default. | Compare against the frozen gates at each step. Keep a tested rollback path through at least one stable release. |

Budget roughly 16-28 person-days for native infrastructure and 18-32 for grouping
and evaluation (34-60 total). Re-estimate after F and P2. Do not commit to a release
date until runner availability and the first paired quality results are known.

**Decision after P2:** If syntax adds no useful evidence over B, inspect missed cases
and test the P3 interaction on the small slice before expanding language coverage.
If the gain remains absent, ship the useful diff-only work independently. A blocked
platform must not silently disappear from the release matrix.

## Planner design

1. **Diff-aware evidence.** Walk [hunk lines](../../internal/diff/hunk.go) with separate
   old/new coordinates. Exclude context lines from churn. Capture bounded identifiers,
   rename hints and added/removed references. Parse a complete available post-image,
   then intersect changed lines with declarations, signatures, imports and references.
   Deleted lines are old-side evidence, not locations in the new tree. Without an
   authoritative pre-image keep them lexical. Mark uncertain/error regions as weak.
   Check both the changed node and the enclosing declaration or import used by an
   edge. A file-level error flag alone should neither discard every unrelated subtree
   nor make a recovered node eligible for a high-confidence merge.
2. **Affinity.** Build a sparse candidate graph using inverted indexes, not all file
   pairs. Prefer changed qualified definitions with imported uses, contract changes
   with matching implementations and specific test targets. Discount frequent names,
   common imports and directory proximity. Cap high-degree candidates. Keep evidence
   kinds on edges; syntax is not symbol resolution. Do not treat type-only imports as
   runtime calls or merge a whole component through a weak bridge.
3. **Hybrid decision.** Merge high-confidence pairs in descending score order with
   deterministic tie-breaks. Retain the local partition as a fallback. When uncertain,
   present all selected files and compact, bounded evidence to the grouping LLM.
   Treat identifiers as untrusted data, not instructions. No full source, raw comments
   or literals in the additional evidence. Omit evidence when the template does not
   support the new input. Validate IDs and count usage even on invalid replies.
   At most one call;
   if the request does not fit or the response fails, use the local result.
4. **Complexity-aware partition.** Start with changed lines, hunks, distinct touched
   symbols, changed branches and public contract changes. Missing AST features are
   unknown, not zero effort. Calibrate a soft workload target against timeouts, tool
   rounds and cost. Prefer cutting weaker edges, penalize overload and avoid unnecessary
   groups. Never merge unrelated work just to fill a target. Keep stable dispatch order
   by earliest original index so aggregate budget effects are reproducible.
5. **Hard constraints.** Enforce the existing ten-file cap and configured prompt budget
   before dispatch using known prompt overhead and a reserve for dynamic content. Split
   the weakest links first and recheck. An oversized singleton stays a singleton with
   the existing explicit budget outcome. Do not truncate or drop it. Validate exact
   coverage and retain the final per-round rendered-message check.

## Native worker and language ownership

Launch the same executable once per eligible review in an internal worker mode before
provider, tools, configuration or session initialization. Use versioned, length-bounded
stdin/stdout frames with opaque IDs, language, changed ranges and source bytes. Return
only validated features per file. Reject unknown IDs, repeated results, out-of-range
locations and oversized frames. Drain or bound stderr without recording source.

Use an environment allowlist without credentials, a neutral working directory, minimal
inherited handles and platform-appropriate resource controls. Do not let the worker
resolve paths or invoke tools. A subprocess isolates most crashes, not same-user file
access, network access or host OOM. Review these separately for `pull_request_target`;
keep native parsing disabled there until isolation is approved.

Start with one parser at a time, close native objects explicitly, and release trees
after each file. Test repeated batches for RSS growth, including cancellation paths.
Use a parent-enforced deadline, terminate and reap a stuck worker. A failed batch
falls back to diff evidence without retry. Recovered trees are excluded for now.

| Initial targets, subject to measurement | Value |
| --- | --- |
| Native input per file / per review | 256 KiB / 4 MiB; excess falls back to diff evidence |
| Worker deadline / peak RSS target | 2 seconds / 256 MiB; the 96 MiB Go heap target does not limit native allocations |
| P95 elapsed time for 50 / 200 ordinary files | 300 ms / 1 s including process launch and IPC, excluding inference |

Initial binding candidate: `github.com/tree-sitter/go-tree-sitter` v0.25.0. Pin and
review runtime, grammar versions, ABI, external scanners, queries and licenses together.
Require a fixture for every feature advertised by each adapter, including syntax errors,
negative matches and fallback. Re-run them on every grammar or runtime update.

- Full evidence target: Go, Java, Python, JavaScript/JSX and TypeScript/TSX.
- Basic definitions, references and complexity: C, C++, C#, Rust, PHP, Kotlin and Ruby.
- Other languages, missing content and disabled CGO: diff-only evidence. No language
  loses review eligibility. No automatic grammar downloads or repository-supplied queries.

## Evaluation and release gates

Use the 148 archived production cases at `664066a2` as the historical reference. Select
the session named by each final result, not every JSONL in the archive. Join by case ID,
verify each patch against its manifest fingerprint, and retain the original file indices
where a grouping request exists. These patches support offline diff replay, not full
syntax replay. For native extraction, obtain the corresponding post-images from the
resolved head of each exact range. Verify the Git blob ID of each input against the
commit tree and check hunk coordinates against the corresponding side. A partial clone
can contain every commit and tree without a single selected blob. Preparation is an
offline evaluation step; the runtime planner must never fetch missing objects. Keep
private artifacts out of source control.

Include C/C++ headers, macro-heavy changes and JavaScript dialects in the early
parser tests, even before their grouping adapters ship. Report unsupported, oversized,
clean and recovered trees separately. For recovered trees, measure error overlap with
changed lines and affected scopes. Compare against the base for diagnosis only; do not
let the experiment consume pre-images unavailable to the runtime planner.

Report the full cohort and the 71 cases with a grouping request separately, including
the timed-out request. Use the 77 bypass cases as regression controls. Measure grouping
latency on the critical path, not just token share. Sample reciprocal cross-group reads
for manual labeling; they are neither proof of a bad split nor planner inputs. Track
whether a changed partition activates the downstream plan phase. Include synthetic
budget overflow cases even if no production groups hit that branch.

Separate visible output from inference cost. All 70 successful historical grouping
responses used integer indices. The median response contained 207 characters of JSON
and 4,725 characters of reasoning. The provider reported 148,595 completion tokens in
total, without a reasoning-token breakdown. Do not infer token shares from character
counts or double-count reasoning mirrored in the native replay payload.

Keep inference settings fixed for the diff comparison. In a separate grouping-only
experiment, compare the provider default with reduced or disabled reasoning where
supported. Keep review requests unchanged. Check partition quality, parse failures,
timeouts, singleton fallbacks and P95 latency before running full reviews. A smaller
completion cap can truncate the final JSON rather than reduce reasoning.

Freeze a tuning set and a disjoint holdout, stratified by language, file count, churn,
mixed-language changes, unrelated edits, renames, deletions and oversized inputs. Label
defects with the files required to understand them and independently mark unrelated
pairs. Separate target-only evidence, selected dependencies, dependencies outside the
selection, mixed cases and uncertain cases. Only attribute a candidate split to grouping
when a required selected set was separated and a feasible partition could keep it
together. Even then, only paired reviews can establish a change in recall. Include
negative controls: repeated names, type-only imports, generated files,
shared utilities and small changes. Do not use the planner's own edge scores as truth.

| Arm | Only change from previous arm |
| --- | --- |
| A | Pre-P1 metadata-only build, checked against the archived production reference |
| B | Add diff evidence to the grouping prompt |
| B-tool | Replace text output with one `submit_review_groups` call; track missing and malformed calls separately |
| C | Add native syntax evidence with the same prompt schema and evidence budget |
| D | Add local affinity grouping and ambiguity-only LLM decisions |
| E | Add complexity balancing and affinity-preserving splits |

Replay local partitions first. Then run paired reviews with identical snapshots,
provider/model revision, review prompts, rules, effort, concurrency and budgets.
Repeat noisy cases, report sample sizes, paired uncertainty and per-language results.
Use the same adjudication method across arms. Count failed and partial runs, not just
successful runs. Compare C against B-tool and E with/without native on the same
supported subset.

Proposed go/no-go criteria to ratify in P0, not claimed improvements:

- **Correctness:** zero dropped, duplicate or extra eligible indices, including injected
  failures. Parent cancellation stops work. No extra calls in skipped paths. Session,
  resume, retry, usage and JSON compatibility tests pass in both builds.
- **Grouping:** report the fraction of labeled evidence sets kept together when feasible,
  unrelated-pair co-grouping, avoidable singleton splits and fallback reasons. Inspect
  losses on both sides; one giant group and all singletons are negative controls.
- **Review:** target at least +5 percentage points in cross-file defect recall for E
  versus A, with precision down at most 1 point and no lower completion rate. Require
  a measurable native contribution over diff-only. If uncertainty can reverse the
  decision, extend the holdout rather than enabling by default.
- **Cost:** target at most 10% growth in mean total tokens per review and P95 end-to-end
  time versus A. Report grouping tokens separately, plus tool rounds, budget stops,
  timeouts, worker RSS, cold/warm build time and compressed artifact size.

## Release and rollback

- Update [Makefile](../../Makefile), [CI](../../.github/workflows/ci.yml) and
  [release](../../.github/workflows/release.yml). Retain a tested `CGO_ENABLED=0` build.
  Validate Linux, macOS and Windows on amd64 and arm64. Prefer static musl on Linux
  if it passes glibc-host and Alpine tests. Check DNS, TLS, proxies, Git, npm install
  and actual parsing from packaged artifacts without a user-installed compiler.
- Review [security claims](../../ASSURANCE_CASE.md), [Action](../../action.yml) and
  [installation guidance](../../pages/src/content/docs/en/installation.md). Run native
  sanitizer jobs and fuzz malformed inputs and IPC separately from Go race tests.
  Preserve repository checks and the coverage threshold. Verify native library linkage.
- Track planner version, configured mode and effective fallback reasons without logging
  source, symbol names or credentials. Test session identity and resume across modes.
  Shadow mode runs local planning only: no second model request, no changed dispatch.
- For native and hybrid rollout, retain the diff-only planner as a fallback. Use the
  pre-P1 build for metadata-only rollback. On coverage or security failure,
  stop rollout immediately. A runtime flag cannot repair loader failures or remove linked
  code: keep the previous artifacts and a verified no-CGO rebuild path available.
