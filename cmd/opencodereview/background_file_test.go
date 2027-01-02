// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"errors"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode"
)

// writeTempFile writes content to a temporary file and returns its path.
func writeTempFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "background.md")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp file: %v", err)
	}
	return path
}

func TestLoadBackgroundFileNotFound(t *testing.T) {
	_, err := loadBackgroundFile(filepath.Join(t.TempDir(), "does-not-exist.md"))
	if err == nil {
		t.Fatal("expected an error for a missing file, got nil")
	}
}

func TestResolveBackgroundFilePath(t *testing.T) {
	repo := filepath.FromSlash("/path/to/repo")

	t.Run("relative anchored at repo", func(t *testing.T) {
		got := resolveBackgroundFilePath(repo, filepath.FromSlash("./docs/context.md"))
		want := filepath.Join(repo, "docs", "context.md")
		if got != want {
			t.Errorf("resolveBackgroundFilePath = %q, want %q", got, want)
		}
	})

	t.Run("absolute unchanged", func(t *testing.T) {
		// FromSlash is not enough on its own: it only swaps separators, and
		// `\etc\context.md` is rooted but not absolute on Windows, where
		// filepath.IsAbs wants a volume. Without the drive letter this case
		// exercised the relative branch instead of the one it names.
		abs := filepath.FromSlash("/etc/context.md")
		if runtime.GOOS == "windows" {
			abs = `C:\etc\context.md`
		}
		if got := resolveBackgroundFilePath(repo, abs); got != abs {
			t.Errorf("resolveBackgroundFilePath = %q, want %q (absolute must be untouched)", got, abs)
		}
	})

	t.Run("empty unchanged", func(t *testing.T) {
		if got := resolveBackgroundFilePath(repo, ""); got != "" {
			t.Errorf("resolveBackgroundFilePath = %q, want empty", got)
		}
	})

	t.Run("empty repoDir falls back to the relative path", func(t *testing.T) {
		// When --repo is omitted and repo detection fails, repoDir is empty.
		// Ensure it falls back to the CWD.
		rel := filepath.FromSlash("./docs/context.md")
		got := resolveBackgroundFilePath("", rel)
		want := filepath.FromSlash("docs/context.md")
		if got != want {
			t.Errorf("resolveBackgroundFilePath = %q, want %q", got, want)
		}
	})
}

// TestLoadBackgroundFileRelativeToRepo verifies the end-to-end path: a relative
// --background-file argument resolves against the repo directory, not the
// process CWD, and is read successfully from there.
func TestLoadBackgroundFileRelativeToRepo(t *testing.T) {
	repo := t.TempDir()
	docs := filepath.Join(repo, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(docs, "context.md"), []byte("Repo-relative context."), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}

	resolved := resolveBackgroundFilePath(repo, filepath.FromSlash("./docs/context.md"))
	got, err := loadBackgroundFile(resolved)
	if err != nil {
		t.Fatalf("loadBackgroundFile: %v", err)
	}
	if !strings.Contains(got, "Repo-relative context.") {
		t.Errorf("expected repo-relative file to be read, got %q", got)
	}
}

func TestLoadBackgroundFileEmpty(t *testing.T) {
	cases := map[string]string{
		"zero bytes":      "",
		"whitespace only": "   \n\t \n  ",
		"invisible only":  "\u200B\u200E\u00AD\uFEFF",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := loadBackgroundFile(writeTempFile(t, content))
			if err == nil {
				t.Fatal("expected an error for empty-after-sanitisation content, got nil")
			}
			if !strings.Contains(err.Error(), "empty") {
				t.Errorf("error = %q, want it to mention 'empty'", err)
			}
		})
	}
}

func TestLoadBackgroundFileControlCharRemoval(t *testing.T) {
	// Mix in NUL, bell, DEL, a C1 control char, zero-width space, BOM and an
	// LTR mark around legitimate text.
	content := "Hello\x00\x07world\x7f\u0085!\u200B\uFEFF\u200E"
	got, err := loadBackgroundFile(writeTempFile(t, content))
	if err != nil {
		t.Fatalf("loadBackgroundFile: %v", err)
	}
	for _, bad := range []string{"\x00", "\x07", "\x7f", "\u0085", "\u200B", "\uFEFF", "\u200E"} {
		if strings.Contains(got, bad) {
			t.Errorf("result still contains control/invisible char %q: %q", bad, got)
		}
	}
	if !strings.Contains(got, "Helloworld!") {
		t.Errorf("expected cleaned text to contain %q, got %q", "Helloworld!", got)
	}
}

func TestSanitizeMarkdownPreservesNewlinesAndTabs(t *testing.T) {
	got := sanitizeMarkdown("line1\n\tindented\nline3")
	want := "line1\n\tindented\nline3"
	if got != want {
		t.Errorf("sanitizeMarkdown = %q, want %q", got, want)
	}
}

func TestSanitizeMarkdownCollapsesNewlines(t *testing.T) {
	got := sanitizeMarkdown("a\n\n\n\n\nb")
	want := "a\n\nb"
	if got != want {
		t.Errorf("sanitizeMarkdown = %q, want %q", got, want)
	}
}

func TestSanitizeMarkdownNormalizesCRLF(t *testing.T) {
	got := sanitizeMarkdown("a\r\nb\r\nc")
	want := "a\nb\nc"
	if got != want {
		t.Errorf("sanitizeMarkdown = %q, want %q", got, want)
	}
}

func TestSanitizeMarkdownTrims(t *testing.T) {
	got := sanitizeMarkdown("   \n  hello  \n   ")
	if got != "hello" {
		t.Errorf("sanitizeMarkdown = %q, want %q", got, "hello")
	}
}

func TestLoadBackgroundFileDelimiters(t *testing.T) {
	got, err := loadBackgroundFile(writeTempFile(t, "Some requirement context."))
	if err != nil {
		t.Fatalf("loadBackgroundFile: %v", err)
	}
	if !strings.HasPrefix(got, backgroundOpenTag+"\n") {
		t.Errorf("result missing opening delimiter: %q", got)
	}
	if !strings.HasSuffix(got, "\n"+backgroundCloseTag) {
		t.Errorf("result missing closing delimiter: %q", got)
	}
	want := backgroundOpenTag + "\nSome requirement context.\n" + backgroundCloseTag
	if got != want {
		t.Errorf("result = %q, want %q", got, want)
	}
}

func TestLoadBackgroundFileRejectsReservedDelimiters(t *testing.T) {
	for _, tag := range []string{backgroundOpenTag, backgroundCloseTag} {
		t.Run(tag, func(t *testing.T) {
			content := "Some context " + tag + " and more text."
			_, err := loadBackgroundFile(writeTempFile(t, content))
			if err == nil {
				t.Fatalf("expected an error for content containing %q, got nil", tag)
			}
			if !strings.Contains(err.Error(), "reserved delimiters") {
				t.Errorf("error = %q, want it to mention 'reserved delimiters'", err)
			}
		})
	}
}

func TestSelectBackground(t *testing.T) {
	wrapped := backgroundOpenTag + "\nfrom file\n" + backgroundCloseTag

	t.Run("file takes precedence over inline", func(t *testing.T) {
		got := selectBackground("inline context", wrapped)
		if got != wrapped {
			t.Errorf("selectBackground = %q, want file content %q", got, wrapped)
		}
	})

	t.Run("inline only", func(t *testing.T) {
		if got := selectBackground("inline only", ""); got != "inline only" {
			t.Errorf("selectBackground = %q, want %q", got, "inline only")
		}
	})

	t.Run("file only", func(t *testing.T) {
		if got := selectBackground("", wrapped); got != wrapped {
			t.Errorf("selectBackground = %q, want %q", got, wrapped)
		}
	})

	t.Run("both empty", func(t *testing.T) {
		if got := selectBackground("", ""); got != "" {
			t.Errorf("selectBackground = %q, want empty", got)
		}
	})
}

func TestLoadBackgroundFileSoftLimit(t *testing.T) {
	// Just above the soft limit but below the hard size limit: must succeed.
	content := strings.Repeat("a", backgroundSoftLimit+100)
	got, err := loadBackgroundFile(writeTempFile(t, content))
	if err != nil {
		t.Fatalf("loadBackgroundFile: %v", err)
	}
	if !strings.Contains(got, content) {
		t.Error("expected content to be preserved past the soft limit")
	}
}

func TestLoadBackgroundFileOversized(t *testing.T) {
	// A file larger than maxBackgroundFileBytes must be rejected up front,
	// before its content is read into memory.
	content := strings.Repeat("a", maxBackgroundFileBytes+1)
	_, err := loadBackgroundFile(writeTempFile(t, content))
	if err == nil {
		t.Fatal("expected an error for an oversized file, got nil")
	}
	if !strings.Contains(err.Error(), "maximum") {
		t.Errorf("error = %q, want it to mention the byte 'maximum'", err)
	}
}

func TestLoadBackgroundFileDirectory(t *testing.T) {
	if _, err := loadBackgroundFile(t.TempDir()); err == nil {
		t.Fatal("expected an error when the path is a directory, got nil")
	}
}

func TestLoadBackgroundFileHardLimit(t *testing.T) {
	content := strings.Repeat("a", backgroundHardLimit+1)
	_, err := loadBackgroundFile(writeTempFile(t, content))
	if err == nil {
		t.Fatal("expected an error when exceeding the hard size limit, got nil")
	}
	if !strings.Contains(err.Error(), "hard limit") {
		t.Errorf("error = %q, want it to mention 'hard limit'", err)
	}
}

func TestLoadBackgroundFileHardLimitExcludesWrapper(t *testing.T) {
	// The wrapper delimiters must NOT count toward the limit: cleaned content of
	// exactly the hard limit is accepted even though the wrapped string is longer.
	content := strings.Repeat("a", backgroundHardLimit)
	if _, err := loadBackgroundFile(writeTempFile(t, content)); err != nil {
		t.Fatalf("cleaned content at the hard limit must be accepted, got: %v", err)
	}
}

func TestLoadBackgroundFileMultiByteRuneCount(t *testing.T) {
	// Multi-byte runes must be counted as single characters, not bytes.
	// A precomposed accented letter is one rune but two bytes; a string of exactly
	// backgroundHardLimit runes (~2x the byte count) must still be accepted.
	content := strings.Repeat("\u00E9", backgroundHardLimit)
	got, err := loadBackgroundFile(writeTempFile(t, content))
	if err != nil {
		t.Fatalf("loadBackgroundFile rejected content within the rune limit: %v", err)
	}
	if !strings.Contains(got, content) {
		t.Error("expected multi-byte content to be preserved")
	}
}

// initRepoWithCommit creates a real git repository with a single commit whose
// message is `message`, and returns the repo directory and the commit hash.
func initRepoWithCommit(t *testing.T, message string) (string, string) {
	t.Helper()
	repo := t.TempDir()
	run := func(args ...string) []byte {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
		return out
	}
	run("init", "-q")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test")
	run("config", "commit.gpgsign", "false")
	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("hello\n"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	run("add", ".")
	run("commit", "-q", "-m", message)
	hash := strings.TrimSpace(string(run("rev-parse", "HEAD")))
	return repo, hash
}

// TestResolveBackground_FilePrecedenceOverCommit verifies that when
// --background-file is set, the commit-message fallback does not fire.
func TestResolveBackground_FilePrecedenceOverCommit(t *testing.T) {
	const commitMsg = "Implement rate limiting on login"
	repo, _ := initRepoWithCommit(t, commitMsg)

	bgFile := writeTempFile(t, "Extra context from a file.")
	got, err := resolveBackground(repo, "", bgFile, "HEAD")
	if err != nil {
		t.Fatalf("resolveBackground: %v", err)
	}
	if strings.Contains(got, commitMsg) {
		t.Errorf("commit message should not appear when --background-file is set, got %q", got)
	}
	if !strings.Contains(got, "Extra context from a file.") {
		t.Errorf("expected file content in background, got %q", got)
	}
}

// TestResolveBackground_AllCases exercises resolveBackground through
// real loadBackgroundFile and getCommitMessage calls.
func TestResolveBackground_AllCases(t *testing.T) {
	const commitMsg = "Add rate limiting"
	repo, _ := initRepoWithCommit(t, commitMsg)
	bgFile := writeTempFile(t, "File-based context.")

	t.Run("file wins over inline", func(t *testing.T) {
		got, err := resolveBackground(repo, "inline", bgFile, "HEAD")
		if err != nil {
			t.Fatalf("resolveBackground: %v", err)
		}
		if strings.Contains(got, "inline") {
			t.Errorf("inline should be ignored, got %q", got)
		}
		if !strings.Contains(got, "File-based context.") {
			t.Errorf("expected file content, got %q", got)
		}
	})

	t.Run("commit fallback when no flags", func(t *testing.T) {
		got, err := resolveBackground(repo, "", "", "HEAD")
		if err != nil {
			t.Fatalf("resolveBackground: %v", err)
		}
		if got != commitMsg {
			t.Errorf("expected commit message %q, got %q", commitMsg, got)
		}
	})

	t.Run("inline only", func(t *testing.T) {
		got, err := resolveBackground(repo, "just inline", "", "")
		if err != nil {
			t.Fatalf("resolveBackground: %v", err)
		}
		if got != "just inline" {
			t.Errorf("expected %q, got %q", "just inline", got)
		}
	})

	t.Run("file only no commit", func(t *testing.T) {
		got, err := resolveBackground(repo, "", bgFile, "")
		if err != nil {
			t.Fatalf("resolveBackground: %v", err)
		}
		if !strings.Contains(got, "File-based context.") {
			t.Errorf("expected file content, got %q", got)
		}
	})

	t.Run("all empty", func(t *testing.T) {
		got, err := resolveBackground(repo, "", "", "")
		if err != nil {
			t.Fatalf("resolveBackground: %v", err)
		}
		if got != "" {
			t.Errorf("expected empty, got %q", got)
		}
	})
}

type stubFileInfo struct {
	name  string
	size  int64
	isDir bool
	mode  os.FileMode
}

func (s stubFileInfo) Name() string       { return s.name }
func (s stubFileInfo) Size() int64        { return s.size }
func (s stubFileInfo) Mode() os.FileMode  { return s.mode }
func (s stubFileInfo) ModTime() time.Time { return time.Time{} }
func (s stubFileInfo) IsDir() bool        { return s.isDir }
func (s stubFileInfo) Sys() any           { return nil }

type failingReader struct{ err error }

func (f failingReader) Read([]byte) (int, error) { return 0, f.err }

func TestReadBoundedBackground_GrowthBeyondStatSize(t *testing.T) {
	// Simulate a regular file whose Stat size is 0 (or smaller than maxBytes)
	// that yields more than maxBytes during reading.
	info := stubFileInfo{name: "growing.md", size: 0, mode: 0o644}
	r := bytes.NewReader(bytes.Repeat([]byte("x"), 65))
	_, err := readBoundedBackground(r, info, "growing.md", 64)
	if err == nil {
		t.Fatal("expected error when read bytes exceed maxBytes, got nil")
	}
	if !strings.Contains(err.Error(), "exceeds the maximum") {
		t.Errorf("error = %q, want 'exceeds the maximum'", err)
	}

	// Exact boundary must succeed.
	rExact := bytes.NewReader(bytes.Repeat([]byte("x"), 64))
	raw, err := readBoundedBackground(rExact, info, "exact.md", 64)
	if err != nil {
		t.Fatalf("unexpected error at exact boundary: %v", err)
	}
	if len(raw) != 64 {
		t.Errorf("len(raw) = %d, want 64", len(raw))
	}

	// Non-regular mode (e.g. ModeNamedPipe / ModeDevice) must be rejected.
	for _, mode := range []os.FileMode{os.ModeNamedPipe | 0o644, os.ModeDevice | os.ModeCharDevice | 0o666} {
		_, err := readBoundedBackground(bytes.NewReader(nil), stubFileInfo{name: "special", mode: mode}, "special", 64)
		if err == nil || !strings.Contains(err.Error(), "regular file") {
			t.Errorf("mode %v: error = %v, want 'regular file' error", mode, err)
		}
	}

	// Read I/O error is wrapped and propagated.
	readErr := errors.New("disk error")
	_, err = readBoundedBackground(failingReader{err: readErr}, info, "fail.md", 64)
	if !errors.Is(err, readErr) {
		t.Errorf("error = %v, want wrapped %v", err, readErr)
	}
}

func TestReadBoundedRegularFile_ExactLimitAccepted(t *testing.T) {
	path := writeTempFile(t, strings.Repeat("a", maxBackgroundFileBytes))
	// File exceeds hard character limit (8000 < 1MB), so it passes the 1MB byte
	// check and reaches the hard character limit rather than failing the byte limit.
	_, err := loadBackgroundFile(path)
	if err == nil {
		t.Fatal("expected hard limit error, got nil")
	}
	if !strings.Contains(err.Error(), "hard limit") {
		t.Errorf("error = %q, want 'hard limit' (not byte-size rejection)", err)
	}
}

func TestLoadBackgroundFile_BrokenSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink permissions vary on Windows")
	}
	dir := t.TempDir()
	broken := filepath.Join(dir, "broken.md")
	if err := os.Symlink(filepath.Join(dir, "missing.md"), broken); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	_, err := loadBackgroundFile(broken)
	if err == nil {
		t.Fatal("expected error for broken symlink, got nil")
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected error wrapping os.ErrNotExist, got: %v", err)
	}
}

func TestSanitizeMarkdown_EdgeCases(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"only spaces and tabs", "  \t  \t ", ""},
		{"only newlines and spaces", " \n\n\n\n\t\n ", ""},
		{"only unicode spaces", "\u00A0\u2000\u3000", ""},
		{"leading unicode space trimmed", "\u00A0hello\u3000", "hello"},
		{"mixed leading spaces and unicode space", "  \u00A0 \t\n\n\nhello\n\n\n\u00A0  ", "hello"},
		{"control char between newlines collapses to 2", "a\n\x00\r\n\nb", "a\n\nb"},
		{"space between newlines does not collapse", "a\n \n\nb", "a\n \n\nb"},
		{"two newlines preserved", "a\n\nb", "a\n\nb"},
		{"four newlines collapsed", "a\n\n\n\nb", "a\n\nb"},
		{"clean input unchanged", "hello\n\tworld", "hello\n\tworld"},
		{"invalid utf8 becomes replacement char", "a\xff\xfeb", "a\ufffd\ufffdb"},
		{"unicode space followed by multibyte and control", "\u00A0\u00e9\x00\u00e9  ", "\u00e9\u00e9"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sanitizeMarkdown(tc.in); got != tc.want {
				t.Errorf("sanitizeMarkdown(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func sanitizeMarkdownReference(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '\n', '\t':
			b.WriteRune(r)
			continue
		case '\r':
			continue
		}
		if isForbiddenChar(r) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(regexp.MustCompile(`\n{3,}`).ReplaceAllString(b.String(), "\n\n"))
}

func TestSanitizeMarkdown_DifferentialFuzz(t *testing.T) {
	alphabet := []rune{
		'a', 'Z', ' ', '\t', '\n', '\r', '\x00', '\x07', '\x1f', '\x7f',
		'\u0085', '\u00a0', '\u00ad', '\u00e9', '\u200b', '\u2000', '\u2028',
		'\u202e', '\u2060', '\u3000', '\ufeff', '\ufffd',
	}
	rng := rand.New(rand.NewSource(42))
	for iter := range 5000 {
		n := rng.Intn(40)
		var sb strings.Builder
		for range n {
			if rng.Intn(20) == 0 {
				sb.WriteByte(byte(rng.Intn(256)))
				continue
			}
			sb.WriteRune(alphabet[rng.Intn(len(alphabet))])
		}
		in := sb.String()
		got := sanitizeMarkdown(in)
		want := sanitizeMarkdownReference(in)
		if got != want {
			t.Fatalf("iter %d: sanitizeMarkdown(%q) = %q, want %q", iter, in, got, want)
		}
	}
}

func TestSanitizeMarkdown_MatchesUnicodeIsSpace(t *testing.T) {
	// Verify all unicode.IsSpace runes behave identically to strings.TrimSpace.
	var sb strings.Builder
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if unicode.IsSpace(r) {
			sb.WriteRune(r)
			sb.WriteString("x")
			sb.WriteRune(r)
		}
	}
	in := sb.String()
	if got, want := sanitizeMarkdown(in), sanitizeMarkdownReference(in); got != want {
		t.Fatalf("unicode.IsSpace mismatch: len(got)=%d len(want)=%d", len(got), len(want))
	}
}
