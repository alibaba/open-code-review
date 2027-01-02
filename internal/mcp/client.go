// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package mcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	neturl "net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	SubprocessTerminateDuration = 800 * time.Millisecond
	CloseAllTimeout             = 2800 * time.Millisecond
)

// Client wraps a single MCP server connection.
type Client struct {
	name    string
	session *mcp.ClientSession
	tools   []*mcp.Tool
}

// subprocessTerminateDuration is the per-stage shutdown budget handed to every
// CommandTransport. It defaults to SubprocessTerminateDuration and is widened
// only by tests running under the race detector, whose re-exec'd children pay
// ~1s of runtime overhead before noticing stdin EOF.
var subprocessTerminateDuration = SubprocessTerminateDuration

// NewClient starts an MCP server subprocess (stdio transport), initializes the
// connection, and caches the list of available tools. The context governs the
// initialization timeout (Connect + ListTools), NOT the subprocess
// lifetime — the subprocess stays alive until Close is called.
// When dir is non-empty, the subprocess runs with that working directory.
func NewClient(ctx context.Context, name, command string, args, env []string, dir, version string) (*Client, error) {
	cmd := exec.Command(command, args...)
	cmd.Env = append(os.Environ(), env...)
	if dir != "" {
		cmd.Dir = dir
	}

	client := mcp.NewClient(
		&mcp.Implementation{Name: "open-code-review", Version: version},
		nil,
	)

	transport := &mcp.CommandTransport{Command: cmd, TerminateDuration: subprocessTerminateDuration}
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return nil, fmt.Errorf("connect to MCP server %q: %w", name, err)
	}

	var success bool
	defer func() {
		if !success {
			session.Close()
		}
	}()

	tools, err := listAllTools(ctx, session)
	if err != nil {
		return nil, fmt.Errorf("list tools from MCP server %q: %w", name, err)
	}

	success = true
	return &Client{
		name:    name,
		session: session,
		tools:   tools,
	}, nil
}

// NewRemoteClient connects to a remote MCP server via Streamable HTTP transport.
// Header values may contain $ENV_VAR references which are expanded at runtime.
// Returns an error if any header value expands to an empty string.
func NewRemoteClient(ctx context.Context, name, url string, headers map[string]string, version string) (*Client, error) {
	var expanded map[string]string
	if len(headers) > 0 {
		expanded = make(map[string]string, len(headers))
		for k, v := range headers {
			expanded[k] = os.Expand(v, os.Getenv)
			if expanded[k] == "" {
				return nil, fmt.Errorf("MCP server %q header %q expanded to empty value — check your environment variables", name, k)
			}
		}
	}
	parsed, err := neturl.Parse(url)
	if err != nil {
		return nil, fmt.Errorf("parse remote MCP server %q URL %q: %w", name, url, err)
	}
	if parsed.Scheme != "" && !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https") {
		return nil, fmt.Errorf("remote MCP server %q URL scheme must be http or https, got %q", name, parsed.Scheme)
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("remote MCP server %q URL %q must be an absolute URL with scheme and host", name, url)
	}
	httpClient := &http.Client{
		Transport: &headerTransport{
			base:         http.DefaultTransport,
			headers:      expanded,
			serverName:   name,
			originScheme: parsed.Scheme,
			originHost:   parsed.Host,
		},
	}

	client := mcp.NewClient(
		&mcp.Implementation{Name: "open-code-review", Version: version},
		nil,
	)

	transport := &mcp.StreamableClientTransport{
		Endpoint:   url,
		HTTPClient: httpClient,
	}
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return nil, fmt.Errorf("connect to remote MCP server %q at %s: %w", name, url, err)
	}

	var success bool
	defer func() {
		if !success {
			session.Close()
		}
	}()

	tools, err := listAllTools(ctx, session)
	if err != nil {
		return nil, fmt.Errorf("list tools from remote MCP server %q: %w", name, err)
	}

	success = true
	return &Client{
		name:    name,
		session: session,
		tools:   tools,
	}, nil
}

// listAllTools returns every tool the server publishes. tools/list is a
// paginated method: a result carries at most one page plus a nextCursor, and a
// client that issues a single ListTools call sees only that first page. The
// SDK's iterator follows the cursor to exhaustion, so a server that pages its
// catalog (any explicit PageSize, or more tools than the SDK's default page)
// does not silently lose the tools past the first page.
func listAllTools(ctx context.Context, session *mcp.ClientSession) ([]*mcp.Tool, error) {
	var tools []*mcp.Tool
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		tools = append(tools, tool)
	}
	return tools, nil
}

// headerTransport injects custom headers into same-origin HTTP requests and
// surfaces clear authentication errors for 401/403 responses.
type headerTransport struct {
	base         http.RoundTripper
	headers      map[string]string
	serverName   string
	originScheme string
	originHost   string
}

func normalizeHost(scheme, host string) string {
	h, port, err := net.SplitHostPort(host)
	if err != nil {
		return strings.ToLower(host)
	}
	if (strings.EqualFold(scheme, "https") && port == "443") ||
		(strings.EqualFold(scheme, "http") && port == "80") {
		if strings.Contains(h, ":") {
			return "[" + strings.ToLower(h) + "]"
		}
		return strings.ToLower(h)
	}
	return strings.ToLower(host)
}

func (t *headerTransport) sameOrigin(reqURL *neturl.URL) bool {
	if t.originScheme == "" || t.originHost == "" {
		return false
	}
	if reqURL == nil {
		return false
	}
	return strings.EqualFold(reqURL.Scheme, t.originScheme) &&
		normalizeHost(reqURL.Scheme, reqURL.Host) == normalizeHost(t.originScheme, t.originHost)
}

func (t *headerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	cloned := req.Clone(req.Context())
	if t.sameOrigin(cloned.URL) {
		for k, v := range t.headers {
			cloned.Header.Set(k, v)
		}
	} else {
		for k := range t.headers {
			cloned.Header.Del(k)
		}
	}
	resp, err := t.base.RoundTrip(cloned)
	if err != nil {
		return nil, err
	}
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("remote MCP server %q returned HTTP 401 Unauthorized — check your token/header configuration", t.serverName)
	case http.StatusForbidden:
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("remote MCP server %q returned HTTP 403 Forbidden — your credentials may lack required permissions", t.serverName)
	}
	return resp, nil
}

func (c *Client) Name() string       { return c.name }
func (c *Client) Tools() []*mcp.Tool { return c.tools }

// CallTool invokes a tool on the MCP server and returns the text result.
func (c *Client) CallTool(ctx context.Context, name string, args map[string]any) (string, error) {
	params := &mcp.CallToolParams{
		Name:      name,
		Arguments: args,
	}

	result, err := c.session.CallTool(ctx, params)
	if err != nil {
		return "", fmt.Errorf("call MCP tool %q: %w", name, err)
	}

	if result.IsError {
		return fmt.Sprintf("MCP tool %q returned an error: %s", name, contentToText(result.Content)), nil
	}

	return contentToText(result.Content), nil
}

func (c *Client) Close() error {
	return c.session.Close()
}

// CloseAll closes every client concurrently and returns all failures in
// configuration order, or stops waiting when ctx expires. CommandTransport
// bounds each client to at most three SubprocessTerminateDuration waits, so
// concurrency keeps the phase bounded by the slowest server.
//
// The result channel is buffered to len(clients), so close goroutines that
// are still running when ctx expires write their result and exit without
// blocking — the CLI returns promptly while the SDK escalates to SIGKILL
// in the background, and the OS reaps whatever outlives the process. On the
// timeout path, errors already collected from servers that finished in time
// are preserved alongside the deadline error.
func CloseAll(ctx context.Context, clients []*Client) error {
	if len(clients) == 0 {
		return nil
	}

	type result struct {
		idx int
		err error
	}
	results := make(chan result, len(clients))
	for i, c := range clients {
		go func(idx int, cl *Client) {
			var err error
			if cerr := cl.Close(); cerr != nil {
				err = fmt.Errorf("close MCP server %q: %w", cl.name, cerr)
			}
			results <- result{idx, err}
		}(i, c)
	}

	errs := make([]error, len(clients))
	for range clients {
		select {
		case r := <-results:
			errs[r.idx] = r.err
		case <-ctx.Done():
			// Drain any results that arrived concurrently with the deadline,
			// so errors from servers that finished in time are not lost.
			for {
				select {
				case r := <-results:
					errs[r.idx] = r.err
				default:
					timeoutErr := fmt.Errorf("timed out closing MCP server(s): %w", ctx.Err())
					if joined := errors.Join(errs...); joined != nil {
						return errors.Join(timeoutErr, joined)
					}
					return timeoutErr
				}
			}
		}
	}
	return errors.Join(errs...)
}

func contentToText(contents []mcp.Content) string {
	var parts []string
	for _, item := range contents {
		switch v := item.(type) {
		case *mcp.TextContent:
			parts = append(parts, v.Text)
		default:
			parts = append(parts, fmt.Sprintf("[unsupported content type: %T]", item))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "\n")
}
