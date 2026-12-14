// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"context"
	"testing"
)

func TestStubProvider_Tool(t *testing.T) {
	s := NewStub(FileRead)
	if s.Tool() != FileRead {
		t.Errorf("Tool() = %v, want FileRead", s.Tool())
	}
}

func TestStubProvider_Execute(t *testing.T) {
	s := NewStub(FileRead)
	got, err := s.Execute(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != NotAvailableMsg {
		t.Errorf("Execute() = %q, want %q", got, NotAvailableMsg)
	}
}
