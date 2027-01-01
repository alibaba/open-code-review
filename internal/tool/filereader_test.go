// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func TestValidateWorkspaceFileMode(t *testing.T) {
	for _, tt := range []struct {
		name    string
		mode    os.FileMode
		wantErr bool
	}{
		{"regular", 0644, false},
		{"named pipe", os.ModeNamedPipe | 0600, true},
		{"irregular", os.ModeIrregular | 0644, false},
		{"irregular named pipe", os.ModeIrregular | os.ModeNamedPipe | 0600, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := validateWorkspaceFileMode("source.go", tt.mode)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateWorkspaceFileMode(%v) = %v, want error %v", tt.mode, err, tt.wantErr)
			}
		})
	}
}

func TestParseReviewMode(t *testing.T) {
	tests := []struct {
		name           string
		from, to, comm string
		want           ReviewMode
	}{
		{"workspace default", "", "", "", ModeWorkspace},
		{"range mode", "HEAD~1", "HEAD", "", ModeRange},
		{"commit mode", "", "", "abc123", ModeCommit},
		{"commit takes precedence", "a", "b", "c", ModeCommit},
		{"from only is workspace", "HEAD~1", "", "", ModeWorkspace},
		{"to only is workspace", "", "HEAD", "", ModeWorkspace},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseReviewMode(tt.from, tt.to, tt.comm)
			if got != tt.want {
				t.Errorf("ParseReviewMode(%q,%q,%q) = %v, want %v", tt.from, tt.to, tt.comm, got, tt.want)
			}
		})
	}
}

func TestReviewMode_RefValue(t *testing.T) {
	tests := []struct {
		name    string
		mode    ReviewMode
		toRef   string
		commit  string
		wantRef string
		wantOK  bool
	}{
		{"workspace returns empty", ModeWorkspace, "HEAD", "abc", "", false},
		{"range returns toRef", ModeRange, "HEAD", "", "HEAD", true},
		{"commit returns commit", ModeCommit, "HEAD", "abc123", "abc123", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ref, ok := tt.mode.RefValue(tt.toRef, tt.commit)
			if ref != tt.wantRef || ok != tt.wantOK {
				t.Errorf("RefValue(%q,%q) = (%q,%v), want (%q,%v)", tt.toRef, tt.commit, ref, ok, tt.wantRef, tt.wantOK)
			}
		})
	}
}

func TestScanLines(t *testing.T) {
	long := strings.Repeat("x", 8192)
	tests := []struct {
		name      string
		input     string
		startLine int
		maxLines  int
		wantLines []string
		wantTotal int
	}{
		{
			name:      "full file",
			input:     "line1\nline2\nline3\n",
			startLine: 1,
			maxLines:  100,
			wantLines: []string{"line1", "line2", "line3", ""},
			wantTotal: 4,
		},
		{
			name:      "no trailing newline",
			input:     "line1\nline2",
			startLine: 1,
			maxLines:  100,
			wantLines: []string{"line1", "line2"},
			wantTotal: 2,
		},
		{
			name:      "start from line 2",
			input:     "a\nb\nc\n",
			startLine: 2,
			maxLines:  100,
			wantLines: []string{"b", "c", ""},
			wantTotal: 4,
		},
		{
			name:      "limit lines",
			input:     "a\nb\nc\nd\n",
			startLine: 1,
			maxLines:  2,
			wantLines: []string{"a", "b"},
			wantTotal: 5,
		},
		{
			name:      "start beyond end",
			input:     "a\nb\n",
			startLine: 10,
			maxLines:  100,
			wantLines: nil,
			wantTotal: 3,
		},
		{
			name:      "empty input",
			input:     "",
			startLine: 1,
			maxLines:  100,
			wantLines: nil,
			wantTotal: 0,
		},
		{
			name:      "crlf line endings",
			input:     "line1\r\nline2\r\n",
			startLine: 1,
			maxLines:  100,
			wantLines: []string{"line1", "line2", ""},
			wantTotal: 3,
		},
		{
			name:      "long skipped lines on both sides",
			input:     long + "\r\n\xff\r\n" + long,
			startLine: 2,
			maxLines:  1,
			wantLines: []string{"\xff"},
			wantTotal: 3,
		},
		{
			name:      "selected CRLF split across buffers",
			input:     long[:4095] + "\r\n" + long + "\n",
			startLine: 1,
			maxLines:  2,
			wantLines: []string{long[:4095], long},
			wantTotal: 3,
		},
		{
			name:      "only trailing empty line selected",
			input:     long + "\n",
			startLine: 2,
			maxLines:  1,
			wantLines: []string{""},
			wantTotal: 2,
		},
		{
			name:      "skipped line ends exactly at buffer boundary",
			input:     long,
			startLine: 2,
			maxLines:  1,
			wantTotal: 1,
		},
		{
			name:      "zero limit still counts all lines",
			input:     long + "\nlast\n",
			startLine: 1,
			maxLines:  0,
			wantTotal: 3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, total, err := scanLines(strings.NewReader(tt.input), tt.startLine, tt.maxLines)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if total != tt.wantTotal {
				t.Errorf("total = %d, want %d", total, tt.wantTotal)
			}
			if len(lines) != len(tt.wantLines) {
				t.Fatalf("lines count = %d, want %d; lines=%v", len(lines), len(tt.wantLines), lines)
			}
			for i, l := range lines {
				if l != tt.wantLines[i] {
					t.Errorf("line[%d] = %q, want %q", i, l, tt.wantLines[i])
				}
			}
		})
	}
}

func TestScanLinesShortReads(t *testing.T) {
	long := strings.Repeat("x", 8192)
	r := iotest.OneByteReader(strings.NewReader(long + "\r\nkeep\r\n" + long))
	lines, total, err := scanLines(r, 2, 1)
	if err != nil || total != 3 || len(lines) != 1 || lines[0] != "keep" {
		t.Fatalf("scanLines = %q, %d, %v; want [keep], 3, nil", lines, total, err)
	}
}

func TestScanLinesReadError(t *testing.T) {
	partial := "first\n" + strings.Repeat("x", 8193)
	for _, tc := range []struct {
		name, input string
		start       int
	}{
		{"initial read", "", 1},
		{"after window", partial, 1},
		{"inside window", partial, 2},
		{"before window", partial, 3},
	} {
		r := io.MultiReader(strings.NewReader(tc.input), iotest.ErrReader(io.ErrUnexpectedEOF))
		lines, total, err := scanLines(r, tc.start, 1)
		if err != io.ErrUnexpectedEOF || lines != nil || total != 0 {
			t.Errorf("%s: got %d lines, total %d, error %v", tc.name, len(lines), total, err)
		}
	}
}

func BenchmarkFileReaderReadLinesWindow(b *testing.B) {
	row := strings.Repeat("x", 79) + "\n"
	longRow := strings.Repeat("x", 64<<10) + "\n"
	large := strings.Repeat(row, 100_000)
	for _, tc := range []struct {
		name, input string
		start, max  int
	}{
		{"Small", strings.Repeat(row, 100), 1, 500},
		{"First500", large, 1, 500},
		{"Last500", large, 99_501, 500},
		{"LongSkipped", "first\n" + strings.Repeat(longRow, 128), 1, 1},
		{"LongSelected", strings.Repeat("x", 1<<20), 1, 1},
	} {
		b.Run(tc.name, func(b *testing.B) {
			fr := &FileReader{RepoDir: b.TempDir(), Mode: ModeWorkspace}
			if err := os.WriteFile(filepath.Join(fr.RepoDir, "input.txt"), []byte(tc.input), 0600); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, _, err := fr.ReadLines(b.Context(), "input.txt", tc.start, tc.max); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
