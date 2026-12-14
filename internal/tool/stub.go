// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import "context"

// StubProvider is a no-op tool provider that returns "not available" for all tools.
// Useful as a fallback when users haven't registered real implementations.
type StubProvider struct {
	tool Tool
}

func NewStub(t Tool) *StubProvider { return &StubProvider{tool: t} }

func (s *StubProvider) Tool() Tool { return s.tool }

func (s *StubProvider) Execute(_ context.Context, args map[string]any) (string, error) {
	return NotAvailableMsg, nil
}
