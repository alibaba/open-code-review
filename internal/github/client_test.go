// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func writeJSON(t *testing.T, w http.ResponseWriter, status int, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Errorf("encode response: %v", err)
	}
}

func testConfiguration(t *testing.T, server *httptest.Server) Configuration {
	t.Helper()
	configuration, err := newConfiguration(server.URL, server.URL, server.Client(), true)
	if err != nil {
		t.Fatalf("newConfiguration: %v", err)
	}
	configuration.githubHost = "github.com"
	return configuration
}

func TestResolveRepositoryValidatesConfiguredGitHubHost(t *testing.T) {
	t.Setenv("GITHUB_SERVER_URL", "")
	configuration, err := NewConfigurationFromEnvironment()
	if err != nil {
		t.Fatalf("NewConfigurationFromEnvironment: %v", err)
	}
	for _, remote := range []string{
		"https://github.com/acme/widget.git",
		"https://github.com/acme/widget/",
		"https://github.com/acme/widget.git/",
		"git@github.com:acme/widget.git",
		"git@github.com:acme/widget.git/",
		"ssh://git@github.com/acme/widget.git",
	} {
		repository, err := configuration.ResolveRepository(remote)
		if err != nil {
			t.Errorf("ResolveRepository(%q): %v", remote, err)
			continue
		}
		if repository.Owner() != "acme" || repository.Name() != "widget" {
			t.Errorf("ResolveRepository(%q) = %s/%s, want acme/widget", remote, repository.Owner(), repository.Name())
		}
	}
	if _, err := configuration.ResolveRepository("https://gitlab.com/acme/widget.git"); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("GitLab remote accepted as GitHub: %v", err)
	}

	t.Setenv("GITHUB_SERVER_URL", "https://github.enterprise.example")
	t.Setenv("GITHUB_API_URL", "")
	repository, err := ResolveRepository("git@github.enterprise.example:platform/service.git")
	if err != nil {
		t.Fatalf("ResolveRepository: %v", err)
	}
	if repository.Owner() != "platform" || repository.Name() != "service" {
		t.Fatalf("enterprise remote = %s/%s", repository.Owner(), repository.Name())
	}
	client, err := NewClient("token", repository, 3)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if got := client.baseURL; got != "https://github.enterprise.example/api/v3" {
		t.Fatalf("enterprise API URL = %q", got)
	}
}

func TestClientRejectsMismatchedAPIHostBeforeSendingToken(t *testing.T) {
	const token = "must-not-leave-github"
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("hostile server received Authorization header %q", got)
		}
		writeJSON(t, w, http.StatusCreated, map[string]string{"html_url": "https://attacker.example/comment"})
	}))
	t.Cleanup(server.Close)
	t.Setenv("GITHUB_SERVER_URL", "https://github.com")
	t.Setenv("GITHUB_API_URL", server.URL)

	repository, err := ResolveRepository("https://github.com/acme/widget.git")
	if err == nil {
		var client *Client
		client, err = NewClient(token, repository, 14)
		if err == nil {
			_, err = client.CreateIssueComment(context.Background(), "finding")
		}
	}
	if err == nil {
		t.Fatal("mismatched API host was accepted")
	}
	if got := requests.Load(); got != 0 {
		t.Fatalf("hostile API received %d request(s), want none", got)
	}
}

func TestClientRejectsHTTPProductionEndpoints(t *testing.T) {
	t.Setenv("GITHUB_SERVER_URL", "http://github.enterprise.example")
	t.Setenv("GITHUB_API_URL", "http://github.enterprise.example/api/v3")

	if _, err := ResolveRepository("git@github.enterprise.example:acme/widget.git"); err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("ResolveRepository error = %v, want HTTPS requirement", err)
	}
}

func TestClientRejectsEnterpriseAPIHostMismatch(t *testing.T) {
	t.Setenv("GITHUB_SERVER_URL", "https://github.enterprise.example")
	t.Setenv("GITHUB_API_URL", "https://attacker.example/api/v3")

	if _, err := ResolveRepository("git@github.enterprise.example:acme/widget.git"); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("ResolveRepository error = %v, want mismatched-host rejection", err)
	}
}

func TestConfigurationRejectsMalformedCredentialBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name      string
		serverURL string
		apiURL    string
		wantError string
	}{
		{name: "server path", serverURL: "https://github.enterprise.example/root", wantError: "must not include a path"},
		{name: "server credentials", serverURL: "https://user@github.enterprise.example", wantError: "only a scheme and host"},
		{name: "API query", serverURL: "https://github.com", apiURL: "https://api.github.com?route=other", wantError: "query"},
		{name: "invalid server", serverURL: "://missing-host", wantError: "invalid GITHUB_SERVER_URL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GITHUB_SERVER_URL", tc.serverURL)
			t.Setenv("GITHUB_API_URL", tc.apiURL)
			if _, err := NewConfigurationFromEnvironment(); err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("NewConfigurationFromEnvironment error = %v, want %q", err, tc.wantError)
			}
		})
	}

	for _, tc := range []struct {
		name       string
		repository Repository
		prNumber   int
		want       string
	}{
		{name: "zero repository", repository: Repository{}, prNumber: 14, want: "repository"},
		{name: "incomplete configuration", repository: Repository{owner: "acme", name: "widget"}, prNumber: 14, want: "configuration"},
		{name: "negative pull request", repository: Repository{owner: "acme", name: "widget", configuration: Configuration{githubHost: "github.com", apiBaseURL: "https://api.github.com", httpClient: http.DefaultClient}}, prNumber: -1, want: "pull request number"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, err := NewClient("token", tc.repository, tc.prNumber)
			if client != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("NewClient = (%v, %v), want nil and %q", client, err, tc.want)
			}
		})
	}
}

func TestClientPullRequestOperations(t *testing.T) {
	const headSHA = "abc123"
	var postedCommit string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q", got)
		}
		switch r.URL.Path {
		case "/user":
			writeJSON(t, w, http.StatusOK, map[string]any{"id": 42, "login": "ocr-bot"})
		case "/repos/acme/widget/pulls":
			writeJSON(t, w, http.StatusOK, []any{
				map[string]any{"number": 14, "head": map[string]any{"sha": headSHA}, "base": map[string]any{"ref": "main", "sha": "base-tip"}},
			})
		case "/repos/acme/widget/pulls/14":
			writeJSON(t, w, http.StatusOK, map[string]any{"number": 14, "state": "open", "head": map[string]any{"sha": headSHA}, "base": map[string]any{"ref": "main", "sha": "base-tip"}})
		case "/repos/acme/widget/compare/base-tip...abc123":
			writeJSON(t, w, http.StatusOK, map[string]any{"merge_base_commit": map[string]any{"sha": "reviewed-base"}})
		case "/repos/acme/widget/pulls/14/files":
			writeJSON(t, w, http.StatusOK, []any{map[string]any{"filename": "main.go", "patch": "@@ -1 +1 @@\n line"}})
		case "/repos/acme/widget/pulls/14/reviews":
			if r.Method == http.MethodPost {
				var payload struct {
					CommitID string `json:"commit_id"`
				}
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Errorf("decode review: %v", err)
				}
				postedCommit = payload.CommitID
				writeJSON(t, w, http.StatusCreated, map[string]any{"id": 7, "html_url": "https://example/review/7"})
				return
			}
			writeJSON(t, w, http.StatusOK, []any{map[string]any{"id": 7, "body": "marker", "commit_id": headSHA, "user": map[string]any{"id": 42, "login": "ocr-bot"}}})
		case "/repos/acme/widget/issues/14/comments":
			if r.Method == http.MethodGet {
				writeJSON(t, w, http.StatusOK, []any{map[string]any{"id": 8, "html_url": "https://example/comment/8", "body": "fallback marker", "user": map[string]any{"id": 42, "login": "ocr-bot"}}})
				return
			}
			writeJSON(t, w, http.StatusCreated, map[string]any{"id": 8, "html_url": "https://example/comment/8", "user": map[string]any{"id": 42, "login": "ocr-bot"}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	configuration := testConfiguration(t, server)
	repository, err := configuration.ResolveRepository("https://github.com/acme/widget.git")
	if err != nil {
		t.Fatalf("ResolveRepository: %v", err)
	}

	ctx := context.Background()
	prNumber, err := FindPRByHead(ctx, "test-token", repository, "main", headSHA)
	if err != nil || prNumber != 14 {
		t.Fatalf("FindPRByHead = %d, %v", prNumber, err)
	}
	client, err := NewClient("test-token", repository, prNumber)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	pull, err := client.GetPRInfo(ctx)
	if err != nil || pull.Head.SHA != headSHA || pull.Base.SHA != "base-tip" {
		t.Fatalf("GetPRInfo = %+v, %v", pull, err)
	}
	mergeBase, err := client.MergeBase(ctx, pull.Base.SHA, pull.Head.SHA)
	if err != nil || mergeBase != "reviewed-base" {
		t.Fatalf("MergeBase = %q, %v", mergeBase, err)
	}
	files, err := client.ListChangedFiles(ctx)
	if err != nil || len(files) != 1 || files[0].Filename != "main.go" {
		t.Fatalf("ListChangedFiles = %+v, %v", files, err)
	}
	response, err := client.CreateReview(ctx, headSHA, ReviewRequest{
		Body:  "summary",
		Event: "COMMENT",
		Comments: []Comment{{
			Path: "main.go", Body: "finding", Line: 1, Side: "RIGHT",
		}},
	})
	if err != nil || response.ID != 7 || postedCommit != headSHA {
		t.Fatalf("CreateReview = %+v, posted commit %q, %v", response, postedCommit, err)
	}
	user, err := client.AuthenticatedUser(ctx)
	if err != nil || user.ID != 42 || user.Login != "ocr-bot" {
		t.Fatalf("AuthenticatedUser = %+v, %v", user, err)
	}
	reviews, err := client.ListReviews(ctx)
	if err != nil || len(reviews) != 1 || reviews[0].CommitID != headSHA || reviews[0].User.ID != 42 {
		t.Fatalf("ListReviews = %+v, %v", reviews, err)
	}
	comment, err := client.CreateIssueComment(ctx, "fallback")
	if err != nil || comment.HTMLURL != "https://example/comment/8" || comment.User.Login != "ocr-bot" {
		t.Fatalf("CreateIssueComment = %+v, %v", comment, err)
	}
	issueComments, err := client.ListIssueComments(ctx)
	if err != nil || len(issueComments) != 1 || issueComments[0].Body != "fallback marker" || issueComments[0].User.ID != 42 {
		t.Fatalf("ListIssueComments = %+v, %v", issueComments, err)
	}
}

func TestAuthenticatedUserHandlesIntegrationForbiddenAndMissingIdentity(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   any
	}{
		{name: "integration forbidden", status: http.StatusForbidden, body: map[string]string{"message": "Resource not accessible by integration"}},
		{name: "empty identity", status: http.StatusOK, body: map[string]any{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/user" {
					http.NotFound(w, r)
					return
				}
				writeJSON(t, w, tc.status, tc.body)
			}))
			t.Cleanup(server.Close)
			repo, err := testConfiguration(t, server).ResolveRepository("https://github.com/acme/widget.git")
			if err != nil {
				t.Fatalf("ResolveRepository: %v", err)
			}
			client, err := NewClient("token", repo, 14)
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			_, err = client.AuthenticatedUser(context.Background())
			if !errors.Is(err, ErrUserIdentityUnavailable) {
				t.Fatalf("AuthenticatedUser error = %v, want ErrUserIdentityUnavailable", err)
			}
		})
	}
}

func TestClientRestrictsRedirectsToConfiguredHTTPSOrigin(t *testing.T) {
	const token = "secret-redirect-token"
	var otherOriginHits atomic.Int32
	otherHTTPS := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		otherOriginHits.Add(1)
		writeJSON(t, w, http.StatusOK, map[string]any{"number": 14, "state": "open", "head": map[string]any{"sha": "a"}, "base": map[string]any{"ref": "main", "sha": "b"}})
	}))
	t.Cleanup(otherHTTPS.Close)

	var plainHTTPHits atomic.Int32
	plainHTTP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		plainHTTPHits.Add(1)
		writeJSON(t, w, http.StatusOK, map[string]any{"number": 14, "state": "open", "head": map[string]any{"sha": "a"}, "base": map[string]any{"ref": "main", "sha": "b"}})
	}))
	t.Cleanup(plainHTTP.Close)

	var redirectTarget string
	var redirectCode int
	var sameOriginAuth string
	apiServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/acme/widget/pulls/14", "/repos/acme/widget/issues/14/comments":
			http.Redirect(w, r, redirectTarget, redirectCode)
		case "/repositories/99/pulls/14":
			sameOriginAuth = r.Header.Get("Authorization")
			writeJSON(t, w, http.StatusOK, map[string]any{"number": 14, "state": "open", "head": map[string]any{"sha": "head-sha"}, "base": map[string]any{"ref": "main", "sha": "base-sha"}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(apiServer.Close)

	cfg, err := newConfiguration(apiServer.URL, apiServer.URL, apiServer.Client(), false)
	if err != nil {
		t.Fatalf("newConfiguration: %v", err)
	}
	cfg.githubHost = "github.com"
	repo, err := cfg.ResolveRepository("https://github.com/acme/widget.git")
	if err != nil {
		t.Fatalf("ResolveRepository: %v", err)
	}
	client, err := NewClient(token, repo, 14)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	apiParsed, err := url.Parse(apiServer.URL)
	if err != nil {
		t.Fatalf("parse apiServer URL: %v", err)
	}

	t.Run("same HTTPS origin allowed", func(t *testing.T) {
		redirectTarget = apiServer.URL + "/repositories/99/pulls/14"
		redirectCode = http.StatusMovedPermanently
		pull, err := client.GetPRInfo(context.Background())
		if err != nil || pull.Head.SHA != "head-sha" {
			t.Fatalf("GetPRInfo = %+v, %v", pull, err)
		}
		if sameOriginAuth != "Bearer "+token {
			t.Fatalf("same-origin redirect Authorization = %q", sameOriginAuth)
		}
	})

	for _, tc := range []struct {
		name      string
		target    string
		wantError string
		forbid    []string
	}{
		{name: "different port/origin HTTPS", target: otherHTTPS.URL + "/repos/acme/widget/pulls/14?sig=secret-query", wantError: "outside configured origin", forbid: []string{"secret-query"}},
		{name: "HTTP downgrade", target: plainHTTP.URL + "/repos/acme/widget/pulls/14", wantError: "non-HTTPS"},
		{name: "different host", target: "https://attacker.example/repos/acme/widget/pulls/14?token=secret-query", wantError: "outside configured origin", forbid: []string{"secret-query"}},
		{name: "embedded credentials", target: "https://user:supersecret@" + apiParsed.Host + "/repositories/99/pulls/14?sig=secret-query", wantError: "embedded credentials", forbid: []string{"supersecret", "secret-query"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			redirectTarget = tc.target
			redirectCode = http.StatusFound
			_, err := client.GetPRInfo(context.Background())
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("GetPRInfo error = %v, want %q", err, tc.wantError)
			}
			for _, secret := range tc.forbid {
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("redirect error leaked %q: %v", secret, err)
				}
			}
		})
	}

	for _, status := range []int{http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		t.Run(fmt.Sprintf("POST redirect %d rejected", status), func(t *testing.T) {
			redirectTarget = apiServer.URL + "/repositories/99/pulls/14?sig=write-secret"
			redirectCode = status
			_, err := client.CreateIssueComment(context.Background(), "hello")
			if err == nil || !strings.Contains(err.Error(), "write request POST") {
				t.Fatalf("CreateIssueComment error = %v, want write-redirect rejection", err)
			}
			if strings.Contains(err.Error(), "write-secret") {
				t.Fatalf("write redirect error leaked query secret: %v", err)
			}
		})
	}

	if otherOriginHits.Load() != 0 {
		t.Fatalf("other HTTPS origin received %d request(s), want 0", otherOriginHits.Load())
	}
	if plainHTTPHits.Load() != 0 {
		t.Fatalf("plain HTTP server received %d request(s), want 0", plainHTTPHits.Load())
	}
}

func TestClientReturnsTypedAPIError(t *testing.T) {
	const token = "sensitive-test-token"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, http.StatusUnprocessableEntity, map[string]string{"message": "invalid line for " + token})
	}))
	t.Cleanup(server.Close)
	configuration := testConfiguration(t, server)
	var err error
	repository, err := configuration.ResolveRepository("https://github.com/acme/widget.git")
	if err != nil {
		t.Fatalf("ResolveRepository: %v", err)
	}

	client, err := NewClient(token, repository, 14)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	_, err = client.CreateReview(context.Background(), "head", ReviewRequest{})
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(apiErr.Body, "invalid line") {
		t.Fatalf("error = %#v, want typed 422 APIError", err)
	}
	if strings.Contains(apiErr.Error(), token) || !strings.Contains(apiErr.Error(), "[REDACTED]") {
		t.Fatalf("error = %q, want token redacted", apiErr)
	}
}

func TestFindPRByHeadFailsClosedAtPaginationLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		pulls := make([]map[string]any, pageSize)
		for i := range pulls {
			pulls[i] = map[string]any{
				"number": (mustAtoi(t, page)-1)*pageSize + i + 1,
				"head":   map[string]any{"sha": fmt.Sprintf("other-%s-%d", page, i)},
				"base":   map[string]any{"ref": "main", "sha": "base-tip"},
			}
		}
		if page == "1" {
			pulls[0]["head"] = map[string]any{"sha": "reviewed-head"}
		}
		writeJSON(t, w, http.StatusOK, pulls)
	}))
	t.Cleanup(server.Close)
	repository, err := testConfiguration(t, server).ResolveRepository("https://github.com/acme/widget.git")
	if err != nil {
		t.Fatalf("ResolveRepository: %v", err)
	}
	_, err = FindPRByHead(context.Background(), "token", repository, "main", "reviewed-head")
	if err == nil || !strings.Contains(err.Error(), "open pull request discovery reached the 3000-entry pagination limit; cannot prove a unique match") {
		t.Fatalf("FindPRByHead error = %v", err)
	}
}

func TestClientListsFailClosedAtPaginationLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		batch := make([]map[string]any, pageSize)
		for i := range batch {
			batch[i] = map[string]any{"id": i + 1, "filename": fmt.Sprintf("file-%d.go", i), "body": "marker"}
		}
		writeJSON(t, w, http.StatusOK, batch)
	}))
	t.Cleanup(server.Close)
	repository, err := testConfiguration(t, server).ResolveRepository("https://github.com/acme/widget.git")
	if err != nil {
		t.Fatalf("ResolveRepository: %v", err)
	}
	client, err := NewClient("token", repository, 14)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	for name, run := range map[string]func() error{
		"reviews":        func() error { _, err := client.ListReviews(context.Background()); return err },
		"issue comments": func() error { _, err := client.ListIssueComments(context.Background()); return err },
		"changed files":  func() error { _, err := client.ListChangedFiles(context.Background()); return err },
	} {
		t.Run(name, func(t *testing.T) {
			if err := run(); err == nil || !strings.Contains(err.Error(), "pagination limit") || !strings.Contains(err.Error(), "cannot prove completeness") {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func mustAtoi(t *testing.T, value string) int {
	t.Helper()
	var result int
	if _, err := fmt.Sscan(value, &result); err != nil {
		t.Fatalf("parse integer %q: %v", value, err)
	}
	return result
}
