// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
)

// initManifest seeds the run manifest with this run's input identity and
// execution provenance. It is nil-safe (the builder is absent on the delegate
// preview path, which never runs a review) and records the direct parent run for
// a resume. The resolved commit SHAs, source-artifact and config hashes, and
// repository identity are filled by a later phase; the mandatory input.mode is
// set here so the manifest is always constructible.
func (a *Agent) initManifest() {
	b := a.session.Manifest()
	if b == nil {
		return
	}
	if parent := resumedFromSession(a.args.Resume); parent != "" {
		b.SetParentRunID(parent)
	}
	b.SetInput(a.manifestInput())
	b.SetExecution(session.ManifestExecution{
		OCRVersion:            llm.AppVersion,
		Provider:              a.args.Provider,
		Model:                 a.args.Model,
		ConfiguredConcurrency: a.args.MaxConcurrency,
		MaxToolRequestTimes:   a.args.Template.MaxToolRequestTimes,
		RuleConfigSHA256:      a.ruleConfigSHA256(),
		RuntimeConfigSHA256:   a.runtimeConfigSHA256(),
	})
}

// manifestMode maps the review to the manifest input mode. It derives purely
// from From/To/Commit so the value is always one of the three valid input modes
// and stays stable across a resume chain (independent of an explicit ReviewMode
// label). It is also the mode component of every item_id.
func (a *Agent) manifestMode() string {
	return reviewModeString(a.args.From, a.args.To, a.args.Commit)
}

// manifestInput builds the frozen input identity per the input-mode field
// matrix: range carries both requested refs, commit carries only the requested
// head, workspace carries neither.
func (a *Agent) manifestInput() session.ManifestInput {
	in := session.ManifestInput{Mode: a.manifestMode()}
	switch in.Mode {
	case session.InputModeWorkspace:
		in.WorkspaceSnapshot = a.args.WorkspaceSnapshot != nil
	case session.InputModeRange:
		in.RequestedFrom = a.args.From
		in.RequestedHead = a.args.To
	case session.InputModeCommit:
		in.RequestedHead = a.args.Commit
	}
	return in
}

// applyInputIdentity fills the manifest's frozen input identity and repository
// identity, then hands them to the builder through its single setters. It is the
// one authoritative assembly point (called from finalizeManifest, which runs on
// every terminal path): requested refs and mode come from manifestInput, the
// resolved commit endpoints from the git resolution captured in loadDiffs, and
// source_artifact_sha256 from the current selected set — so a skipped or failed
// run still records the real input it was given. Caller ensures b != nil.
func (a *Agent) applyInputIdentity(b *session.ManifestBuilder) {
	in := a.manifestInput()
	in.ResolvedBase = a.inputResolution.ResolvedBase
	in.ResolvedHead = a.inputResolution.ResolvedHead
	in.ExactRange = a.inputResolution.ExactRange
	in.SourceArtifactSHA256 = a.sourceArtifactSHA256()
	b.SetInput(in)

	if id := a.repoRemoteIdentity; id != "" {
		sum := sha256.Sum256([]byte(id))
		b.SetRepository(session.ManifestRepository{IdentitySHA256: hex.EncodeToString(sum[:])})
	}
}

// sourceArtifactSHA256 is the deterministic content identity of this run's
// selected input: for every diff it pairs the content-independent item_id with
// the raw diff fingerprint, sorts by item_id, and folds each field into SHA-256
// with an unambiguous 8-byte big-endian length prefix so no two distinct field
// sequences can collide. The empty selected set yields the canonical empty-input
// digest. It uses the raw fingerprint (not item_id) so a content change to the
// same logical file changes the artifact — exactly what a resume needs to detect
// a moved ref's new input.
//
// Range and commit reviews skip deleted diffs because their comparison endpoints
// already seal the old side: a deletion cannot appear between two fixed commits
// without one of the endpoints changing. Workspace reviews have no such seal, so
// they include deleted diffs in the identity: deleting an otherwise-unchanged
// tracked file changes the review context (an imported symbol can disappear) even
// though the deleted file itself is not dispatched as a review item. Including it
// here makes workspace admission and the persisted identity agree on that input
// change, so a resumed session fails closed instead of silently reviewing a
// different workspace.
//
// Items are deduplicated by item_id (first wins) so the hash denominator matches
// the sealed selected set — RegisterSelected ignores a duplicate item_id, so two
// diffs that normalize to the same (mode, old, new) contribute one selected item
// and must contribute one artifact entry too, keeping the two in lockstep and the
// digest deterministic regardless of diff iteration order.
func (a *Agent) sourceArtifactSHA256() string {
	type pair struct{ id, fingerprint string }
	pairs := make([]pair, 0, len(a.diffs))
	seen := make(map[string]struct{}, len(a.diffs))
	workspace := a.reviewMode() == session.ReviewModeWorkspace
	for _, d := range a.diffs {
		if d.IsDeleted && !workspace {
			continue
		}
		id := a.manifestItemID(d)
		if _, dup := seen[id]; dup {
			continue // first wins, matching RegisterSelected's dedup
		}
		seen[id] = struct{}{}
		pairs = append(pairs, pair{id, reviewItemFingerprint(a.reviewMode(), d)})
	}
	sort.SliceStable(pairs, func(i, j int) bool { return pairs[i].id < pairs[j].id })

	fields := make([]string, 0, len(pairs)*2)
	for _, p := range pairs {
		fields = append(fields, p.id, p.fingerprint)
	}
	return hashFields(fields...)
}

// ruleConfigSHA256 is the deterministic identity of the resolved rule
// configuration this run operates with: the resolver's effective rule-text
// layers (custom > project > global > system, order preserved) plus the applied
// include/exclude file filter. It asks the resolver for its canonical field list
// through an optional interface — a resolver that does not expose one contributes
// only the file filter — and folds everything with the same length-prefixed
// framing as source_artifact, so any change to any layer or filter changes the
// digest. Rule order is significant (first match wins) and never sorted.
func (a *Agent) ruleConfigSHA256() string {
	var fields []string
	if cc, ok := a.args.SystemRule.(interface{ CanonicalConfig() []string }); ok {
		fields = append(fields, cc.CanonicalConfig()...)
	}
	if f := a.args.FileFilter; f != nil {
		for _, inc := range f.Include {
			fields = append(fields, "include", inc)
		}
		for _, exc := range f.Exclude {
			fields = append(fields, "exclude", exc)
		}
	}
	return hashFields(fields...)
}

// runtimeConfigSHA256 is the deterministic identity of the allowlisted, non-secret
// runtime settings: protocol, model, sanitized endpoint host, language, per-request
// timeout, configured concurrency and the aggregate token budget. Every field is
// tagged so structurally different configs cannot collide once length-prefixed. No
// secret ever reaches this hash — RuntimeConfig carries only the credential-free
// host, never the token or full URL.
//
// max_tokens_budget participates because it changes what coverage a run can even
// attempt: two otherwise-identical runs with different budgets are not
// interchangeable when auditing why one stopped short.
func (a *Agent) runtimeConfigSHA256() string {
	r := a.args.RuntimeConfig
	return hashFields(
		"protocol", r.Protocol,
		"model", a.args.Model,
		"host", r.EndpointHost,
		"language", r.Language,
		"timeout", r.Timeout.String(),
		"concurrency", strconv.Itoa(a.args.MaxConcurrency),
		"max_tokens_budget", strconv.FormatInt(a.args.MaxTokensBudget, 10),
	)
}

// hashFields folds a sequence of string fields into one SHA-256 digest, writing an
// unambiguous 8-byte big-endian length prefix before each field so no two distinct
// field sequences can collide at a boundary. The empty sequence yields the
// canonical empty-input SHA-256. Returns the lowercase hex digest.
func hashFields(fields ...string) string {
	h := sha256.New()
	var lenBuf [8]byte
	for _, f := range fields {
		binary.BigEndian.PutUint64(lenBuf[:], uint64(len(f)))
		h.Write(lenBuf[:])
		_, _ = h.Write([]byte(f))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// manifestPaths returns the old/new paths for identity derivation with the
// "/dev/null" sentinel (added/deleted files) collapsed to empty, so it never
// pollutes an item_id or a displayed path.
func manifestPaths(d model.Diff) (oldPath, newPath string) {
	oldPath, newPath = d.OldPath, d.NewPath
	if oldPath == "/dev/null" {
		oldPath = ""
	}
	if newPath == "/dev/null" {
		newPath = ""
	}
	return oldPath, newPath
}

// manifestItemID derives the content-independent item_id for a diff, keyed on
// operation, input mode and the normalized old/new paths. RegisterSelected and
// every Mark* must go through this one helper so a mismatched key can never
// silently no-op a transition.
func (a *Agent) manifestItemID(d model.Diff) string {
	oldPath, newPath := manifestPaths(d)
	return session.ItemID(session.OperationReview, a.manifestMode(), oldPath, newPath)
}

// coverageItem builds the selected-set entry for a diff: the content-independent
// item_id, the display path, the old path only on a rename, and the raw diff
// fingerprint retained for checkpoint cross-referencing.
func (a *Agent) coverageItem(d model.Diff) session.CoverageItem {
	oldPath, newPath := manifestPaths(d)
	item := session.CoverageItem{
		ItemID:      a.manifestItemID(d),
		Path:        effectivePath(d),
		Fingerprint: reviewItemFingerprint(a.reviewMode(), d),
	}
	if oldPath != "" && oldPath != newPath {
		item.OldPath = oldPath
	}
	return item
}

// markCompleted/markReused/markFailed are nil-safe manifest transitions. A
// non-nil error here is an internal invariant violation (a mis-keyed or
// duplicate transition), never an expected outcome, so it is surfaced as a
// warning rather than silently dropped; Finalize's validation is the backstop.
func (a *Agent) markCompleted(d model.Diff) {
	b := a.session.Manifest()
	if b == nil {
		return
	}
	if err := b.MarkCompleted(a.manifestItemID(d)); err != nil {
		a.recordWarning("manifest_error", d.NewPath, err.Error())
	}
}

func (a *Agent) markReused(d model.Diff) {
	b := a.session.Manifest()
	if b == nil {
		return
	}
	if err := b.MarkReused(a.manifestItemID(d)); err != nil {
		a.recordWarning("manifest_error", d.NewPath, err.Error())
	}
}

func (a *Agent) markFailed(d model.Diff, class session.FailureClass, reason string) {
	b := a.session.Manifest()
	if b == nil {
		return
	}
	if err := b.MarkFailed(a.manifestItemID(d), class, reason); err != nil {
		a.recordWarning("manifest_error", d.NewPath, err.Error())
	}
}

// registerCoverage freezes the coverage denominator before any reuse or
// concurrent dispatch: it registers every non-deleted diff as a selected item
// and seals the set. Deleted files are excluded — they are never dispatched, so
// a registered item that never received a Mark* would be swept to a bogus
// failure at Finalize. Nil-safe (no-op without a builder). It returns the first
// registration or seal error so the caller can flag the denominator as
// untrustworthy.
func (a *Agent) registerCoverage(diffs []model.Diff) error {
	b := a.session.Manifest()
	if b == nil {
		return nil
	}
	for _, d := range diffs {
		if d.IsDeleted {
			continue
		}
		if err := b.RegisterSelected(a.coverageItem(d)); err != nil {
			return err
		}
	}
	return b.SealSelected()
}

// registerExclusions records selection exclusions, including deletions.
func (a *Agent) registerExclusions(decisions []fileDecision) error {
	b := a.session.Manifest()
	if b == nil {
		return nil
	}
	var errs []error
	for _, dec := range decisions {
		if dec.selected() {
			continue
		}
		oldPath, newPath := manifestPaths(dec.Diff)
		item := session.ExcludedItem{
			ItemID:        a.manifestItemID(dec.Diff),
			Path:          effectivePath(dec.Diff),
			ExcludeReason: dec.Reason,
		}
		if oldPath != "" && newPath != "" && oldPath != newPath {
			item.OldPath = oldPath
		}
		if err := b.RegisterExcluded(item); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// finalizeManifest freezes the run's coverage builder and stores the immutable
// manifest on the session for persistence and CLI consumption. Nil-safe. A
// construction (validation) failure leaves the stored manifest nil — session_end
// then persists in legacy form — and is returned as a delivery error so the CLI
// cannot report a manifest-enabled review as successful without a valid snapshot.
// Elapsed is measured from the session start so both outlets report the same duration.
func (a *Agent) finalizeManifest() error {
	b := a.session.Manifest()
	if b == nil {
		return nil
	}
	// Freeze the input/repository identity from this run's captured resolution and
	// current selected set before the manifest closes. Done here (not in New) so
	// the git-resolved endpoints and the post-filter source artifact are both
	// available, and so every terminal path records the same identity.
	a.applyInputIdentity(b)
	m, err := b.Finalize(time.Since(a.session.StartTime))
	if err != nil {
		a.recordWarning("manifest_error", "", err.Error())
		return fmt.Errorf("finalize run manifest: %w", err)
	}
	a.session.SetFinalManifest(&m)
	return nil
}

// freezeRetryReport freezes this run's retry report into the session. Every
// terminal path calls it just before finalizeManifest, and the normal path only
// after WaitBackground: a request still in flight is un-finalized, and Freeze
// discards the whole report over one such entry.
//
// A nil report is the ordinary outcome — Freeze withholds one unless something
// retried, failed or was cancelled. An error means the collector's invariants
// were violated, so the report contradicts itself and is published nowhere.
func (a *Agent) freezeRetryReport() {
	if a.args.RetryCollector == nil {
		return
	}
	// The in-memory UUID, not a.SessionID(), which is "" when persistence failed:
	// logical_request_id must stay unique per run, and Freeze rejects an empty
	// run_id.
	rep, err := a.args.RetryCollector.Freeze(a.session.SessionID)
	if err != nil {
		return
	}
	a.session.SetFinalRetryReport(rep)
}
