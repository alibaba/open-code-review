// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package ghpost

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/alibaba/open-code-review/internal/github"
	"github.com/alibaba/open-code-review/internal/model"
)

type rewriteTransport struct {
	target *url.URL
	base   http.RoundTripper
}

func (t rewriteTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.URL.Scheme = t.target.Scheme
	clone.URL.Host = t.target.Host
	clone.Host = t.target.Host
	return t.base.RoundTrip(clone)
}

type postedReview struct {
	CommitID string      `json:"commit_id"`
	Body     string      `json:"body"`
	User     github.User `json:"-"`
	Comments []struct {
		Path      string `json:"path"`
		Body      string `json:"body"`
		Line      int    `json:"line"`
		Side      string `json:"side"`
		StartLine int    `json:"start_line"`
		StartSide string `json:"start_side"`
	} `json:"comments"`
}

type storedIssueComment struct {
	Body string
	User github.User
}

type postServerState struct {
	mu               sync.Mutex
	headSHA          string
	baseRef          string
	extraPRs         []map[string]any
	authUser         github.User
	authUserStatus   int
	baseSHAForCall   func(int) string
	mergeBaseForCall func(int) string
	patch            string
	compareCalls     int
	prCalls          int
	reviewPosts      []postedReview
	existingReviews  []postedReview
	issueBodies      []string
	existingComments []storedIssueComment
	issuePosts       []string
	failReviewPost   int
	reviewPostStatus int
	acceptFailedPost bool
}

var (
	defaultPublisherUser = github.User{ID: 42, Login: "ocr-bot"}
	otherGitHubUser      = github.User{ID: 99, Login: "other-reviewer"}
)

func newPostServer(t *testing.T, state *postServerState) *httptest.Server {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		defer state.mu.Unlock()
		write := func(status int, value any) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			if err := json.NewEncoder(w).Encode(value); err != nil {
				t.Errorf("encode response: %v", err)
			}
		}
		publisherUser := state.authUser
		if publisherUser.ID == 0 && publisherUser.Login == "" {
			publisherUser = defaultPublisherUser
		}
		switch {
		case r.URL.Path == "/user" && r.Method == http.MethodGet:
			if state.authUserStatus != 0 {
				write(state.authUserStatus, map[string]string{"message": "Resource not accessible by integration"})
				return
			}
			write(http.StatusOK, map[string]any{"id": publisherUser.ID, "login": publisherUser.Login})
		case r.URL.Path == "/repos/acme/widget/pulls":
			pulls := []any{map[string]any{
				"number": 14,
				"state":  "open",
				"head":   map[string]any{"sha": state.headSHA},
				"base":   map[string]any{"ref": state.baseRef, "sha": "base-tip"},
			}}
			for _, extra := range state.extraPRs {
				pulls = append(pulls, extra)
			}
			write(http.StatusOK, pulls)
		case r.URL.Path == "/repos/acme/widget/pulls/14":
			state.prCalls++
			baseSHA := "base-tip"
			if state.baseSHAForCall != nil {
				baseSHA = state.baseSHAForCall(state.prCalls)
			}
			write(http.StatusOK, map[string]any{
				"number": 14,
				"state":  "open",
				"head":   map[string]any{"sha": state.headSHA},
				"base":   map[string]any{"ref": state.baseRef, "sha": baseSHA},
			})
		case strings.HasPrefix(r.URL.Path, "/repos/acme/widget/compare/"):
			state.compareCalls++
			mergeBase := "reviewed-base"
			if state.mergeBaseForCall != nil {
				mergeBase = state.mergeBaseForCall(state.compareCalls)
			}
			write(http.StatusOK, map[string]any{"merge_base_commit": map[string]any{"sha": mergeBase}})
		case r.URL.Path == "/repos/acme/widget/pulls/14/files":
			write(http.StatusOK, []any{map[string]any{"filename": "main.go", "patch": state.patch}})
		case r.URL.Path == "/repos/acme/widget/pulls/14/reviews" && r.Method == http.MethodGet:
			allReviews := make([]postedReview, 0, len(state.existingReviews)+len(state.reviewPosts))
			allReviews = append(allReviews, state.existingReviews...)
			allReviews = append(allReviews, state.reviewPosts...)
			reviews := make([]map[string]any, len(allReviews))
			for i, review := range allReviews {
				commitID := review.CommitID
				if commitID == "" {
					commitID = state.headSHA
				}
				user := review.User
				if user.ID == 0 && user.Login == "" {
					user = publisherUser
				}
				reviews[i] = map[string]any{
					"id":        i + 1,
					"body":      review.Body,
					"commit_id": commitID,
					"user":      map[string]any{"id": user.ID, "login": user.Login},
				}
			}
			write(http.StatusOK, reviews)
		case r.URL.Path == "/repos/acme/widget/pulls/14/reviews" && r.Method == http.MethodPost:
			var payload postedReview
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode review: %v", err)
			}
			payload.User = publisherUser
			if state.failReviewPost > 0 && len(state.reviewPosts)+1 == state.failReviewPost {
				write(http.StatusUnprocessableEntity, map[string]string{"message": "inline rejected"})
				return
			}
			if state.reviewPostStatus != 0 {
				if state.acceptFailedPost {
					state.reviewPosts = append(state.reviewPosts, payload)
				}
				write(state.reviewPostStatus, map[string]string{"message": "ambiguous response"})
				return
			}
			state.reviewPosts = append(state.reviewPosts, payload)
			write(http.StatusCreated, map[string]any{
				"id":       len(state.reviewPosts),
				"html_url": "https://example/review",
				"user":     map[string]any{"id": publisherUser.ID, "login": publisherUser.Login},
			})
		case r.URL.Path == "/repos/acme/widget/issues/14/comments" && r.Method == http.MethodGet:
			allComments := make([]storedIssueComment, 0, len(state.existingComments)+len(state.issueBodies))
			allComments = append(allComments, state.existingComments...)
			for _, body := range state.issueBodies {
				allComments = append(allComments, storedIssueComment{Body: body, User: publisherUser})
			}
			comments := make([]map[string]any, len(allComments))
			for i, comment := range allComments {
				comments[i] = map[string]any{
					"id":       i + 1,
					"body":     comment.Body,
					"html_url": fmt.Sprintf("https://example/comment/%d", i+1),
					"user":     map[string]any{"id": comment.User.ID, "login": comment.User.Login},
				}
			}
			write(http.StatusOK, comments)
		case r.URL.Path == "/repos/acme/widget/issues/14/comments" && r.Method == http.MethodPost:
			var payload struct {
				Body string `json:"body"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode issue comment: %v", err)
			}
			state.issuePosts = append(state.issuePosts, payload.Body)
			state.issueBodies = append(state.issueBodies, payload.Body)
			write(http.StatusCreated, map[string]any{
				"id":       len(state.issueBodies),
				"html_url": "https://example/comment/new",
				"user":     map[string]any{"id": publisherUser.ID, "login": publisherUser.Login},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse server URL: %v", err)
	}
	previous := http.DefaultTransport
	http.DefaultTransport = rewriteTransport{target: target, base: server.Client().Transport}
	t.Cleanup(func() { http.DefaultTransport = previous })
	t.Setenv("GITHUB_SERVER_URL", "")
	t.Setenv("GITHUB_API_URL", "")
	return server
}

func newPostRepo(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		command := exec.Command("git", append([]string{"-C", dir}, args...)...)
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	run("init")
	run("-c", "user.name=OCR Test", "-c", "user.email=ocr@example.com", "commit", "--allow-empty", "-m", "initial")
	run("branch", "-M", "main")
	run("branch", "master")
	run("remote", "add", "origin", "https://github.com/acme/widget.git")
	run("update-ref", "refs/remotes/origin/master", "HEAD")
	return dir, run("rev-parse", "HEAD")
}

func defaultPostState(headSHA string) *postServerState {
	return &postServerState{
		headSHA: headSHA,
		baseRef: "master",
		patch:   "@@ -1,1 +1,2 @@\n context\n+added",
	}
}

func postTarget(repoDir, headSHA string) Target {
	return Target{RepoDir: repoDir, BaseBranch: "master", ResolvedBase: "reviewed-base", ResolvedHead: headSHA}
}

// The posting fixtures use line 2 for resolved new-side findings and line 1
// for comments whose legacy checkpoint has no side provenance.
func testFindings(comments []model.LlmComment) []Finding {
	findings := make([]Finding, len(comments))
	for i, comment := range comments {
		side := SideUnknown
		if comment.StartLine == 2 {
			side = SideNew
		}
		findings[i] = Finding{Comment: comment, Side: side}
	}
	return findings
}

func TestCanonicalCommentsStabilizeMarkersAndBatches(t *testing.T) {
	comments := []model.LlmComment{
		{Path: "z.go", StartLine: 9, EndLine: 9, Content: "last", Category: "bug"},
		{Path: "a.go", StartLine: 2, EndLine: 2, Content: "second", Severity: "high"},
		{Path: "a.go", StartLine: 1, EndLine: 1, Content: "first", SuggestionCode: "fixed"},
	}
	original := slices.Clone(comments)
	reversed := slices.Clone(comments)
	slices.Reverse(reversed)
	first := canonicalComments(comments)
	second := canonicalComments(reversed)
	if !slices.Equal(first, second) {
		t.Fatalf("canonical order differs: %#v != %#v", first, second)
	}
	if !slices.Equal(comments, original) {
		t.Fatalf("canonicalComments mutated input: %#v", comments)
	}
	target := Target{ResolvedBase: "base-a", ResolvedHead: "head"}
	id1 := reviewRunID("acme", "widget", 14, "master", target, testFindings(first))
	id2 := reviewRunID("acme", "widget", 14, "master", target, testFindings(second))
	if id1 != id2 {
		t.Fatalf("stable IDs differ: %q != %q", id1, id2)
	}
	withDifferentSide := testFindings(first)
	withDifferentSide[0].Side = SideOld
	if changed := reviewRunID("acme", "widget", 14, "master", target, withDifferentSide); changed == id1 {
		t.Fatal("source side did not affect marker identity")
	}
	target.ResolvedBase = "base-b"
	if changed := reviewRunID("acme", "widget", 14, "master", target, testFindings(first)); changed == id1 {
		t.Fatal("resolved base did not affect marker identity")
	}
}

func TestPostRestoredFindingUsesRightOnlyInventory(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	newPostServer(t, state)
	raw, err := json.Marshal(model.LlmComment{Path: "main.go", StartLine: 2, EndLine: 2, Content: "restored", Category: "bug", Severity: "high"})
	if err != nil {
		t.Fatalf("marshal comment: %v", err)
	}
	var restored model.LlmComment
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatalf("unmarshal comment: %v", err)
	}
	result, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings([]model.LlmComment{restored}), Options{Token: "token"})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if result.InlineComments != 1 || result.SummaryComments != 0 || len(state.reviewPosts) != 1 {
		t.Fatalf("result = %+v, reviews = %d", result, len(state.reviewPosts))
	}
	comment := state.reviewPosts[0].Comments[0]
	if comment.Line != 2 || comment.Side != "RIGHT" || !strings.HasPrefix(comment.Body, "![bug · high]") {
		t.Fatalf("posted comment = %+v", comment)
	}
}

func TestPostRoutesUnknownSideToSummary(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	newPostServer(t, state)
	result, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings([]model.LlmComment{{Path: "main.go", StartLine: 1, EndLine: 1, Content: "ambiguous"}}), Options{Token: "token"})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if result.InlineComments != 0 || result.SummaryComments != 1 || len(state.reviewPosts) != 0 || len(state.issuePosts) != 1 {
		t.Fatalf("result = %+v, reviews = %d, summaries = %d", result, len(state.reviewPosts), len(state.issuePosts))
	}
	if !strings.Contains(state.issuePosts[0], "line side provenance is unavailable") {
		t.Fatalf("summary = %q", state.issuePosts[0])
	}
}

func TestPostUsesExplicitNewSideInsideOverlappingNumericRanges(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	newPostServer(t, state)
	finding := Finding{
		Comment: model.LlmComment{Path: "main.go", StartLine: 1, EndLine: 1, Content: "new-side context"},
		Side:    SideNew,
	}
	result, err := Post(context.Background(), postTarget(repoDir, headSHA), []Finding{finding}, Options{Token: "token"})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if result.InlineComments != 1 || result.SummaryComments != 0 || len(state.reviewPosts) != 1 {
		t.Fatalf("result = %+v, reviews = %d", result, len(state.reviewPosts))
	}
}

func TestPostIncludesMixedSummaryFindingInReviewBody(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	newPostServer(t, state)
	comments := []model.LlmComment{
		{Path: "main.go", StartLine: 1, EndLine: 1, Content: "ambiguous"},
		{Path: "main.go", StartLine: 2, EndLine: 2, Content: "inline"},
	}
	result, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings(comments), Options{Token: "token"})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if result.InlineComments != 1 || result.SummaryComments != 1 || len(state.reviewPosts) != 1 || len(state.issuePosts) != 0 {
		t.Fatalf("result = %+v, reviews = %d, issue comments = %d", result, len(state.reviewPosts), len(state.issuePosts))
	}
	body := state.reviewPosts[0].Body
	for _, want := range []string{
		"2 comment(s) generated.",
		"Inline findings: 1",
		"Summary-only findings: 1",
		"line side provenance is unavailable",
		"ambiguous",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("review summary missing %q: %q", want, body)
		}
	}
}

func TestPostVerifiesMergeBaseBeforeEveryReviewWrite(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	state.mergeBaseForCall = func(call int) string {
		if call >= 4 {
			return "changed-base"
		}
		return "reviewed-base"
	}
	newPostServer(t, state)
	comments := make([]model.LlmComment, 51)
	for i := range comments {
		comments[i] = model.LlmComment{Path: "main.go", StartLine: 2, EndLine: 2, Content: fmt.Sprintf("finding-%02d", i)}
	}
	_, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings(comments), Options{Token: "token"})
	if err == nil || !strings.Contains(err.Error(), "PR merge-base changed") {
		t.Fatalf("Post error = %v", err)
	}
	if len(state.reviewPosts) != 1 {
		t.Fatalf("review posts = %d, want first batch only", len(state.reviewPosts))
	}
}

func TestPostAllowsBaseTipChangeWhenMergeBaseIsStable(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	state.baseSHAForCall = func(call int) string { return fmt.Sprintf("base-tip-%d", call) }
	newPostServer(t, state)
	if _, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings([]model.LlmComment{{Path: "main.go", StartLine: 2, EndLine: 2, Content: "finding"}}), Options{Token: "token"}); err != nil {
		t.Fatalf("Post: %v", err)
	}
	if len(state.reviewPosts) != 1 {
		t.Fatalf("review posts = %d", len(state.reviewPosts))
	}
}

func TestPostVerifiesMergeBaseBeforeSummaryWrite(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	state.mergeBaseForCall = func(call int) string {
		if call >= 3 {
			return "changed-base"
		}
		return "reviewed-base"
	}
	newPostServer(t, state)
	_, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings([]model.LlmComment{{Path: "main.go", StartLine: 1, EndLine: 1, Content: "summary"}}), Options{Token: "token"})
	if err == nil || !strings.Contains(err.Error(), "PR merge-base changed") {
		t.Fatalf("Post error = %v", err)
	}
	if len(state.issuePosts) != 0 {
		t.Fatalf("issue posts = %d", len(state.issuePosts))
	}
}

func TestPostVerifiesMergeBaseBeforeFallbackWrite(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	state.failReviewPost = 2
	state.mergeBaseForCall = func(call int) string {
		if call >= 5 {
			return "changed-base"
		}
		return "reviewed-base"
	}
	newPostServer(t, state)
	comments := make([]model.LlmComment, 51)
	for i := range comments {
		comments[i] = model.LlmComment{Path: "main.go", StartLine: 2, EndLine: 2, Content: fmt.Sprintf("finding-%02d", i)}
	}
	_, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings(comments), Options{Token: "token"})
	if err == nil || !strings.Contains(err.Error(), "PR merge-base changed") {
		t.Fatalf("Post error = %v", err)
	}
	if len(state.reviewPosts) != 1 || len(state.issuePosts) != 0 {
		t.Fatalf("review posts = %d, issue posts = %d", len(state.reviewPosts), len(state.issuePosts))
	}
}

func TestPostResumesExistingFallbackWithoutRetryingInline(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	comments := []model.LlmComment{{Path: "main.go", StartLine: 2, EndLine: 2, Content: "finding"}}
	canonical := canonicalComments(comments)
	runID := reviewRunID("acme", "widget", 14, "master", postTarget(repoDir, headSHA), testFindings(canonical))
	state.issueBodies = []string{postingMarker(runID, "fallback-0", 0) + "\nexisting"}
	newPostServer(t, state)
	result, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings(comments), Options{Token: "token"})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if len(state.reviewPosts) != 0 || len(state.issuePosts) != 0 || result.SummaryComments != 1 {
		t.Fatalf("result = %+v, review posts = %d, issue posts = %d", result, len(state.reviewPosts), len(state.issuePosts))
	}
}

func TestPostResumesRemainingFallbackWithoutRetryingInline(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	comments := make([]model.LlmComment, 0, 52)
	comments = append(comments, model.LlmComment{
		Path: "main.go", StartLine: 1, EndLine: 1, Content: "ambiguous-summary",
	})
	for i := 0; i < 51; i++ {
		comments = append(comments, model.LlmComment{
			Path: "main.go", StartLine: 2, EndLine: 2, Content: fmt.Sprintf("finding-%02d", i),
		})
	}
	canonical := canonicalComments(comments)
	runID := reviewRunID("acme", "widget", 14, "master", postTarget(repoDir, headSHA), testFindings(canonical))
	state.existingReviews = []postedReview{{
		CommitID: headSHA,
		Body:     postingMarker(runID, "review", 0) + "\nexisting batch 0",
		User:     defaultPublisherUser,
	}}
	state.issueBodies = []string{postingMarker(runID, "fallback-remaining-1", 0) + "\nexisting"}
	newPostServer(t, state)

	result, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings(comments), Options{Token: "token"})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if result.InlineComments != 50 || result.SummaryComments != 2 || len(state.reviewPosts) != 0 || len(state.issuePosts) != 0 {
		t.Fatalf("result = %+v, review posts = %d, issue posts = %d", result, len(state.reviewPosts), len(state.issuePosts))
	}
}

func TestPostRepairsPartialFallbackAndKeepsGlobalCounts(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	comments := make([]model.LlmComment, 51)
	for i := range comments {
		comments[i] = model.LlmComment{Path: "main.go", StartLine: 2, EndLine: 2, Content: fmt.Sprintf("finding-%02d", i)}
	}
	canonical := canonicalComments(comments)
	runID := reviewRunID("acme", "widget", 14, "master", postTarget(repoDir, headSHA), testFindings(canonical))
	state.issueBodies = []string{postingMarker(runID, "fallback-0", 1) + "\nexisting second batch"}
	newPostServer(t, state)
	result, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings(comments), Options{Token: "token"})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if len(state.reviewPosts) != 0 || len(state.issuePosts) != 1 || result.SummaryComments != 51 {
		t.Fatalf("result = %+v, review posts = %d, issue posts = %d", result, len(state.reviewPosts), len(state.issuePosts))
	}
	if !strings.Contains(state.issuePosts[0], "51 comment(s) generated.") || !strings.Contains(state.issuePosts[0], "Summary-only findings: 51") {
		t.Fatalf("summary = %q", state.issuePosts[0])
	}
}

func TestPostFallbackHeaderUsesGlobalCounts(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	state.failReviewPost = 2
	newPostServer(t, state)
	comments := make([]model.LlmComment, 60)
	for i := range comments {
		comments[i] = model.LlmComment{Path: "main.go", StartLine: 2, EndLine: 2, Content: fmt.Sprintf("finding-%02d", i)}
	}
	_, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings(comments), Options{Token: "token"})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if len(state.issuePosts) != 1 {
		t.Fatalf("issue posts = %d", len(state.issuePosts))
	}
	body := state.issuePosts[0]
	for _, want := range []string{"60 comment(s) generated.", "Inline findings: 50", "Summary-only findings: 10"} {
		if !strings.Contains(body, want) {
			t.Fatalf("summary missing %q: %q", want, body)
		}
	}
}

func TestPostLaterFallbackDoesNotRepeatEmbeddedSummaryFindings(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	state.failReviewPost = 2
	newPostServer(t, state)
	comments := make([]model.LlmComment, 0, 52)
	comments = append(comments, model.LlmComment{
		Path: "main.go", StartLine: 1, EndLine: 1, Content: "ambiguous-summary",
	})
	for i := 0; i < 51; i++ {
		comments = append(comments, model.LlmComment{
			Path: "main.go", StartLine: 2, EndLine: 2, Content: fmt.Sprintf("finding-%02d", i),
		})
	}

	result, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings(comments), Options{Token: "token"})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if result.InlineComments != 50 || result.SummaryComments != 2 || len(state.reviewPosts) != 1 || len(state.issuePosts) != 1 {
		t.Fatalf("result = %+v, review posts = %d, issue posts = %d", result, len(state.reviewPosts), len(state.issuePosts))
	}
	if !strings.Contains(state.reviewPosts[0].Body, "ambiguous-summary") {
		t.Fatalf("review body does not contain embedded summary finding: %q", state.reviewPosts[0].Body)
	}
	fallback := state.issuePosts[0]
	if !strings.Contains(fallback, "-fallback-remaining-1-0 -->") {
		t.Fatalf("fallback does not use remaining-only marker: %q", fallback)
	}
	if strings.Contains(fallback, "ambiguous-summary") {
		t.Fatalf("fallback repeats embedded summary finding: %q", fallback)
	}
	for _, want := range []string{
		"52 comment(s) generated.",
		"Inline findings: 50",
		"Summary-only findings: 2",
		"finding-50",
	} {
		if !strings.Contains(fallback, want) {
			t.Fatalf("fallback missing %q: %q", want, fallback)
		}
	}
}

func TestPostPublishesSummaryContinuationsBeforeLaterFallback(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	state.failReviewPost = 2
	newPostServer(t, state)
	comments := make([]model.LlmComment, 0, 102)
	for i := 0; i < 51; i++ {
		comments = append(comments, model.LlmComment{
			Path: "main.go", StartLine: 1, EndLine: 1, Content: fmt.Sprintf("summary-%02d", i),
		})
	}
	for i := 0; i < 51; i++ {
		comments = append(comments, model.LlmComment{
			Path: "main.go", StartLine: 2, EndLine: 2, Content: fmt.Sprintf("finding-%02d", i),
		})
	}

	result, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings(comments), Options{Token: "token"})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if result.InlineComments != 50 || result.SummaryComments != 52 || len(state.reviewPosts) != 1 || len(state.issuePosts) != 2 {
		t.Fatalf("result = %+v, review posts = %d, issue posts = %d", result, len(state.reviewPosts), len(state.issuePosts))
	}
	delivered := state.reviewPosts[0].Body + "\n" + strings.Join(state.issuePosts, "\n")
	for i := 0; i < 51; i++ {
		finding := fmt.Sprintf("summary-%02d", i)
		if count := strings.Count(delivered, finding); count != 1 {
			t.Fatalf("%q delivered %d times, want exactly once", finding, count)
		}
	}
	fallback := state.issuePosts[1]
	if strings.Contains(fallback, "summary-") || !strings.Contains(fallback, "finding-50") {
		t.Fatalf("fallback = %q", fallback)
	}
}

func TestPostReconcilesAcceptedAmbiguousReviewWrite(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	state.reviewPostStatus = http.StatusInternalServerError
	state.acceptFailedPost = true
	newPostServer(t, state)
	result, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings([]model.LlmComment{{Path: "main.go", StartLine: 2, EndLine: 2, Content: "finding"}}), Options{Token: "token"})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if result.InlineComments != 1 || len(state.reviewPosts) != 1 || len(state.issuePosts) != 0 {
		t.Fatalf("result = %+v, review posts = %d, issue posts = %d", result, len(state.reviewPosts), len(state.issuePosts))
	}
}

func TestPostRefusesFallbackWhileReviewWriteIsUnknown(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	state.reviewPostStatus = http.StatusInternalServerError
	newPostServer(t, state)
	_, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings([]model.LlmComment{{Path: "main.go", StartLine: 2, EndLine: 2, Content: "finding"}}), Options{Token: "token"})
	if err == nil || !strings.Contains(err.Error(), "outcome remains unknown") {
		t.Fatalf("Post error = %v", err)
	}
	if len(state.issuePosts) != 0 {
		t.Fatalf("issue posts = %d, want fail-closed without fallback", len(state.issuePosts))
	}
}

func TestResolveBaseBranchResolvesLocalRemoteAndSymbolicRefs(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	for ref, want := range map[string]struct {
		fullRef string
		branch  string
	}{
		"HEAD":          {fullRef: "refs/heads/main", branch: "main"},
		"master":        {fullRef: "refs/heads/master", branch: "master"},
		"origin/master": {fullRef: "refs/remotes/origin/master", branch: "master"},
	} {
		gotFull, gotBranch, err := ResolveBaseRef(repoDir, ref)
		if err != nil || gotFull != want.fullRef || gotBranch != want.branch {
			t.Fatalf("ResolveBaseRef(%q) = (%q, %q, %v); want (%q, %q)", ref, gotFull, gotBranch, err, want.fullRef, want.branch)
		}
	}

	// Overlapping remote names configured directly in git config must fail
	// closed rather than guessing which remote owns the tracking ref.
	runGit("remote", "add", "team", "https://github.com/acme/widget.git")
	runGit("config", "remote.team/upstream.url", "https://github.com/acme/widget.git")
	runGit("update-ref", "refs/remotes/team/upstream/main", headSHA)
	if _, _, err := ResolveBaseRef(repoDir, "refs/remotes/team/upstream/main"); err == nil || !strings.Contains(err.Error(), "ambiguously matches") {
		t.Fatalf("ResolveBaseRef overlapping remotes error = %v, want ambiguity error", err)
	}
	runGit("update-ref", "refs/remotes/unconfigured/main", headSHA)
	if _, _, err := ResolveBaseRef(repoDir, "refs/remotes/unconfigured/main"); err == nil || !strings.Contains(err.Error(), "does not match any configured Git remote") {
		t.Fatalf("ResolveBaseRef unconfigured remote error = %v, want unconfigured remote error", err)
	}

	if _, err := ResolveBaseBranch(repoDir, headSHA); err == nil {
		t.Fatal("raw commit SHA was accepted as a base branch")
	}
	runGit("checkout", "--detach", headSHA)
	if _, err := ResolveBaseBranch(repoDir, "HEAD"); err == nil {
		t.Fatal("detached HEAD was accepted as a base branch")
	}
}

func TestPostUsesCapturedBaseBranchEvenAfterHEADMoves(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	capturedBase, err := ResolveBaseBranch(repoDir, "HEAD")
	if err != nil || capturedBase != "main" {
		t.Fatalf("ResolveBaseBranch(HEAD) = %q, %v; want main", capturedBase, err)
	}
	// Move HEAD to a different branch pointing at the same commit before delivery.
	cmd := exec.Command("git", "-C", repoDir, "checkout", "master")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git checkout master: %v\n%s", err, out)
	}

	state := defaultPostState(headSHA)
	state.baseRef = "main"
	state.extraPRs = []map[string]any{{
		"number": 99,
		"state":  "open",
		"head":   map[string]any{"sha": headSHA},
		"base":   map[string]any{"ref": "master", "sha": "base-tip"},
	}}
	newPostServer(t, state)

	target := Target{
		RepoDir:      repoDir,
		BaseBranch:   capturedBase,
		ResolvedBase: "reviewed-base",
		ResolvedHead: headSHA,
	}
	result, err := Post(context.Background(), target, testFindings([]model.LlmComment{{Path: "main.go", StartLine: 2, EndLine: 2, Content: "finding"}}), Options{Token: "token"})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if result.PullRequestNumber != 14 || len(state.reviewPosts) != 1 {
		t.Fatalf("result = %+v, reviews = %d; want PR #14 with 1 review", result, len(state.reviewPosts))
	}
}

func TestPostIgnoresMarkersQuotedByAnotherUser(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	comments := []model.LlmComment{
		{Path: "main.go", StartLine: 2, EndLine: 2, Content: "inline finding"},
	}
	canonical := canonicalComments(comments)
	runID := reviewRunID("acme", "widget", 14, "master", postTarget(repoDir, headSHA), testFindings(canonical))

	state.existingReviews = []postedReview{
		{CommitID: headSHA, Body: postingMarker(runID, "review", 0) + "\nspoofed by another user", User: otherGitHubUser},
		{CommitID: headSHA, Body: "> " + postingMarker(runID, "review", 0) + "\nquoted by publisher", User: defaultPublisherUser},
	}
	state.existingComments = []storedIssueComment{
		{Body: postingMarker(runID, "fallback-0", 0) + "\nspoofed fallback", User: otherGitHubUser},
	}
	newPostServer(t, state)

	result, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings(comments), Options{Token: "token"})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if result.InlineComments != 1 || len(state.reviewPosts) != 1 || len(state.issuePosts) != 0 {
		t.Fatalf("result = %+v, review posts = %d, issue posts = %d; want real inline review posted", result, len(state.reviewPosts), len(state.issuePosts))
	}
}

func TestPostErrorsWhenExistingBatchPublisherCannotBeConfirmed(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	comments := []model.LlmComment{{Path: "main.go", StartLine: 2, EndLine: 2, Content: "finding"}}
	canonical := canonicalComments(comments)
	runID := reviewRunID("acme", "widget", 14, "master", postTarget(repoDir, headSHA), testFindings(canonical))

	t.Run("unverified inline batch on integration token", func(t *testing.T) {
		state := defaultPostState(headSHA)
		state.authUserStatus = http.StatusForbidden
		state.existingReviews = []postedReview{{
			CommitID: headSHA,
			Body:     postingMarker(runID, "review", 0) + "\npreviously posted or spoofed",
			User:     otherGitHubUser,
		}}
		newPostServer(t, state)

		_, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings(comments), Options{Token: "token"})
		if err == nil || !strings.Contains(err.Error(), "cannot confirm publisher") {
			t.Fatalf("Post error = %v, want unconfirmed publisher error", err)
		}
		if len(state.reviewPosts) != 0 {
			t.Fatalf("review posts = %d, want 0", len(state.reviewPosts))
		}
	})

	t.Run("unverified fallback batch on integration token", func(t *testing.T) {
		state := defaultPostState(headSHA)
		state.authUserStatus = http.StatusForbidden
		state.existingComments = []storedIssueComment{{
			Body: postingMarker(runID, "fallback-0", 0) + "\npreviously posted or spoofed",
			User: otherGitHubUser,
		}}
		newPostServer(t, state)

		_, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings(comments), Options{Token: "token"})
		if err == nil || !strings.Contains(err.Error(), "cannot confirm publisher") {
			t.Fatalf("Post error = %v, want unconfirmed publisher error", err)
		}
		if len(state.reviewPosts) != 0 || len(state.issuePosts) != 0 {
			t.Fatalf("posts = (%d reviews, %d issues), want none", len(state.reviewPosts), len(state.issuePosts))
		}
	})
}

func TestPostSucceedsOnFreshPRWhenUserEndpointReturnsForbidden(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	state := defaultPostState(headSHA)
	state.authUserStatus = http.StatusForbidden
	newPostServer(t, state)

	comments := make([]model.LlmComment, 51)
	for i := range comments {
		comments[i] = model.LlmComment{Path: "main.go", StartLine: 2, EndLine: 2, Content: fmt.Sprintf("finding-%02d", i)}
	}
	result, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings(comments), Options{Token: "token"})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if result.InlineComments != 51 || len(state.reviewPosts) != 2 {
		t.Fatalf("result = %+v, review posts = %d", result, len(state.reviewPosts))
	}
}

func TestPostErrorsWhenResumingRemainingFallbackWithoutConfirmedPrecedingBatch(t *testing.T) {
	repoDir, headSHA := newPostRepo(t)
	comments := make([]model.LlmComment, 0, 52)
	comments = append(comments, model.LlmComment{
		Path: "main.go", StartLine: 1, EndLine: 1, Content: "ambiguous-summary",
	})
	for i := 0; i < 51; i++ {
		comments = append(comments, model.LlmComment{
			Path: "main.go", StartLine: 2, EndLine: 2, Content: fmt.Sprintf("finding-%02d", i),
		})
	}
	canonical := canonicalComments(comments)
	runID := reviewRunID("acme", "widget", 14, "master", postTarget(repoDir, headSHA), testFindings(canonical))

	for _, tc := range []struct {
		name            string
		existingReviews []postedReview
	}{
		{name: "missing preceding inline batch"},
		{name: "preceding batch authored by another user", existingReviews: []postedReview{{
			CommitID: headSHA,
			Body:     postingMarker(runID, "review", 0) + "\nspoofed",
			User:     otherGitHubUser,
		}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := defaultPostState(headSHA)
			state.existingReviews = tc.existingReviews
			state.issueBodies = []string{postingMarker(runID, "fallback-remaining-1", 0) + "\nexisting"}
			newPostServer(t, state)

			_, err := Post(context.Background(), postTarget(repoDir, headSHA), testFindings(comments), Options{Token: "token"})
			if err == nil || !strings.Contains(err.Error(), "preceding inline review batch 0 was not confirmed") {
				t.Fatalf("Post error = %v, want unconfirmed preceding batch error", err)
			}
			if len(state.reviewPosts) != 0 || len(state.issuePosts) != 0 {
				t.Fatalf("posts = (%d reviews, %d issues), want none", len(state.reviewPosts), len(state.issuePosts))
			}
		})
	}
}
