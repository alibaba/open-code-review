// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestHeaderTransport(t *testing.T) {
	headers := map[string]string{
		"Authorization": "Bearer test-token",
		"X-Custom":      "custom-value",
	}
	transport := &headerTransport{
		base:       http.DefaultTransport,
		headers:    headers,
		serverName: "test-server",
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

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNewRemoteClient_RemoteTeardownAndSSE(t *testing.T) {
	newSrv := func(*http.Request) *mcp.Server { return newTestMCPServer() }
	base := mcp.NewStreamableHTTPHandler(newSrv, nil)
	for _, mode := range []string{"normal", "closeall_hang", "list_fail_hang"} {
		t.Run(mode, func(t *testing.T) {
			if mode != "normal" {
				defer func(d time.Duration) { remoteCloseTimeout = d }(remoteCloseTimeout)
				remoteCloseTimeout = 150 * time.Millisecond
			}
			var g, d atomic.Int32
			canceled := make(chan struct{})
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == "GET":
					g.Add(1)
					<-r.Context().Done()
					return
				case r.Method == "DELETE" && mode != "normal":
					<-r.Context().Done()
					close(canceled)
					return
				case r.Method == "DELETE":
					d.Add(1)
				default:
					raw, _ := io.ReadAll(r.Body)
					r.Body = io.NopCloser(strings.NewReader(string(raw)))
					// Reject SEP-2575 discovery so SDK falls back to stateful 2025-11-25 initialize.
					if strings.Contains(string(raw), `"server/discover"`) ||
						(mode == "list_fail_hang" && strings.Contains(string(raw), `"tools/list"`)) {
						http.Error(w, "rejected", http.StatusInternalServerError)
						return
					}
				}
				base.ServeHTTP(w, r)
			}))
			defer ts.Close()
			c, err := NewRemoteClient(t.Context(), "remote", ts.URL, nil, "v0.0.1")
			if (mode == "list_fail_hang") != (err != nil) ||
				(err != nil && !strings.Contains(err.Error(), "list tools")) {
				t.Fatalf("NewRemoteClient(%s) err = %v", mode, err)
			}
			if mode == "closeall_hang" {
				ctx, cancel := context.WithTimeout(t.Context(), CloseAllTimeout)
				defer cancel()
				err = CloseAll(ctx, []*Client{c})
				if !errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "timed out") {
					t.Fatalf("CloseAll err = %v", err)
				}
			} else if mode == "normal" {
				out, err := c.CallTool(t.Context(), "echo", map[string]any{"message": "hi"})
				cerr := c.Close()
				if err != nil || out != "echo: hi" || cerr != nil || g.Load() != 0 || d.Load() != 1 {
					t.Fatalf("out=%q err=%v close=%v g=%d d=%d", out, err, cerr, g.Load(), d.Load())
				}
				return
			}
			select {
			case <-canceled:
			case <-time.After(2 * time.Second):
				t.Fatal("DELETE request was not canceled")
			}
		})
	}
	runHT := func(m string, st int, b io.ReadCloser, done bool) {
		var ctx context.Context
		r, err := (&headerTransport{base: rtFunc(func(r *http.Request) (*http.Response, error) {
			ctx = r.Context()
			return &http.Response{StatusCode: st, Body: b}, nil
		}), serverName: "s", closeTimeout: time.Hour}).RoundTrip(httptest.NewRequest(m, "/", nil))
		if _, dl := ctx.Deadline(); dl != (m == "DELETE") || (ctx.Err() == context.Canceled) != done ||
			(st == 401) != (err != nil) || (st == 401 && !strings.Contains(err.Error(), "401")) ||
			(dl && !done && (r.Body.Close() != nil || ctx.Err() != context.Canceled)) {
			t.Fatalf("%s/%d: err=%v hasDL=%v ctx=%v", m, st, err, dl, ctx.Err())
		}
	}
	runHT("POST", 200, http.NoBody, false)
	runHT("DELETE", 401, http.NoBody, true)
	runHT("DELETE", 204, nil, true)
	runHT("DELETE", 204, http.NoBody, false)
}
