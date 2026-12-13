// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package knowledge

import (
	"cmp"
	"errors"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// A supplied comment is a source in its own right. Bind it to the inspected
// accepted file or to a separately identified original revision and lines.
func (t Tree) directDiscussionSources(r *rechecker, opts DiscoverOptions, notes []Discussion, result *DiscoveryResult) ([]Fact, error) {
	seen := map[discussionKey]bool{}
	var out []Fact
	for _, d := range notes {
		key := d.editionKey()
		if d.UpdatedAt == "" || seen[key] || discoveryCredential().MatchString(d.Body) {
			continue
		}
		seen[key] = true
		p := cmp.Or(d.Path, opts.discussionFile)
		if !opts.allowed(p) || discoveryKind(p) == "documentation" {
			continue
		}
		var sourceHash string
		var anchor *Citation
		if d.hasSourceAnchor() {
			file := r.atRevision(d.OriginalRevision).file(p)
			sourceHash = file.digest
			line, ok := d.sourceAnchor(file)
			if !ok {
				result.limit("withheld discussion sources whose supplied revision and lines could not be checked")
				result.withholdFilteredEdition(t.Commit, d, opts.discussionFile)
				continue
			}
			anchor = &line
		} else {
			file := r.file(p)
			if d.landing != nil && uniqueLandingLine(file.data, d.landing.Quote) == 0 {
				file = r.atRevision(d.Revision).file(p)
			}
			if file.err != nil && !errors.Is(file.err, errIneligibleFile) {
				return nil, file.err
			}
			sourceHash = file.digest
			if d.landing != nil && file.err != nil && d.landing.OriginalDigest != "" {
				sourceHash = d.landing.OriginalDigest
			} else if file.err != nil || d.landing == nil && len(discoveryExcerpts(file.data, discoverySource{Kind: discoveryKind(p)}, 1000, result, nil)) == 0 {
				result.limit("withheld discussion sources without an admissible implementation at the named file")
				result.withholdFilteredEdition(t.Commit, d, opts.discussionFile)
				continue
			}
		}
		source := discoverySource{Kind: "discussion", Path: d.Path, Revision: d.Revision, Reference: d.ID, URL: d.URL, ObservedAt: d.UpdatedAt}
		excerpts := discoveryExcerpts([]byte(d.Body), source, maxCitationQuote, result, nil)
		if len(excerpts) == 0 {
			// A long single-line comment still has an exact, displayable prefix.
			body := strings.ReplaceAll(d.Body, "\r\n", "\n")
			line := 0
			for text := range strings.SplitSeq(body, "\n") {
				line++
				if strings.TrimSpace(text) == "" {
					continue
				}
				n := min(len(text), maxCitationQuote)
				for n < len(text) && !utf8.RuneStart(text[n]) {
					n--
				}
				source.StartLine, source.Text, source.digest = line, text[:n], Digest([]byte(body))
				excerpts = append(excerpts, source)
				break
			}
		}
		f := Fact{Category: CategoryDiscussionSource, Authority: AuthorityHistorical, Origin: "discovery", Revision: t.Commit,
			Source: p, Scope: p, SourceHash: sourceHash, ObservedAt: d.UpdatedAt, ExpiresAt: d.ExpiresAt, DiscussionBody: d.Body, DiscussionAnchor: anchor}
		for _, e := range excerpts {
			c := Citation{Kind: "discussion", Path: d.Path, Revision: d.Revision, Reference: d.ID, URL: d.URL,
				ObservedAt: d.UpdatedAt, Digest: e.digest, Quote: e.Text, StartLine: e.StartLine, EndLine: e.StartLine + strings.Count(e.Text, "\n"), Landing: d.landing, ReplySource: d.reviewReplySource()}
			if checkSupplemental(c) == nil {
				f.Citations = append(f.Citations, c)
			}
		}
		if len(f.Citations) != 0 {
			out = append(out, f)
		}
	}
	return out, nil
}

func (f Fact) discussionRef() string {
	if f.Category == CategoryDiscussionSource && len(f.Citations) != 0 {
		return f.Citations[0].Reference
	}
	return ""
}

func discussionSourceID(ref string) string {
	return Digest([]byte(CategoryDiscussionSource + "\x00" + ref))
}

func exactDiscussionScope(file string) string {
	return Digest([]byte("discussion-file\x00" + file))
}

type discussionNoticeKind uint8

const (
	_ discussionNoticeKind = iota
	noticeUnavailable
	noticeExpiry
)

// A deadline belongs to the exact imported version, not to every use of the
// same PR comment ID before and after a correction.
func discussionExpiryID(c Citation) string {
	stamp := c.ObservedAt
	if at, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
		stamp = at.UTC().Format(time.RFC3339Nano)
	}
	return Digest([]byte(strings.Join([]string{"discussion-expiry", c.Reference, c.Path, c.Revision, c.URL, stamp, c.Digest}, "\x00")))
}

func earlierExpiry(current, supplied string) string {
	if supplied == "" {
		return current
	}
	until, err := time.Parse(time.RFC3339Nano, supplied)
	if err != nil {
		return current
	}
	at, err := time.Parse(time.RFC3339Nano, current)
	if current == "" || err == nil && until.Before(at) {
		return until.UTC().Format(time.RFC3339Nano)
	}
	return current
}

func (r *rechecker) atRevision(commit string) *rechecker {
	if !r.tree.Workspace && r.tree.Commit == commit {
		return r
	}
	if r.origins == nil {
		r.origins = map[string]*rechecker{}
	}
	if origin := r.origins[commit]; origin != nil {
		return origin
	}
	tree := r.tree
	tree.Commit, tree.Workspace = commit, false
	origin := newRechecker(r.ctx, tree)
	origin.origins, origin.blobs = r.origins, r.blobs
	r.origins[commit] = origin
	return origin
}

// DiscussionWitnesses contains actual, independently read code for a review.
// These lines can establish the implementation only, never the agreement.
func (f Fact) DiscussionWitnesses() []Citation {
	if len(f.ScopeWitnesses) == 0 {
		return nil
	}
	rec := f.promptRecord()
	if !rec.fitsPrompt() {
		return nil
	}
	return rec.ScopeWitnesses
}

func preferDiscussionWitnesses(a, b Checked) bool {
	if a.Status != StatusDiscussionSource || b.Status != StatusDiscussionSource || a.Revision != b.Revision {
		return false
	}
	count := func(f Fact) int {
		n := 0
		for _, c := range f.ScopeWitnesses {
			if c.Symbol != "" {
				n++
			}
		}
		return n
	}
	return count(a.Fact) > count(b.Fact)
}

func (r *rechecker) checkDiscussionSource(c Checked) Checked {
	ref := c.discussionRef()
	if ref == "" || c.Scope != c.Source || c.Claim != "" || c.Authority != AuthorityHistorical || c.ObservedAt == "" || !r.observedBy(c.ObservedAt) {
		c.Detail = "discussion source lacks a dated, exact file binding"
		return c
	}
	body := strings.ReplaceAll(c.DiscussionBody, "\r\n", "\n")
	digest := Digest([]byte(body))
	lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	for _, note := range c.Citations {
		if note.Kind != "discussion" || note.Reference != ref || note.ObservedAt != c.ObservedAt || note.Path != "" && note.Path != c.Scope ||
			note.Revision != "" && !r.ancestor(note.Revision) || checkSupplemental(note) != nil ||
			note.Digest != digest || note.EndLine > len(lines) || !strings.HasPrefix(strings.Join(lines[note.StartLine-1:note.EndLine], "\n"), note.Quote) {
			c.Detail = "invalid discussion source provenance"
			return c
		}
	}
	if c.DiscussionAnchor != nil {
		return r.checkAnchoredDiscussion(c)
	}
	if note := c.Citations[0]; note.Landing != nil && !r.landingVisible(note) {
		c.Status, c.Detail = StatusHistorical, "verified original discussion of an accepted review; its code location is historical"
		return c
	}
	file := r.file(c.Scope)
	if file.digest != c.SourceHash {
		original := r.atRevision(c.Revision).file(c.Scope)
		if original.digest != c.SourceHash || !sameDiscussionFile(c.Scope, original, file) {
			c.Status, c.Detail = StatusChanged, "discussion's original file entry is no longer identifiable"
			return c
		}
	}
	c.Fact = r.discussionAtHead(c.Fact)
	if file.err != nil || len(c.ScopeWitnesses) == 0 {
		c.Status, c.Detail = StatusChanged, "discussion's accepted file changed"
		return c
	}
	if note := c.Citations[0]; note.Landing != nil {
		l := note.Landing
		start := uniqueLandingLine(file.data, l.Quote)
		if witness, err := file.cite(c.Scope, r.tree.Commit, start, start+l.OriginalEnd-l.OriginalStart); err == nil {
			if r.tree.Workspace {
				witness.Revision = ""
			}
			c.historyWitness, c.historySide = &witness, "right"
		}
	}
	c.Status, c.Detail = StatusDiscussionSource, "dated original discussion; independently check its scope and current behavior"
	return c
}

func (r *rechecker) checkAnchoredDiscussion(c Checked) Checked {
	a := *c.DiscussionAnchor
	fileOnly := a.Kind == "file"
	original := Discussion{Path: a.Path, OriginalRevision: a.Revision, StartLine: a.StartLine, EndLine: a.EndLine, SourceQuote: a.Quote}
	if a.Path != c.Scope || !original.hasSourceAnchor() || !fileOnly && a.Quote == "" {
		c.Detail = "discussion's original code location is invalid"
		return c
	}
	before := r.atRevision(a.Revision).file(a.Path)
	verified, ok := original.sourceAnchor(before)
	if !ok || before.digest != c.SourceHash || verified != a {
		c.Detail = "discussion's original code no longer matches its stored revision and lines"
		return c
	}
	if !r.ancestor(a.Revision) && r.atRevision(c.Revision).projectDiscussionAnchor(a, before) == nil {
		c.Detail = "discussion's original version is outside the current history and its code did not land"
		return c
	}
	c.historyWitness, c.historySide = r.projectDiscussionAnchor(a, before), "right"
	accepted := r
	if r.reviewBase != "" {
		accepted = r.atRevision(r.reviewBase)
		baseWitness := accepted.projectDiscussionAnchor(a, before)
		if c.historyWitness == nil && baseWitness != nil {
			c.historyWitness, c.historySide, c.historyOnly = baseWitness, "left", true
		}
		c.historyOnly = c.historyOnly || baseWitness == nil
	}
	if fileOnly && c.historyWitness == nil {
		// Once this review's source commit landed, an independently
		// identifiable file can still carry its file-level discussion.
		if accepted.ancestor(a.Revision) && sameDiscussionFile(a.Path, before, r.file(a.Path)) {
			revision := r.tree.Commit
			if r.tree.Workspace {
				revision = ""
			}
			c.historyWitness = &Citation{Kind: "file", Path: a.Path, Revision: revision}
		}
	}
	if c.historyWitness == nil {
		c.Status, c.Detail = StatusChanged, "discussion's original code could not be located in the reviewed or accepted version"
		if accepted.ancestor(a.Revision) {
			c.Status, c.Detail = StatusHistorical, "verified original discussion in accepted history; its code location is historical"
		}
		return c
	}
	if fileOnly {
		c.historyOnly = true
		c.Status, c.Detail = StatusDiscussionSource, "dated file-level review of the identified implementation; verify its applicability in current code"
		return c
	}
	c.ScopeWitnesses = []Citation{*c.historyWitness}
	if c.historySide == "right" {
		c.ScopeWitnesses = append(c.ScopeWitnesses, r.discussionNamedWitnesses(c.Fact)...)
	}
	c.Status, c.Detail = StatusDiscussionSource, "dated original discussion with checked code location; independently check its applicability"
	return c
}

func (r *rechecker) projectDiscussionAnchor(anchor Citation, before *checkedFile) *Citation {
	file := r.file(anchor.Path)
	revision := r.tree.Commit
	if r.tree.Workspace {
		revision = ""
	}
	if anchor.Kind == "file" {
		if file.err != nil || file.digest != before.digest {
			return nil
		}
		return &Citation{Kind: "file", Path: anchor.Path, Revision: revision, Digest: file.digest}
	}
	if file.err != nil || file.digest != before.digest && !usableLandingQuote(anchor.Quote) {
		return nil
	}
	start, end, _, err := r.projectReplyLines(anchor.Path, anchor.Revision, anchor.StartLine, anchor.EndLine, before, file)
	if err != nil || start == 0 {
		return nil
	}
	witness, err := file.cite(anchor.Path, revision, start, end)
	if err != nil || witness.Quote != anchor.Quote {
		return nil
	}
	return &witness
}

func (r *rechecker) discussionAtHead(f Fact) Fact {
	f.contextStatus, f.ScopeWitnesses = StatusDiscussionSource, nil
	file := r.file(f.Scope)
	if file.err != nil {
		return f
	}
	if file.scopeWitnesses == nil {
		file.scopeWitnesses = file.excerpts(f.Scope, r.tree.Commit, 1000)
	}
	if len(file.scopeWitnesses) > 0 {
		f.ScopeWitnesses = slices.Concat(file.scopeWitnesses, r.discussionNamedWitnesses(f))
	}
	return f
}

var discussionDeclaration = lazyRegexp(`^(?:(?:export|default|public|pub|async|private|protected|static|abstract|final|internal|sealed|override)\s+)*(?:def|func|function|fn|fun|class|struct|interface|trait|enum|type|const|let|var|val|module)\s+[\pL_$][\pL\pN_$]*`)
var discussionConfigKey = lazyRegexp(`^["']?([\pL_][\pL\pN_.-]*)["']?\s*[:=]`)

// A shared named entry can establish that this is still the discussed file.
// Boilerplate, a common return value or a comment cannot establish continuity.
func sameDiscussionFile(p string, before, after *checkedFile) bool {
	if before.err != nil || after.err != nil {
		return false
	}
	if before.digest == after.digest {
		return true
	}
	if old, current := before.goDoc(), after.goDoc(); old != nil && current != nil {
		for name, decl := range old.anchors {
			if decl.digest != "" && current.anchors[name].digest != "" {
				return true
			}
		}
		return false
	}
	pattern := discussionDeclaration
	if discoveryKind(p) == "config" {
		pattern = discussionConfigKey
	}
	matcher := pattern()
	entries := func(text string) map[string]int {
		names := map[string]int{}
		for line := range strings.SplitSeq(text, "\n") {
			if name := matcher.FindString(strings.TrimSpace(line)); name != "" {
				names[name]++
			}
		}
		return names
	}
	newEntries := entries(after.text)
	for key, count := range entries(before.text) {
		if count == 1 && newEntries[key] == 1 {
			return true
		}
	}
	return false
}

type discussionEdition struct {
	date                                       time.Time
	digest, scope, path, expiry, revision, url string
	ambiguous                                  bool
	origins                                    []string
	landing                                    DiscussionLanding
	anchor                                     Citation
}
type discussionEditions struct {
	latest      map[string]discussionEdition
	unavailable map[string]map[string]time.Time
}

func (r *rechecker) discussionEditions(facts []Fact) discussionEditions {
	ed := discussionEditions{latest: map[string]discussionEdition{}, unavailable: map[string]map[string]time.Time{}}
	latest := ed.latest
	var candidates []int
	revisions := make(map[string]bool)
	for i, f := range facts {
		if f.discussionNotice != 0 {
			when, err := time.Parse(time.RFC3339Nano, f.ObservedAt)
			if err != nil || !r.ancestor(f.Revision) {
				continue
			}
			if f.discussionNotice == noticeExpiry {
				latest[f.ID] = discussionEdition{expiry: earlierExpiry(latest[f.ID].expiry, f.ObservedAt)}
			} else if r.observedBy(f.ObservedAt) {
				scopes := ed.unavailable[f.ID]
				if scopes == nil {
					scopes = map[string]time.Time{}
					ed.unavailable[f.ID] = scopes
				}
				if when.After(scopes[f.editionScopeDigest]) {
					scopes[f.editionScopeDigest] = when
				}
			}
			continue
		}
		if f.discussionRef() == "" || !r.observedBy(f.ObservedAt) || !r.ancestor(f.Revision) {
			continue
		}
		c := f.Citations[0]
		if c.Landing != nil && !r.observedBy(c.Landing.MergedAt) {
			continue
		}
		if _, known := r.reachable[c.Revision]; !known && validOID(c.Revision) {
			revisions[c.Revision] = true
		}
		candidates = append(candidates, i)
	}
	r.confirmAncestors(revisions)
	accepted := candidates[:0]
	for _, i := range candidates {
		f := facts[i]
		c := f.Citations[0]
		if c.Revision != "" && !r.ancestor(c.Revision) {
			continue
		}
		when, err := time.Parse(time.RFC3339Nano, f.ObservedAt)
		if err != nil {
			continue
		}
		id := discussionSourceID(c.Reference)
		edition, ok := latest[id]
		if !ok || when.After(edition.date) || when.Equal(edition.date) && edition.landing.OriginalRevision == "" && c.Landing != nil {
			edition = discussionEdition{date: when, digest: c.Digest, scope: f.Scope, path: c.Path, expiry: f.ExpiresAt, revision: c.Revision, url: c.URL, landing: c.Landing.value()}
		}
		if when.Equal(edition.date) && f.DiscussionAnchor != nil && edition.anchor.Revision == "" {
			edition.anchor = *f.DiscussionAnchor
		}
		latest[id] = edition
		accepted = append(accepted, i)
	}
	for _, i := range accepted {
		f := facts[i]
		c := f.Citations[0]
		id := discussionSourceID(c.Reference)
		edition := latest[id]
		when, _ := time.Parse(time.RFC3339Nano, f.ObservedAt)
		if !when.Equal(edition.date) {
			continue
		}
		if edition.digest != c.Digest || edition.scope != f.Scope || edition.path != c.Path || edition.expiry != f.ExpiresAt || c.URL != edition.url ||
			f.DiscussionAnchor != nil && *f.DiscussionAnchor != edition.anchor ||
			!matchesDiscussionOrigin(edition.revision, edition.landing, c.Revision, c.Landing) {
			edition.ambiguous = true
		}
		if edition.revision == "" && edition.anchor.Revision == "" && !edition.ambiguous {
			// Without a cited Git revision, keep the earliest actual binding
			// on each accepted history. A repeated import does not reassign
			// an unchanged old discussion to a replacement subsystem.
			if !slices.ContainsFunc(edition.origins, func(old string) bool {
				return old == f.Revision || r.atRevision(f.Revision).ancestor(old)
			}) {
				edition.origins = slices.DeleteFunc(edition.origins, func(old string) bool { return r.atRevision(old).ancestor(f.Revision) })
				edition.origins = append(edition.origins, f.Revision)
			}
		}
		latest[id] = edition
	}
	return ed
}

func (ed discussionEditions) withheld(f Fact, c Citation, when time.Time) bool {
	scopes := ed.unavailable[discussionSourceID(c.Reference)]
	if len(scopes) == 0 {
		return false
	}
	file, scope := c.Path, c.Path
	if file == "" {
		file, scope = f.Source, f.Scope
	}
	withdrawn := func(scope string) bool {
		at, ok := scopes[scope]
		return ok && !when.After(at)
	}
	if withdrawn("") || withdrawn(exactDiscussionScope(file)) {
		return true
	}
	for validPath(scope) {
		if withdrawn(Digest([]byte(scope))) {
			return true
		}
		scope = path.Dir(scope)
	}
	return false
}

func (ed discussionEditions) withCitedExpiry(f Fact) Fact {
	for _, c := range f.Citations {
		if c.Kind == "discussion" && f.Category != CategoryDiscussionSource {
			f.ExpiresAt = earlierExpiry(f.ExpiresAt, ed.latest[discussionExpiryID(c)].expiry)
		}
	}
	return f
}

func (ed discussionEditions) admits(f Fact) bool {
	v, ok := ed.latest[discussionSourceID(f.discussionRef())]
	if !ok || len(f.Citations) == 0 {
		return false
	}
	when, _ := time.Parse(time.RFC3339Nano, f.ObservedAt)
	c := f.Citations[0]
	return !v.ambiguous && !ed.withheld(f, c, when) && when.Equal(v.date) && c.Digest == v.digest && f.Scope == v.scope && f.ExpiresAt == v.expiry &&
		v.revision == c.Revision && v.landing == c.Landing.value() &&
		(v.anchor.Revision != "" && f.DiscussionAnchor != nil && *f.DiscussionAnchor == v.anchor ||
			v.anchor.Revision == "" && (v.revision != "" || slices.Contains(v.origins, f.Revision)))
}

func (ed discussionEditions) obsolete(f Fact) bool {
	return slices.ContainsFunc(f.Citations, func(c Citation) bool {
		if c.Kind != "discussion" {
			return false
		}
		v, ok := ed.latest[discussionSourceID(c.Reference)]
		when, _ := time.Parse(time.RFC3339Nano, c.ObservedAt)
		return ed.withheld(f, c, when) || ok && (v.ambiguous || !when.Equal(v.date) || c.Digest != v.digest || c.Path != "" && c.Path != v.scope)
	})
}

func suppressInactiveDiscussions(checked []Checked) {
	inactive := map[string]bool{}
	for _, c := range checked {
		if ref := c.discussionRef(); ref != "" && c.Status != StatusDiscussionSource && c.Status != StatusHistorical {
			inactive[ref] = true
		}
	}
	for i := range checked {
		c := &checked[i]
		if c.Category != CategoryDiscussionSource && slices.ContainsFunc(c.Citations, func(v Citation) bool { return v.Kind == "discussion" && inactive[v.Reference] }) {
			c.Status, c.Detail = StatusSuperseded, "cited discussion is no longer active"
		}
	}
}
