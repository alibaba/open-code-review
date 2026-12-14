# Unit test audit — 2026-12-14

Baseline: `c1786c22` on macOS arm64, Go 1.27.2. This is a snapshot, not a new coverage policy. The most important gaps are in what tests assert and which tests actually run, not the aggregate number of lines executed.

## Follow-up on the audit branch

The remaining sections describe the original baseline. Three workstreams were implemented after the audit:

- **Reproduced failures:** CodeUp distinguishes a completed, clean review from an incomplete, skipped or unrecognized result, including zero-exit budget exhaustion. CLI help tests restore the parsed flag on the executed command. The original pair now passes in both orders, and the full race suite passes with shuffle seed `20261214`.
- **Mutation checks:** Replaying the original overlay now fails four top-level tests: the real second HTTP turn, both provider slice isolation checks, and the OTLP transport check. The unmodified implementations pass. These probes do not indicate three production bugs.
- **Contracts and runtime:** Updated ACP and webview fixtures, checked the real CLI multi-path preview, and exercised the IDEA parser and serializer descriptors. Git fixtures no longer require a committed checkout or user Git configuration. The ACP process test separates startup from its unchanged six-second exit assertion. Pages tests simulate shader failure and exercise the installation controls, not real GPU rendering. In a local race run the two OTLP groups took 0.10 s and 0.02 s instead of 10.00 s and 30.01 s. These are observations, not timing gates.

The invalid-endpoint cases share one top-level test, and the HTTP base-path check now runs in the routing table. This accounts for the two fewer top-level Go passes. The intermittent Git cleanup and ACP process failures were not independently traced to a specific writer or timeout cause. CI entry points and broad coverage gaps remain outside this follow-up.

## Scope and results

The inventory covers 453 tracked test files (134,139 lines). It includes unit, contract, process and integration tests that share the same runners. The audit combined repository-wide discovery, execution, coverage and skip analysis with targeted source review and fault injection. It was not a line-by-line manual review of every assertion.

| Suite | Files | Local result |
| --- | ---: | --- |
| Root Go | 325 | 3,025 top-level passes, 10 skips under `-race`; 91.2% statement coverage on the successful rerun |
| ACP Go | 60 | 226 top-level passes, 4 skips on the race rerun; 91.6% cross-package statement coverage |
| Shared webview | 4 | 76 Jest tests passed; 17.97% statements, 11.50% branches |
| VS Code | 11 | 219 Jest tests passed; 45.65% statements, 49.59% branches |
| IDEA | 19 | 229 tests passed, none skipped, from Gradle XML results |
| Pages | 20 | 239 Vitest tests passed; jsdom logged a WebGL initialization error |
| OpenCode plugin | 1 | 48 passed, 1 Windows-only skip |
| Launcher, version and GitHub Actions | 8 | All three npm test scripts passed |
| Python | 5 | 294 passed: CodeUp 27, Gerrit 61, GitFlic 14, GitLab 172, PR helper 20 |

Go counts exclude nested subtests. They are not counts of unique behaviors. In addition, the tagged `TestManualE2ERetryReport` passed all three fake-server scenarios, and the opt-in ACP multi-path preview passed against a CLI built from this checkout. No live model calls, external replay data, native Windows/Linux runs or benchmarks were requested. The Linux PTY test requires util-linux `script`. Platform exclusions, opt-in checks and helper processes are not automatically dead tests.

## Fix first

### 1. A successful exit can give a misleading clean review

`examples/codeup_ci/post_review_test.py:79` treats an empty comment list as sufficient evidence for a clean result. `examples/codeup_ci/post_review.py:129` does the same. But a budget-only partial review with some completed work legitimately exits zero (`cmd/opencodereview/review_cmd.go:428`, `cmd/opencodereview/budget_output_test.go:27`).

**Reproduced:** feeding mocked successful subprocess results through `run_ocr_review` and `format_summary_comment` printed the same `No issues found` check mark for `complete`, `partial` with `summary.budget_exceeded=true`, and `skipped`. No comments were posted. This is an observable reporting bug, not just a hypothetical coverage gap.

Add a status-by-findings table. Only call a genuinely completed review clean; preserve incomplete/skipped messages and show available findings without claiming full coverage. Keep the separately supported legacy bare-list format. Use the existing GitLab status cases in `examples/gitlab_ci/post_review_test.py:534` as a comparison.

### 2. Two CLI tests fail in one order

`cmd/opencodereview/parent_cmd_test.go:65` executes `auth login --help` on the shared Cobra tree. Cleanup at line 79 resets arguments, not the parsed help flag. `cmd/opencodereview/auth_cmd_test.go:61` subsequently executes the same command with mutually exclusive flags. Cobra prints help and returns nil before checking the conflict. This is test-process state leakage, not evidence that two separate CLI invocations interfere.

**Reproduced:** the full root race run failed with seed `20261214`; the two-test subset passed in default order and failed with the same seed at `auth_cmd_test.go:72`. ACP passed with that seed. From the checkout root:

```sh
mkdir -p "$PWD/dist/.go-tmp" && (
  export GOTMPDIR="$PWD/dist/.go-tmp"
  export GIT_CEILING_DIRECTORIES="$PWD/dist${GIT_CEILING_DIRECTORIES:+:$GIT_CEILING_DIRECTORIES}"
  GOFLAGS='-shuffle=20261214 -run=^Test(AuthLoginFlagsAreMutuallyExclusive|ParentCommands_KnownSubcommandStillWorks)$' \
    make test PACKAGES=./cmd/opencodereview
)
```

Repeat with `-shuffle=off` as the control. Prefer a fresh command tree per case, or restore both flag values and `Changed` on the command actually executed, including implicit help flags. Assert that the expected subcommand's help was rendered, not just a nil error. Run both orders before enabling a shuffle gate.

### 3. Three regressions survived the affected package suites

One Go build overlay changed three independent behaviors in temporary source copies. Both package build IDs changed. `make test PACKAGES='./cmd/opencodereview ./internal/telemetry'` with that overlay still passed under `-race`, including the tests below. These were deliberate probes, not defects asserted to exist in production. No overlay is needed for normal tests.

| Probe | Why it passed | Regression test to add |
| --- | --- | --- |
| Send only the first tool result on the second `llm test` request (`cmd/opencodereview/llm_cmd.go:134`). | `cmd/opencodereview/llm_cmd_test.go:244` reconstructs the expected turn in the test. The command test at line 278 replaces the real path. The real `runLLMTestWithConfigPath` is at 0% even across packages. | Run the real path against a local HTTP fake. Return repeated and unknown tool calls; inspect the actual second request for exactly one result per ID, preserved metadata and error propagation. |
| Replace both `Models` and `RetryCodes` copies with slice assignments (`cmd/opencodereview/provider_tui.go:1318`). | `cmd/opencodereview/provider_tui_funcs_test.go:241` and line 336 append to a clone and check the original length. Slice headers retain independent lengths even when backing arrays alias. | Overwrite an existing element on each side and assert the other side is unchanged. Retain the reflective field-completeness test; it checks a different property. |
| Route explicit and default gRPC to the HTTP exporter (`internal/telemetry/exporter.go:90`). | `internal/telemetry/exporter_test.go:141` checks non-nil providers, shutdown count and warning text, not the transport. The HTTP base-path test calls the HTTP helper directly. | Exercise the dispatcher against local protocol-specific collectors or spy factories. Check which exporter receives a span and metric, including fallback. Bound shutdown with a context. |

## Gaps in execution and maintenance

### CI does not run every existing suite

| Gap in checked-in workflows | Targeted change |
| --- | --- |
| `.github/workflows/action-contract.yml:65` runs the launcher and six action suites, not `npm run test:update`. Changing only `scripts/version.test.js` does not match its paths. | Add that path and command. Explicitly decide prerelease ordering: `shouldShowUpdateHint('1.8.6-beta.10', '1.8.6-beta.2')` currently returns false. Cover the intended policy before changing it. |
| `.github/workflows/plugin-contract.yml:87` verifies packaging and manifests, not the OpenCode runtime suite. The four Python example suites (274 cases) are also absent from the workflows. | Run `npm ci` and `npm run check` in `plugins/open-code-review/opencode` on relevant changes. Execute each example's `post_review_test.py` separately to avoid module-name collisions. Include producer-side contract changes in the triggers. |
| Linux uses `-race` (`.github/workflows/ci.yml:88`). `internal/mcp/closeall_stress_test.go:110` explicitly skips under both race and Windows. The mixed-fleet case at line 56 skips under race. | Add a small Unix non-race job for these timing contracts; keep race testing elsewhere. The Windows job is not a substitute for Unix shutdown semantics. |
| Root Windows `./...` stops at the ACP module boundary. ACP CI runs in a Linux container. Thirteen Windows-only ACP top-level tests were not built here. | Add a native Windows ACP run for pipe, cancellation and descendant cleanup. The OpenCode Windows shim also needs native execution. |
| `acp/internal/contract/real_cli_test.go:123` skips without `OCR_BINARY`. ACP CI neither supplies it nor triggers on CLI-only changes (`.github/workflows/acp-ci.yml:15`). | Build the root CLI, pass an absolute path and run the no-LLM preview contract on producer and consumer changes. Add an unselected third directory: today an accidental scan of the entire fixture would also find both expected paths. Check the exact set and `will_review`. |

### Coverage is not the same as behavioral protection

The root `make coverage` instruments each package separately. With `GOFLAGS='-coverpkg=./...' make coverage` the total rose from **91.2% to 92.7%** and functions at 0% fell from **29 to 10**. `WithSnapshotStorage` went from 0% to 72.7%, `copySnapshotIndex` to 75%, and `PreviewDiffs` and `UnverifiedParentPaths` to 100%. Do not duplicate callers' tests to fix a reporting artifact. The ACP profile already includes cross-package calls; subprocesses built separately can still be absent from the profile. Keep the current gate and diagnostic totals distinct.

Priority additions after the reproduced failures:

| Path | Missing observable behavior |
| --- | --- |
| `internal/agent/agent.go:1617` and `:1984` | Neither the later-round failure nor the filter request error branch ran in the cross-package profile. Script a successful first round followed by an error. Check that earlier findings survive, the warning is attributed correctly, and failed filtering does not silently discard candidates. |
| `acp/internal/orchestrator/runner.go:136` | The late cancellation branch after stream collection and decoding was not hit. Use a deterministic barrier before the final decision and verify cancellation wins over an otherwise valid result, with one terminal outcome and no duplicate cleanup. |
| `cmd/opencodereview/config_cmd.go:195` | `unsetEffort` stayed at 0%. The help test knows about `effort`, but `config_unset_error_test.go:12` claims coverage of every unset helper while omitting both effort and max tokens. Test set, reload, unset, default resolution, malformed JSON and preservation of unrelated fields. |
| `cmd/opencodereview/provider_cmd.go:19` and `:336` | Both wizard entry points stayed at 0% despite extensive model tests. Exercise cancellation after edits, preset versus custom selection and saved config after reload through an injected wizard runner. Focus/blur loops at `provider_tui_funcs_test.go:459` and `:573` call methods without checking focus. |
| `cmd/opencodereview/session_cmd.go:732` | `describeTarget` stayed at 0%. Render real resume lineage with and without a model/provider transition. Check the parent, direction, missing components and absence of a transition line on unchanged targets. |
| `extensions/frontend/src/webview/configStore.ts:56` | The entire configuration reducer had zero Jest hits. Cover initialization with and without environment checks, retargeting, stale connection results, failed installation and clearing errors. |
| `extensions/vscode/src/extension/providers/ConfigPanelProvider.ts:101` and `SidebarProvider.ts:100` | Both providers and `CommentProvider.ts` had zero Jest hits. Drive messages through a fake host: cancelled deletion must not write, failed writes must not report success, cancellation must not publish a late result, and conflicting edits must not silently apply. |

Jest percentages used `--runInBand --coverage --coverageReporters=json-summary --collectCoverageFrom='src/**/*.{ts,tsx}'` in each extension, including unimported files. They are not browser or IDE coverage. The shared UI and VS Code configurations currently discover only `**/__tests__/**/*.test.ts`; include `.test.tsx` before adding JSX component tests.

### Stale contracts and low-signal tests

- The ACP `realScanJSON` at `acp/internal/contract/real_cli_test.go:105` says `Scan complete.` and omits `tool_calls`. The current zero-finding, no-warning scan path uses `No comments generated. Looks good to me.` and includes `tool_calls` (`cmd/opencodereview/output.go:437`). The webview's `FailedView.test.ts:14` says `partially completed` where `output.go:686` emits `partially complete`. The tests still exercise decoding/rendering; label compatibility samples separately from producer-verified fixtures. Do not make wording a protocol requirement.
- IDEA's `MessageContractTest.kt:33` compares frontend literals to hand-maintained sets, not to the actual Kotlin dispatcher and serializers. Keep the useful parse tests, but derive outbound names from serializers and run representative inbound payloads through the parser so a Kotlin-only change cannot leave the set comparison green.
- `internal/telemetry/events_test.go:83` exercises enabled/disabled events without inspecting exported spans; lines 227–237 call tool output helpers without checking the output. Assert event attributes, disabled-mode silence and the appropriate stream. Keep intentional nil-receiver/no-panic tests separate.
- Pages passed despite a `THREE.WebGLRenderer` failure at `pages/src/components/ColorBends.tsx:199`. `HeroSection.tsx:248` has a fallback boundary. Explicitly test that fallback and the usable page controls, and isolate the graphics dependency in unrelated tests. A jsdom pass is not proof of successful WebGL rendering.
- `cmd/opencodereview/manual_e2e_retry_test.go:10` still describes a pre-implementation harness despite automated end-to-end coverage. The tagged test still works. Retain unique checks or diagnostic value rather than deleting it by age. The Windows comment in `.github/workflows/ci.yml:177` still says 80%; the enforced Linux gate is 90%.

## Stability and cost

- `TestRealBinaryUnreadStdoutExits` first failed with `signal: killed` at `acp/cmd/ocr-acp/stdio_test.go:89`. It passed five isolated race runs (3.88–4.18 seconds), the next full run, coverage and shuffle. The 8-second process deadline includes setup; the 6-second assertion starts at prompt submission. Record phase timestamps and distinguish watchdog cancellation from an unexpected exit before changing thresholds.
- The first root coverage run failed during temporary Git repository cleanup in `TestFileFind_GitRepo_WorkspaceMode`, `TestFileFind_GitRepo_WithRunner` and `TestFileFind_PathWithSubdirectory` (`internal/tool/file_find_test.go:117`). The clean rerun passed. The observed error was `directory not empty` under `.git`, not a failed search assertion. Capture remaining files and process ownership on recurrence; no particular writer was established.
- `TestInitOTLPProviders_InvalidEndpoint` and `TestInitOTLPProviders_ProtocolRouting` took 10.00 and 30.01 seconds in the baseline race run. The gRPC cases target `localhost:0` and shut down with an unbounded background context. Replacing incidental connection waits with local collectors would improve both signal and runtime.

## What to keep

`cmd/opencodereview/workspace_tools_test.go:68` exercises snapshot consistency across tasks; `workspace_resume_e2e_test.go:283` deliberately checks historical checkpoints. These older inputs protect compatibility. Preserve them alongside current-format fixtures. The reflective provider field check at `provider_tui_funcs_test.go:283` and the real HTTP collector at `internal/telemetry/exporter_test.go:251` are good patterns to extend. Prioritize the reproducible false positives and missing CI entry points before raising an aggregate threshold or adding broad snapshot assertions.
