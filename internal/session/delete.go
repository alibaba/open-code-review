// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/alibaba/open-code-review/internal/ocrhome"
)

// ErrSessionNotFound reports that no persisted session matched the id.
var ErrSessionNotFound = errors.New("session not found")

// ErrSessionOtherRepo reports that a session records a different repository.
var ErrSessionOtherRepo = errors.New("session belongs to a different repository")

// ErrSessionOutsideRoot reports that a Location falls outside the sessions directory.
var ErrSessionOutsideRoot = errors.New("session path is outside the sessions directory")

// ErrSessionUnverifiable reports that a session records no repository to check --repo against.
var ErrSessionUnverifiable = errors.New("session records no repository")

// ValidateSessionID rejects ids that are not a single path element.
func ValidateSessionID(sessionID string) error {
	if strings.TrimSpace(sessionID) == "" {
		return fmt.Errorf("session id is required")
	}
	if sessionID != filepath.Base(sessionID) ||
		strings.ContainsAny(sessionID, `/\`) ||
		sessionID == "." || sessionID == ".." {
		return fmt.Errorf("invalid session id %q: must not contain a path", sessionID)
	}
	return nil
}

// CheckSessionRepo reports whether a session may be operated on from repoDir.
func CheckSessionRepo(repoDir, sessionID string) error {
	if err := ValidateSessionID(sessionID); err != nil {
		return err
	}
	path, err := sessionPath(repoDir, sessionID)
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%w: %s", ErrSessionNotFound, sessionID)
		}
		return fmt.Errorf("stat session %q: %w", sessionID, err)
	}
	recorded, ok := recordedRepoDir(path)
	if !ok {
		return fmt.Errorf(
			"%w: %s records no repository, so it cannot be verified as this one; delete it by id alone, without --repo",
			ErrSessionUnverifiable, sessionID,
		)
	}
	if !SameRepoPath(recorded, repoDir) {
		return fmt.Errorf("%w: %s was recorded for %s", ErrSessionOtherRepo, sessionID, recorded)
	}
	return nil
}

// sessionPath resolves a validated session id to its file inside the sessions directory.
func sessionPath(repoDir, sessionID string) (string, error) {
	dir, err := SessionsDir(repoDir)
	if err != nil {
		return "", err
	}
	return FindJournalPath(dir, sessionID)
}

// DeleteSession removes one persisted session for a repository.
func DeleteSession(repoDir, sessionID string) error {
	if err := CheckSessionRepo(repoDir, sessionID); err != nil {
		return err
	}
	path, err := sessionPath(repoDir, sessionID)
	if err != nil {
		return err
	}
	if err := removeSessionJournal(path); err != nil {
		return fmt.Errorf("delete session %q: %w", sessionID, err)
	}
	return nil
}

func removeSessionJournal(path string) error {
	if err := removeReport(path); err != nil {
		return err
	}
	other := JournalStem(path) + gzipJournalSuffix
	if isCompressedJournal(path) {
		other = JournalStem(path) + journalSuffix
	}
	if info, err := os.Lstat(other); err == nil {
		if !info.IsDir() {
			if err := os.Remove(other); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	removeSessionLock(path)
	return nil
}

func removeReport(path string) error {
	if _, err := os.Lstat(path); err != nil {
		return err
	}
	directory := JournalStem(path)
	info, err := os.Lstat(directory)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if info != nil && info.IsDir() {
		root, err := os.OpenRoot(filepath.Dir(directory))
		if err != nil {
			return err
		}
		defer root.Close()
		if err := root.RemoveAll(filepath.Join(filepath.Base(directory), "analysis")); err != nil {
			return err
		}
		if err := os.Remove(directory); err != nil {
			return err
		}
	}
	return os.Remove(path)
}

// recordedRepoDir returns the working directory a session recorded, and whether it had one.
func recordedRepoDir(path string) (string, bool) {
	var cwd string
	if err := walkSessionFile(path, func(rec summaryRecord) {
		if rec.Cwd != "" {
			cwd = rec.Cwd
		}
	}); err != nil {
		return "", false
	}
	if cwd == "" {
		return "", false
	}
	return cwd, true
}

// SameRepoPath reports whether two repository paths name the same directory.
//
// A session records whichever spelling the caller used: `C:\repo` arrives from a
// resolved Windows path, `C:/repo` from a `--repo` flag or Git's forward-slash
// form, and a trailing separator is its own spelling again. An exact string
// compare therefore splits one repository across two names, which is what made
// `session compare` refuse two sessions of the repository it was run in. Clean
// settles separators and dot segments; `os.SameFile` covers the rest — symlinks,
// bind mounts, and the case-insensitive filesystems where `A-B` and `a-b` are
// one directory.
func SameRepoPath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if ca == cb {
		return true
	}
	fa, errA := os.Stat(ca)
	fb, errB := os.Stat(cb)
	if errA != nil || errB != nil {
		return false
	}
	return os.SameFile(fa, fb)
}

// Location is one on-disk session file, with the repository it recorded.
type Location struct {
	SessionID  string
	Path       string
	RepoDir    string
	EncodedDir string
}

// FindSessionsByID returns every session file matching an id, in any repository.
func FindSessionsByID(sessionID string) ([]Location, error) {
	if err := ValidateSessionID(sessionID); err != nil {
		return nil, err
	}
	home, err := ocrhome.Dir()
	if err != nil {
		return nil, fmt.Errorf("resolve OCR home: %w", err)
	}
	root := filepath.Join(home, sessionSubDir)
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read sessions dir %q: %w", root, err)
	}

	var found []Location
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path, err := FindJournalPath(filepath.Join(root, entry.Name()), sessionID)
		if err != nil {
			return nil, err
		}
		info, statErr := os.Stat(path)
		if statErr != nil {
			if os.IsNotExist(statErr) {
				continue
			}
			return nil, fmt.Errorf("stat session %q: %w", path, statErr)
		}
		if info.IsDir() {
			continue
		}
		repoDir, _ := recordedRepoDir(path)
		found = append(found, Location{
			SessionID:  sessionID,
			Path:       path,
			RepoDir:    repoDir,
			EncodedDir: entry.Name(),
		})
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].RepoDir != found[j].RepoDir {
			return found[i].RepoDir < found[j].RepoDir
		}
		return found[i].EncodedDir < found[j].EncodedDir
	})
	return found, nil
}

// sessionsRoot returns the directory that holds every repository's sessions.
func sessionsRoot() (string, error) {
	home, err := ocrhome.Dir()
	if err != nil {
		return "", fmt.Errorf("resolve OCR home: %w", err)
	}
	return filepath.Join(home, sessionSubDir), nil
}

// DeleteSessionAt removes one session file found by FindSessionsByID.
func DeleteSessionAt(loc Location) error {
	path, err := resolveLocationPath(loc)
	if err != nil {
		return err
	}
	if err := removeSessionJournal(path); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%w: %s", ErrSessionNotFound, loc.SessionID)
		}
		return fmt.Errorf("delete session %q: %w", loc.SessionID, err)
	}
	return nil
}

// removeSessionLock drops the sidecar beside a removed session file. The
// JSONL removal is the operation that matters: a lock still held by a live
// process can fail to unlink on Windows, and that must not fail the delete.
func removeSessionLock(jsonlPath string) {
	_ = os.Remove(sessionLockPath(jsonlPath))
}

// resolveLocationPath rebuilds a Location's path from its parts and checks the two agree.
func resolveLocationPath(loc Location) (string, error) {
	if err := ValidateSessionID(loc.SessionID); err != nil {
		return "", err
	}
	if loc.EncodedDir == "" ||
		loc.EncodedDir != filepath.Base(loc.EncodedDir) ||
		strings.ContainsAny(loc.EncodedDir, `/\`) ||
		loc.EncodedDir == "." || loc.EncodedDir == ".." {
		return "", fmt.Errorf("%w: %q is not a single sessions directory", ErrSessionOutsideRoot, loc.EncodedDir)
	}
	root, err := sessionsRoot()
	if err != nil {
		return "", err
	}
	path := filepath.Clean(loc.Path)
	want := filepath.Join(root, loc.EncodedDir, loc.SessionID)
	if id, ok := JournalID(filepath.Base(path)); !ok || id != loc.SessionID || JournalStem(path) != want {
		return "", fmt.Errorf("%w: %s does not name the journal for %s", ErrSessionOutsideRoot, loc.Path, want)
	}
	return path, nil
}

// ListAllSessionIDs returns every saved session id.
func ListAllSessionIDs() ([]Location, error) {
	root, err := sessionsRoot()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read sessions dir %q: %w", root, err)
	}

	var found []Location
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		directory := filepath.Join(root, entry.Name())
		files, readErr := os.ReadDir(directory)
		if readErr != nil {
			continue
		}
		for _, f := range JournalEntries(directory, files) {
			name := f.Name()
			id := JournalStem(name)
			if ValidateSessionID(id) != nil {
				continue
			}
			path := filepath.Join(directory, name)
			repoDir, _ := recordedRepoDir(path)
			found = append(found, Location{
				SessionID:  id,
				Path:       path,
				RepoDir:    repoDir,
				EncodedDir: entry.Name(),
			})
		}
	}
	sort.Slice(found, func(i, j int) bool { return found[i].SessionID < found[j].SessionID })
	return found, nil
}
