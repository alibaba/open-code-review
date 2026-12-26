//go:build windows

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package pathutil

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func currentWindowsPrincipal(t *testing.T) string {
	t.Helper()
	if tokUser, err := windows.GetCurrentProcessToken().GetTokenUser(); err == nil && tokUser != nil && tokUser.User.Sid != nil {
		return "*" + tokUser.User.Sid.String()
	}
	user := os.Getenv("USERNAME")
	if user == "" {
		t.Skip("cannot determine current Windows user principal")
	}
	if domain := os.Getenv("USERDOMAIN"); domain != "" {
		return domain + `\` + user
	}
	return user
}

func denyACL(t *testing.T, target, perms string) {
	t.Helper()
	principal := currentWindowsPrincipal(t)
	cmd := exec.Command("icacls", target, "/deny", principal+":"+perms)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("icacls deny %s %s failed: %v (%s)", target, perms, err, strings.TrimSpace(string(out)))
	}
	t.Cleanup(func() {
		_ = exec.Command("icacls", target, "/remove:d", principal).Run()
	})
}

func createJunction(t *testing.T, link, target string) {
	t.Helper()
	cmd := exec.Command("cmd", "/c", "mklink", "/J", link, target)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("mklink /J failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
}

func mountSubst(t *testing.T, target string) string {
	t.Helper()
	for letter := 'Z'; letter >= 'M'; letter-- {
		drive := string(letter) + ":"
		if _, err := os.Stat(drive + `\`); err == nil {
			continue
		}
		if err := exec.Command("subst", drive, target).Run(); err == nil {
			t.Cleanup(func() {
				_ = exec.Command("subst", drive, "/D").Run()
			})
			return drive
		}
	}
	t.Skip("no free drive letter available for subst")
	return ""
}

func TestCanonicalPath_RestrictedParentDirectory(t *testing.T) {
	tmp := t.TempDir()
	parent := filepath.Join(tmp, "RestrictedParent")
	repoDir := filepath.Join(parent, "MyRepo")
	readme := filepath.Join(repoDir, "README.md")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(readme, []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	wantRepo, err := filepath.EvalSymlinks(repoDir)
	if err != nil {
		t.Fatalf("baseline EvalSymlinks(repoDir): %v", err)
	}
	wantReadme, err := filepath.EvalSymlinks(readme)
	if err != nil {
		t.Fatalf("baseline EvalSymlinks(readme): %v", err)
	}

	// Restrict the parent directory without inheritance, mirroring a sandbox that
	// authorizes the repository subtree while blocking ancestor enumeration.
	denyACL(t, parent, "(RD,RA)")

	gotRepo, err := CanonicalPath(repoDir)
	if err != nil {
		t.Fatalf("CanonicalPath(repoDir) failed under restricted parent: %v", err)
	}
	if gotRepo != wantRepo {
		t.Fatalf("CanonicalPath(repoDir) = %q, want %q", gotRepo, wantRepo)
	}

	gotReadme, err := CanonicalPath(strings.ToLower(readme))
	if err != nil {
		t.Fatalf("CanonicalPath(lowercase readme) failed under restricted parent: %v", err)
	}
	if gotReadme != wantReadme {
		t.Fatalf("CanonicalPath(lowercase readme) = %q, want %q", gotReadme, wantReadme)
	}
	if !WithinBase(gotRepo, gotReadme) {
		t.Fatalf("WithinBase(%q, %q) = false, want true", gotRepo, gotReadme)
	}
}

func TestCanonicalPath_DirectoryJunctionsUnderRestrictedParent(t *testing.T) {
	tmp := t.TempDir()
	parent := filepath.Join(tmp, "RestrictedParent")
	repoDir := filepath.Join(parent, "Repo")
	subDir := filepath.Join(repoDir, "SubDir")
	outsideDir := filepath.Join(tmp, "OutsideDir")
	goneDir := filepath.Join(tmp, "GoneDir")

	for _, dir := range []string{subDir, outsideDir, goneDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	insideFile := filepath.Join(subDir, "inside.txt")
	if err := os.WriteFile(insideFile, []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	juncInside := filepath.Join(repoDir, "junc-inside")
	juncNested := filepath.Join(repoDir, "junc-nested")
	juncOutside := filepath.Join(repoDir, "junc-outside")
	juncBroken := filepath.Join(repoDir, "junc-broken")
	createJunction(t, juncInside, subDir)
	createJunction(t, juncNested, juncInside)
	createJunction(t, juncOutside, outsideDir)
	createJunction(t, juncBroken, goneDir)
	if err := os.RemoveAll(goneDir); err != nil {
		t.Fatal(err)
	}

	wantInside, err := filepath.EvalSymlinks(insideFile)
	if err != nil {
		t.Fatal(err)
	}
	wantOutside, err := filepath.EvalSymlinks(outsideFile)
	if err != nil {
		t.Fatal(err)
	}

	denyACL(t, parent, "(RD,RA)")

	repoRoot, err := CanonicalPath(repoDir)
	if err != nil {
		t.Fatalf("CanonicalPath(repoDir): %v", err)
	}

	gotNested, err := CanonicalPath(filepath.Join(juncNested, "inside.txt"))
	if err != nil {
		t.Fatalf("CanonicalPath(nested junction file): %v", err)
	}
	if gotNested != wantInside {
		t.Fatalf("nested junction resolved to %q, want %q", gotNested, wantInside)
	}
	if !WithinBase(repoRoot, gotNested) {
		t.Fatalf("internal junction %q should be within %q", gotNested, repoRoot)
	}

	gotOutside, err := CanonicalPath(filepath.Join(juncOutside, "secret.txt"))
	if err != nil {
		t.Fatalf("CanonicalPath(outside junction file): %v", err)
	}
	if gotOutside != wantOutside {
		t.Fatalf("outside junction resolved to %q, want %q", gotOutside, wantOutside)
	}
	if WithinBase(repoRoot, gotOutside) {
		t.Fatalf("external junction %q must NOT be within %q", gotOutside, repoRoot)
	}

	if _, err := CanonicalPath(juncBroken); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("broken junction error = %v, want os.ErrNotExist", err)
	}
}

func TestCanonicalPath_DeniedTargetFailsClosed(t *testing.T) {
	dir := t.TempDir()
	deniedFull := filepath.Join(dir, "denied-full.txt")
	deniedRead := filepath.Join(dir, "denied-read.txt")
	for _, f := range []string{deniedFull, deniedRead} {
		if err := os.WriteFile(f, []byte("secret\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	denyACL(t, deniedFull, "(F)")
	denyACL(t, deniedRead, "(R)")

	for _, tc := range []struct {
		name string
		path string
	}{
		{"full deny", deniedFull},
		{"read deny", deniedRead},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CanonicalPath(tc.path)
			if err == nil {
				t.Fatalf("CanonicalPath(%q) succeeded with %q, want permission error", tc.path, got)
			}
			if !errors.Is(err, os.ErrPermission) {
				t.Fatalf("CanonicalPath(%q) error = %v, want os.ErrPermission", tc.path, err)
			}
		})
	}
}

func TestCanonicalPath_VolumeAliasUnderRestrictedParent(t *testing.T) {
	tmp := t.TempDir()
	parent := filepath.Join(tmp, "RestrictedParent")
	repoDir := filepath.Join(parent, "Repo")
	file := filepath.Join(repoDir, "README.md")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	wantRepo, err := filepath.EvalSymlinks(repoDir)
	if err != nil {
		t.Fatal(err)
	}
	wantFile, err := filepath.EvalSymlinks(file)
	if err != nil {
		t.Fatal(err)
	}

	drive := mountSubst(t, repoDir)
	denyACL(t, parent, "(RD,RA)")

	gotRoot, err := CanonicalPath(drive + `\`)
	if err != nil {
		t.Fatalf("CanonicalPath(%s\\): %v", drive, err)
	}
	if gotRoot != wantRepo {
		t.Fatalf("CanonicalPath(%s\\) = %q, want %q", drive, gotRoot, wantRepo)
	}

	gotFile, err := CanonicalPath(drive + `\README.md`)
	if err != nil {
		t.Fatalf("CanonicalPath(%s\\README.md): %v", drive, err)
	}
	if gotFile != wantFile {
		t.Fatalf("CanonicalPath(%s\\README.md) = %q, want %q", drive, gotFile, wantFile)
	}
	if !WithinBase(gotRoot, gotFile) {
		t.Fatalf("WithinBase(%q, %q) = false, want true", gotRoot, gotFile)
	}
}

func TestCanonicalPath_LongPathAndSpecialCases(t *testing.T) {
	tmp := t.TempDir()
	parent := filepath.Join(tmp, "RestrictedParent")
	repoDir := filepath.Join(parent, "Repo")
	deepDir := filepath.Join(repoDir,
		strings.Repeat("a", 60),
		strings.Repeat("b", 60),
		strings.Repeat("c", 60),
		strings.Repeat("d", 60),
	)
	deepFile := filepath.Join(deepDir, "deep.txt")
	if err := os.MkdirAll(`\\?\`+deepDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(`\\?\`+deepFile, []byte("deep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	regularFile := filepath.Join(repoDir, "regular.txt")
	if err := os.WriteFile(regularFile, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	denyACL(t, parent, "(RD,RA)")

	repoRoot, err := CanonicalPath(repoDir)
	if err != nil {
		t.Fatalf("CanonicalPath(repoDir): %v", err)
	}

	gotDeep, err := CanonicalPath(deepFile)
	if err != nil {
		t.Fatalf("CanonicalPath(deepFile len=%d): %v", len(deepFile), err)
	}
	if strings.HasPrefix(gotDeep, `\\?\`) {
		t.Fatalf("CanonicalPath returned unexpected extended prefix: %q", gotDeep)
	}
	if !WithinBase(repoRoot, gotDeep) {
		t.Fatalf("WithinBase(%q, %q) = false, want true", repoRoot, gotDeep)
	}

	// Drive root should normalize to uppercase drive letter with trailing separator.
	vol := filepath.VolumeName(repoRoot)
	gotVolRoot, err := CanonicalPath(strings.ToLower(vol) + `\`)
	if err != nil {
		t.Fatalf("CanonicalPath(drive root): %v", err)
	}
	if gotVolRoot != strings.ToUpper(vol)+`\` {
		t.Fatalf("CanonicalPath(drive root) = %q, want %q", gotVolRoot, strings.ToUpper(vol)+`\`)
	}

	// Traversing through a regular file as a directory must report not-exist.
	if _, err := CanonicalPath(filepath.Join(regularFile, "child")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("CanonicalPath(file/child) error = %v, want os.ErrNotExist", err)
	}

	// Non-disk device paths must fail rather than returning a bogus path.
	if got, err := CanonicalPath(`\\.\NUL`); err == nil {
		t.Fatalf("CanonicalPath(NUL) succeeded with %q, want error", got)
	}

	// VerifyFileWithinBase must reject non-disk handles (e.g. NUL).
	nulFile, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}
	defer nulFile.Close()
	if err := VerifyFileWithinBase(repoRoot, regularFile, nulFile); err == nil {
		t.Fatal("VerifyFileWithinBase(NUL) = nil, want error")
	}
}

func TestNormalizeFinalPath(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"local drive", `\\?\C:\Users\Alice\Repo`, `C:\Users\Alice\Repo`},
		{"lowercase local drive", `\\?\c:\repo\file.go`, `C:\repo\file.go`},
		{"drive root", `\\?\C:\`, `C:\`},
		{"UNC uppercase", `\\?\UNC\server\share\dir\file.go`, `\\server\share\dir\file.go`},
		{"UNC lowercase", `\\?\unc\server\share`, `\\server\share`},
		{"volume GUID preserved", `\\?\Volume{12345678-1234-1234-1234-1234567890ab}\dir`, `\\?\Volume{12345678-1234-1234-1234-1234567890ab}\dir`},
		{"drive-relative extended preserved", `\\?\C:relative`, `\\?\C:relative`},
		{"plain lowercase drive", `d:\work\repo`, `D:\work\repo`},
		{"plain already upper", `D:\work\repo`, `D:\work\repo`},
		{"non-drive passthrough", `\relative\path`, `\relative\path`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := normalizeFinalPath(tc.in); got != tc.want {
				t.Errorf("normalizeFinalPath(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestExtendedWinPath(t *testing.T) {
	short := `C:\repo\file.go`
	if got := extendedWinPath(short); got != short {
		t.Errorf("extendedWinPath(short) = %q, want %q", got, short)
	}
	longLocal := `C:\` + strings.Repeat("a\\", 140) + "file.go"
	if got := extendedWinPath(longLocal); got != `\\?\`+longLocal {
		t.Errorf("extendedWinPath(longLocal) = %q, want \\\\?\\%s", got, longLocal)
	}
	longUNC := `\\server\share\` + strings.Repeat("a\\", 140) + "file.go"
	if got := extendedWinPath(longUNC); got != `\\?\UNC\`+longUNC[2:] {
		t.Errorf("extendedWinPath(longUNC) = %q, want \\\\?\\UNC\\%s", got, longUNC[2:])
	}
	prefixed := `\\?\` + longLocal
	if got := extendedWinPath(prefixed); got != prefixed {
		t.Errorf("extendedWinPath(prefixed) = %q, want %q", got, prefixed)
	}
}

func TestVerifyFileWithinBase_ExternalJunctionAndConcurrentReplacement(t *testing.T) {
	tmp := t.TempDir()
	parent := filepath.Join(tmp, "RestrictedParent")
	repoDir := filepath.Join(parent, "Repo")
	subDir := filepath.Join(repoDir, "SubDir")
	outsideDir := filepath.Join(tmp, "OutsideDir")
	for _, d := range []string{subDir, outsideDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(subDir, "data.txt"), []byte("INSIDE"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outsideDir, "data.txt"), []byte("OUTSIDE_SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Verify an already-open handle obtained through an external junction fails closed.
	juncOut := filepath.Join(repoDir, "junc-out")
	createJunction(t, juncOut, outsideDir)
	denyACL(t, parent, "(RD,RA)")

	repoRoot, err := CanonicalPath(repoDir)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(juncOut, "data.txt"))
	if err != nil {
		t.Fatal(err)
	}
	err = VerifyFileWithinBase(repoRoot, filepath.Join(repoRoot, "junc-out", "data.txt"), f)
	f.Close()
	if !errors.Is(err, ErrOutsideBase) {
		t.Fatalf("VerifyFileWithinBase(external junction handle) = %v, want ErrOutsideBase", err)
	}

	// Concurrent replacement test: toggle a directory junction between inside
	// and outside while readers open through the toggling path and re-verify
	// the opened handle. Outside content must never be observed.
	swapLink := filepath.Join(repoDir, "swap")
	createJunction(t, swapLink, subDir)
	targetFile := filepath.Join(swapLink, "data.txt")

	stop := make(chan struct{})
	var swaps atomic.Int64
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		useOutside := true
		for {
			select {
			case <-stop:
				return
			default:
			}
			dest := subDir
			if useOutside {
				dest = outsideDir
			}
			useOutside = !useOutside
			_ = os.Remove(swapLink)
			if exec.Command("cmd", "/c", "mklink", "/J", swapLink, dest).Run() == nil {
				swaps.Add(1)
			}
		}
	}()
	defer func() {
		close(stop)
		wg.Wait()
	}()

	deadline := time.Now().Add(10 * time.Second)
	var rejectedOutside int
	for swaps.Load() < 8 && time.Now().Before(deadline) {
		resolved, err := CanonicalPath(targetFile)
		if err != nil || !WithinBase(repoRoot, resolved) {
			continue
		}
		// Open through targetFile (which traverses swap) so a concurrent flip
		// between CanonicalPath and os.Open can land on outsideDir.
		opened, err := os.Open(targetFile)
		if err != nil {
			continue
		}
		verifyErr := VerifyFileWithinBase(repoRoot, resolved, opened)
		if verifyErr != nil {
			if errors.Is(verifyErr, ErrOutsideBase) {
				rejectedOutside++
			}
			opened.Close()
			continue
		}
		data, readErr := io.ReadAll(opened)
		opened.Close()
		if readErr == nil && strings.Contains(string(data), "OUTSIDE_SECRET") {
			t.Fatal("leaked OUTSIDE_SECRET across concurrent junction replacement")
		}
	}
	if swaps.Load() == 0 {
		t.Fatal("background junction swapper performed zero swaps")
	}
	t.Logf("completed %d concurrent swaps (%d outside handles caught post-open)", swaps.Load(), rejectedOutside)
}

func TestVerifyFileWithinBase_NonCanonicalBase(t *testing.T) {
	tmp := t.TempDir()
	repoDir := filepath.Join(tmp, "Repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(repoDir, "inside.txt")
	if err := os.WriteFile(file, []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	juncRepo := filepath.Join(tmp, "repo-junc")
	createJunction(t, juncRepo, repoDir)

	canonFile, err := CanonicalPath(file)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(canonFile)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	// Relative base should canonicalize instead of falsely rejecting a valid file.
	t.Chdir(tmp)
	if err := VerifyFileWithinBase("Repo", canonFile, f); err != nil {
		t.Fatalf("VerifyFileWithinBase(relative base) = %v, want nil", err)
	}

	// Junction base should canonicalize to the same physical repo root.
	if err := VerifyFileWithinBase(juncRepo, canonFile, f); err != nil {
		t.Fatalf("VerifyFileWithinBase(junction base) = %v, want nil", err)
	}
}
