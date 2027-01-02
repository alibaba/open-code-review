// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestHeaderTransport(t *testing.T) {
	headers := map[string]string{
		"Authorization": "Bearer test-token",
		"X-Custom":      "custom-value",
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q, want %q", got, "Bearer test-token")
		}
		if got := r.Header.Get("X-Custom"); got != "custom-value" {
			t.Errorf("X-Custom = %q, want %q", got, "custom-value")
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	parsedOrigin, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatalf("parse origin URL: %v", err)
	}
	transport := &headerTransport{
		base:         http.DefaultTransport,
		headers:      headers,
		serverName:   "test-server",
		originScheme: parsedOrigin.Scheme,
		originHost:   parsedOrigin.Host,
	}

	client := &http.Client{Transport: transport}
	resp, err := client.Get(ts.URL)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
}

func TestHeaderTransport_EmptyOriginFailsClosed(t *testing.T) {
	target, err := url.Parse("https://example.com/mcp")
	if err != nil {
		t.Fatalf("parse target URL: %v", err)
	}
	tr := &headerTransport{}
	if tr.sameOrigin(target) {
		t.Errorf("sameOrigin with empty origin returned true, want false")
	}
}

func TestHeaderTransport_DropsHeadersOnCrossOriginRedirect(t *testing.T) {
	var leakedAuth, leakedCustom string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leakedAuth = r.Header.Get("Authorization")
		leakedCustom = r.Header.Get("X-Custom")
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("origin did not receive Authorization header")
		}
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer origin.Close()

	parsedOrigin, err := url.Parse(origin.URL)
	if err != nil {
		t.Fatalf("parse origin URL: %v", err)
	}

	transport := &headerTransport{
		base:         http.DefaultTransport,
		headers:      map[string]string{"Authorization": "Bearer test-token", "X-Custom": "secret"},
		serverName:   "test-server",
		originScheme: parsedOrigin.Scheme,
		originHost:   parsedOrigin.Host,
	}
	client := &http.Client{Transport: transport}
	resp, err := client.Get(origin.URL)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	resp.Body.Close()

	if leakedAuth != "" || leakedCustom != "" {
		t.Errorf("cross-origin redirect leaked headers: Authorization=%q X-Custom=%q", leakedAuth, leakedCustom)
	}
}

func TestHeaderTransport_SameOriginDefaultPorts(t *testing.T) {
	tests := []struct {
		name   string
		origin string
		target string
		want   bool
	}{
		{"https implicit vs explicit 443", "https://example.com/mcp", "https://example.com:443/mcp/v2", true},
		{"http implicit vs explicit 80", "http://example.com/mcp", "http://example.com:80/mcp/v2", true},
		{"https ipv6 implicit vs explicit 443", "https://[::1]/mcp", "https://[::1]:443/mcp/v2", true},
		{"case insensitive host and scheme", "HTTPS://Example.COM/mcp", "https://example.com:443/mcp/v2", true},
		{"non-default port mismatch", "https://example.com/mcp", "https://example.com:8443/mcp", false},
		{"scheme mismatch with port 443", "https://example.com/mcp", "http://example.com:443/mcp", false},
		{"different host", "https://example.com/mcp", "https://other.example.com/mcp", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			originURL, err := url.Parse(tc.origin)
			if err != nil {
				t.Fatalf("parse origin: %v", err)
			}
			targetURL, err := url.Parse(tc.target)
			if err != nil {
				t.Fatalf("parse target: %v", err)
			}
			tr := &headerTransport{
				originScheme: originURL.Scheme,
				originHost:   originURL.Host,
			}
			if got := tr.sameOrigin(targetURL); got != tc.want {
				t.Errorf("sameOrigin(%q -> %q) = %v, want %v", tc.origin, tc.target, got, tc.want)
			}
		})
	}
}

func TestNewRemoteClient_InvalidURL(t *testing.T) {
	_, err := NewRemoteClient(context.Background(), "bad-srv", "http://[::1]:badport/mcp", nil, "v0.0.1-test")
	if err == nil {
		t.Fatal("expected error for invalid URL, got nil")
	}
	if !strings.Contains(err.Error(), "parse remote MCP server") {
		t.Errorf("error = %q, want mention of 'parse remote MCP server'", err.Error())
	}

	for _, raw := range []string{"some-path", "/relative/mcp", "https://"} {
		_, err := NewRemoteClient(context.Background(), "bad-srv", raw, nil, "v0.0.1-test")
		if err == nil {
			t.Fatalf("expected error for non-absolute URL %q, got nil", raw)
		}
		if !strings.Contains(err.Error(), "must be an absolute URL with scheme and host") {
			t.Errorf("url %q error = %q, want mention of 'must be an absolute URL with scheme and host'", raw, err.Error())
		}
	}

	for _, raw := range []string{"ftp://example.com/mcp", "file:///tmp/mcp"} {
		_, err := NewRemoteClient(context.Background(), "bad-srv", raw, nil, "v0.0.1-test")
		if err == nil {
			t.Fatalf("expected error for unsupported scheme URL %q, got nil", raw)
		}
		if !strings.Contains(err.Error(), "URL scheme must be http or https") {
			t.Errorf("url %q error = %q, want mention of 'URL scheme must be http or https'", raw, err.Error())
		}
	}
}

func TestHeaderTransport_401(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer ts.Close()

	transport := &headerTransport{
		base:       http.DefaultTransport,
		headers:    map[string]string{"Authorization": "Bearer bad-token"},
		serverName: "auth-server",
	}
	client := &http.Client{Transport: transport}
	_, err := client.Get(ts.URL)
	if err == nil {
		t.Fatal("expected error for 401, got nil")
	}
	if got := err.Error(); !strings.Contains(got, "401 Unauthorized") || !strings.Contains(got, "auth-server") {
		t.Errorf("error = %q, want mention of 401 and server name", got)
	}
}

func TestHeaderTransport_403(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer ts.Close()

	transport := &headerTransport{
		base:       http.DefaultTransport,
		headers:    map[string]string{"Authorization": "Bearer limited-token"},
		serverName: "perm-server",
	}
	client := &http.Client{Transport: transport}
	_, err := client.Get(ts.URL)
	if err == nil {
		t.Fatal("expected error for 403, got nil")
	}
	if got := err.Error(); !strings.Contains(got, "403 Forbidden") || !strings.Contains(got, "perm-server") {
		t.Errorf("error = %q, want mention of 403 and server name", got)
	}
}

func TestNewRemoteClient_HeaderExpandsToEmpty(t *testing.T) {
	t.Setenv("OCR_TEST_EMPTY_VAR", "")

	_, err := NewRemoteClient(
		context.Background(),
		"test-srv",
		"http://localhost:9999/mcp",
		map[string]string{"Authorization": "$OCR_TEST_EMPTY_VAR"},
		"v0.0.1-test",
	)
	if err == nil {
		t.Fatal("expected error when header expands to empty, got nil")
	}
	if !strings.Contains(err.Error(), "expanded to empty") {
		t.Errorf("error = %q, want mention of 'expanded to empty'", err.Error())
	}
	if !strings.Contains(err.Error(), "Authorization") {
		t.Errorf("error = %q, want mention of header name 'Authorization'", err.Error())
	}
}

// TestNewRemoteClient_ConnectFailure exercises the success path of header
// expansion (non-empty value) plus HTTP client / transport construction, then
// the connect-failure return when the endpoint refuses the connection.
func TestNewRemoteClient_ConnectFailure(t *testing.T) {
	t.Setenv("OCR_TEST_TOKEN", "secret-value")

	_, err := NewRemoteClient(
		context.Background(),
		"test-srv",
		// Port 1 is reserved and refuses connections immediately.
		"http://127.0.0.1:1/mcp",
		map[string]string{"Authorization": "Bearer $OCR_TEST_TOKEN"},
		"v0.0.1-test",
	)
	if err == nil {
		t.Fatal("expected error when the endpoint refuses the connection, got nil")
	}
	if !strings.Contains(err.Error(), "connect to remote MCP server") {
		t.Errorf("error = %q, want mention of 'connect to remote MCP server'", err.Error())
	}
}

func TestNewRemoteClient_HeaderExpandsUnsetVar(t *testing.T) {
	t.Setenv("OCR_TEST_UNSET_MARKER", "")
	// Ensure the variable is truly unset (Setenv("", "") sets it to empty;
	// os.Expand with os.Getenv returns "" for both unset and empty).
	// The point: $OCR_TEST_NONEXISTENT_VAR_XYZ is never set.

	_, err := NewRemoteClient(
		context.Background(),
		"test-srv",
		"http://localhost:9999/mcp",
		map[string]string{"X-Token": "$OCR_TEST_NONEXISTENT_VAR_XYZ"},
		"v0.0.1-test",
	)
	if err == nil {
		t.Fatal("expected error when header references unset env var, got nil")
	}
	if !strings.Contains(err.Error(), "expanded to empty") {
		t.Errorf("error = %q, want mention of 'expanded to empty'", err.Error())
	}
	if !strings.Contains(err.Error(), "X-Token") {
		t.Errorf("error = %q, want mention of header name 'X-Token'", err.Error())
	}
}

func TestContentToText_SingleText(t *testing.T) {
	contents := []mcp.Content{
		&mcp.TextContent{Text: "hello"},
	}
	got := contentToText(contents)
	if got != "hello" {
		t.Errorf("contentToText() = %q, want %q", got, "hello")
	}
}

func TestContentToText_MultipleText(t *testing.T) {
	contents := []mcp.Content{
		&mcp.TextContent{Text: "line1"},
		&mcp.TextContent{Text: "line2"},
	}
	got := contentToText(contents)
	want := "line1\nline2"
	if got != want {
		t.Errorf("contentToText() = %q, want %q", got, want)
	}
}

func TestContentToText_Empty(t *testing.T) {
	got := contentToText(nil)
	if got != "" {
		t.Errorf("contentToText(nil) = %q, want empty", got)
	}

	got = contentToText([]mcp.Content{})
	if got != "" {
		t.Errorf("contentToText([]) = %q, want empty", got)
	}
}

func TestContentToText_UnsupportedType(t *testing.T) {
	contents := []mcp.Content{
		&mcp.ImageContent{MIMEType: "image/png", Data: []byte("data")},
	}
	got := contentToText(contents)
	if got == "" {
		t.Error("expected non-empty for unsupported type")
	}
}

func TestClient_NameAndTools(t *testing.T) {
	tools := []*mcp.Tool{{Name: "t1"}, {Name: "t2"}}
	c := &Client{name: "test-srv", tools: tools}

	if c.Name() != "test-srv" {
		t.Errorf("Name() = %q, want %q", c.Name(), "test-srv")
	}
	if len(c.Tools()) != 2 {
		t.Errorf("Tools() len = %d, want 2", len(c.Tools()))
	}
}

func TestProvider_Execute_Integration(t *testing.T) {
	server := mcp.NewServer(
		&mcp.Implementation{Name: "test-server", Version: "v0.0.1"},
		nil,
	)
	server.AddTool(
		&mcp.Tool{
			Name:        "greet",
			Description: "Greets",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{"type": "string"},
				},
			},
		},
		func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var args struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
				return nil, err
			}
			return &mcp.CallToolResult{
				Content: []mcp.Content{&mcp.TextContent{Text: "hello " + args.Name}},
			}, nil
		},
	)

	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	sdkClient := mcp.NewClient(
		&mcp.Implementation{Name: "test-client", Version: "v0.0.1"},
		nil,
	)
	session, err := sdkClient.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}

	toolsResult, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}

	c := &Client{name: "test-srv", session: session, tools: toolsResult.Tools}
	defer func() { _ = c.Close() }()

	p := &Provider{toolName: "greet", client: c}
	result, err := p.Execute(ctx, map[string]any{"name": "world"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if result != "hello world" {
		t.Errorf("Execute result = %q, want %q", result, "hello world")
	}
}

func TestNewClient_Integration(t *testing.T) {
	server := mcp.NewServer(
		&mcp.Implementation{Name: "test-server", Version: "v0.0.1"},
		nil,
	)
	server.AddTool(
		&mcp.Tool{
			Name:        "echo",
			Description: "Echoes input",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"message": map[string]any{"type": "string"},
				},
			},
		},
		func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var args struct {
				Message string `json:"message"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
				return nil, err
			}
			return &mcp.CallToolResult{
				Content: []mcp.Content{&mcp.TextContent{Text: "echo: " + args.Message}},
			}, nil
		},
	)

	server.AddTool(
		&mcp.Tool{
			Name:        "fail",
			Description: "Always fails",
			InputSchema: map[string]any{"type": "object"},
		},
		func(_ context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{
				IsError: true,
				Content: []mcp.Content{&mcp.TextContent{Text: "something went wrong"}},
			}, nil
		},
	)

	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}

	sdkClient := mcp.NewClient(
		&mcp.Implementation{Name: "test-client", Version: "v0.0.1"},
		nil,
	)
	session, err := sdkClient.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}

	toolsResult, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}

	c := &Client{
		name:    "test-srv",
		session: session,
		tools:   toolsResult.Tools,
	}
	defer func() { _ = c.Close() }()

	if c.Name() != "test-srv" {
		t.Errorf("Name() = %q", c.Name())
	}
	if len(c.Tools()) != 2 {
		t.Errorf("Tools() len = %d, want 2", len(c.Tools()))
	}

	t.Run("CallTool_success", func(t *testing.T) {
		result, err := c.CallTool(ctx, "echo", map[string]any{"message": "hi"})
		if err != nil {
			t.Fatalf("CallTool: %v", err)
		}
		if result != "echo: hi" {
			t.Errorf("CallTool result = %q, want %q", result, "echo: hi")
		}
	})

	t.Run("CallTool_error_result", func(t *testing.T) {
		result, err := c.CallTool(ctx, "fail", nil)
		if err != nil {
			t.Fatalf("CallTool: %v", err)
		}
		if result == "" {
			t.Error("expected non-empty error message")
		}
	})

	t.Run("Close", func(t *testing.T) {
		if err := c.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
}

// tools/list is paginated, so a server that pages its catalog returns one page
// plus a nextCursor per call. Reading a single page must not truncate the
// catalog: listAllTools has to follow the cursor to the last page.
func TestListAllTools_FollowsPagination(t *testing.T) {
	ctx := context.Background()

	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := newPagedTestMCPServer(3).Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("connect server: %v", err)
	}
	defer func() { _ = serverSession.Close() }()

	client := mcp.NewClient(&mcp.Implementation{Name: "open-code-review", Version: "v0.0.1"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("connect client: %v", err)
	}
	defer func() { _ = session.Close() }()

	// Pin the fixture: the server must actually paginate, otherwise this test
	// would pass against a client that reads only the first page.
	firstPage, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(firstPage.Tools) != 1 || firstPage.NextCursor == "" {
		t.Fatalf("fixture does not paginate: %d tool(s) on the first page, nextCursor %q",
			len(firstPage.Tools), firstPage.NextCursor)
	}

	tools, err := listAllTools(ctx, session)
	if err != nil {
		t.Fatalf("listAllTools: %v", err)
	}
	var names []string
	for _, tool := range tools {
		names = append(names, tool.Name)
	}
	want := []string{"paged_tool_1", "paged_tool_2", "paged_tool_3"}
	if !slices.Equal(names, want) {
		t.Errorf("listAllTools names = %v, want %v", names, want)
	}
}
