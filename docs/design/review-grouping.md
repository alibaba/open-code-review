# Stable review ownership

A group owns a plan, a tool loop, and a stopping decision. A shared dependency can be useful to multiple groups without making their tasks inseparable. The objective is to preserve evidence for review, not to force a particular number of reviewers.

## Generalization criteria

Use benchmarks to discover failure modes, not to specify the desired partition or tune thresholds. A rule needs a rationale that would still hold if the motivating repository, language, and model were replaced. Case IDs, repository-specific paths, reference findings and historical group membership are not planner inputs.

- **Invariants:** each selected target has one owner. Context grants no ownership. Reordering or repeating the same suggestions cannot change membership. Optional evidence never displaces a target diff.
- **Hypotheses:** a direct source/test pair merits priority, a changed declaration may be relevant to a caller, and a single dependency need not join its consumers. Check these hypotheses against both positive and negative examples. Common utility calls and coincidentally matching names are not proof of a contract.

## Ownership policy

Small changes keep the configured local routing. For an ambiguous review, the model sees the full numbered file list and bounded hints, not raw patches. It calls `submit_review_groups` once. Each suggested set asserts relationships among its members. Sets may overlap. Duplicate suggestions carry no extra weight. Ignore over-cap sets rather than inventing relationships by chunking in file order. If there is no usable answer, run the same planner without suggestions. The session records the answer; the result's `groups` field records actual ownership.

The planner uses complete linkage, not a sum of confidence scores:

1. Prefer source/test and header/source pairs, then explicit file references, then possible changed declaration/call links. A lexical match alone can break a tie between suggested relationships but cannot join files. Use stable paths for remaining ties. This greedy procedure chooses a deterministic partition, not a globally optimal one.
2. Merge two groups only if **every** pair spanning the boundary has either a direct local link or a common suggestion. An API shared by two consumers does not join the consumers unless they are also related. Conversely a coherent suggestion needs no language-specific parser or minimum evidence density to reach the ten-file limit.
3. If both sides separately reach the configured `GROUPING_BUNDLE_LINE_THRESHOLD`, require at least one direct local link across the boundary. A small caller can still join a large change. Zero disables this extra guard. The existing low-churn local bundle is a separate fast path, not an assertion of pairwise dependencies.
4. Enforce unique coverage, stable dispatch order, the file cap and rendered prompt budget. Reuse a suggestion label only for an exact match. The planner can subdivide a group for hard limits even if a pair is strongly related.

Evidence extraction tracks visible multiline delimiters separately for the old and new sides. It ignores delimiters inside ordinary quoted strings and line comments, and resets each side's state across gaps between hunks. Declaration/call matching requires a unique candidate definition file with the caller's extension. For unexported Go names, only files in the caller's directory qualify. This is lexical matching, not symbol resolution. A missing link can mean missing evidence.

Where direct links cross a boundary, plan and main prompts may carry read-only context for up to two neighboring files within 800 tokens and 10% of the prompt limit. Oversized changes become path references. Drop optional context before plan guidance. Context never enters the task key, rule set, coverage or comment scope. Comment collection and relocation use the actual targets. In a multi-file group, only an omitted path can be inferred from a unique excerpt. An explicit path must belong to the group even if it matches the comma-joined task key.

## Verification

`TestGroupingEveryFiveFileGraph` checks all 1,024 simple graphs on five files, including chains, hubs, cycles and overlapping cliques. It exercises the relationship planner directly, independently of small-change routing. Separate tests cover coherent suggestions through the file cap, local evidence, prompt pressure and comment ownership.

`TestGroupingReplay` accepts private JSONL fixtures through `OCR_GROUPING_REPLAY`. Each row has a `case_id`, `mode`, and ordered `files` with `diff` and `fingerprint`. Supply recorded `proposal` and `alternative` arrays of `{ "label": "...", "files": [0, 1] }` from identical ordered inputs. Without a proposal the test generates synthetic sets up to the file cap for structural checks; these are **not** a reference partition.

```sh
mkdir -p "$PWD/dist/.go-tmp"
GOTMPDIR="$PWD/dist/.go-tmp" \
GIT_CEILING_DIRECTORIES="$PWD/dist${GIT_CEILING_DIRECTORIES:+:$GIT_CEILING_DIRECTORIES}" \
OCR_GROUPING_REPLAY="$PWD/dist/paired.jsonl" GOFLAGS='-run=^TestGroupingReplay$' \
make test PACKAGES=./internal/agent
```

Compare `differingPairs` (file pairs together in only one result) against `totalPairs`, group counts, singleton counts, retained links and context tokens. Stability alone is insufficient: dispatching every file independently is stable too.

Freeze the policy before evaluation. Use previously inspected cases only for diagnostics. On unseen repositories, compare against a simpler baseline across languages, change sizes and models at comparable budgets. Report regressions as well as gains. Repeated paired reviews estimate variability, not generalization. Measure precision, recall, completion, tokens and cross-group reads; score frozen findings separately to estimate judge noise.
