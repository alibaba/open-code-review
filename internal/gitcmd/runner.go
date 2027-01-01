// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package gitcmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultMaxConcurrent = 16

// cancelGracePeriod limits draining after cancellation: Git descendants can
// outlive the command and keep its pipes open, holding a semaphore slot.
// exec.Cmd.WaitDelay would also truncate late output after a successful exit.
var cancelGracePeriod = 5 * time.Second

// Runner limits the number of concurrent git subprocesses via an internal
// semaphore. All git command invocations should go through a shared Runner
// instance so that the total system-wide subprocess count stays bounded.
type Runner struct {
	sem             chan struct{}
	noLazyFetch     bool
	configArgs      []string
	configuredRepo  string
	effectiveConfig bool
	snapshotEnv     []string
	activeIndex     string
}

func (r *Runner) ConfigBool(ctx context.Context, repoDir, key string) (bool, error) {
	view := *r
	view.effectiveConfig = true
	setting, err := view.Output(ctx, repoDir, "config", "--type=bool", "--default=false", "--get", key)
	return strings.TrimSpace(string(setting)) == "true", err
}

// CurrentBranch returns the current Git branch name, or an empty string if it cannot be read.
func (r *Runner) CurrentBranch(ctx context.Context, repoDir string) string {
	if r == nil {
		r = New(1)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := r.Output(ctx, repoDir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

type UnsupportedViewError struct{ variable string }

func (err *UnsupportedViewError) Error() string {
	return fmt.Sprintf("cannot reproduce the active Git view: %s is set", err.variable)
}

func (r *Runner) WithAttributeSource(revision string) *Runner {
	view := *r
	view.configArgs = append(slices.Clone(r.configArgs), "--attr-source="+revision)
	return &view
}

func (r *Runner) WithoutLazyFetch() *Runner {
	view := *r
	view.noLazyFetch = true
	return &view
}

func (r *Runner) WithSnapshotStorage(ctx context.Context, directory string) (*Runner, error) {
	if r == nil || r.configuredRepo == "" || !filepath.IsAbs(directory) {
		return nil, errors.New("snapshot storage requires an Analysis Git view and a private absolute directory")
	}
	objects, err := r.Output(ctx, r.configuredRepo, "rev-parse", "--path-format=absolute", "--git-path", "objects")
	if err != nil {
		return nil, err
	}
	objectPath := strings.TrimSuffix(string(objects), "\n")
	if !filepath.IsAbs(objectPath) || strings.ContainsAny(objectPath, "\r\n") {
		return nil, fmt.Errorf("unsupported Git object directory")
	}
	info := filepath.Join(directory, "objects", "info")
	if err := os.MkdirAll(info, 0700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(info, "alternates"), []byte(objectPath+"\n"), 0600); err != nil {
		return nil, err
	}
	indexPath := filepath.Join(directory, "index")
	source := r.activeIndex
	if source == "" {
		index, err := r.Output(ctx, r.configuredRepo, "rev-parse", "--path-format=absolute", "--git-path", "index")
		if err != nil {
			return nil, err
		}
		source = strings.TrimSuffix(string(index), "\n")
	}
	if err := copySnapshotIndex(source, indexPath, r.activeIndex != ""); err != nil {
		return nil, err
	}
	view := *r
	view.noLazyFetch = true
	view.configArgs = append(slices.Clone(r.configArgs), "-c", "core.splitIndex=false", "-c", "core.untrackedCache=false", "-c", "commit.gpgSign=false")
	view.snapshotEnv = []string{"GIT_INDEX_FILE=" + indexPath, "GIT_OBJECT_DIRECTORY=" + filepath.Join(directory, "objects"),
		"GIT_AUTHOR_NAME=OCR", "GIT_AUTHOR_EMAIL=ocr@localhost", "GIT_COMMITTER_NAME=OCR", "GIT_COMMITTER_EMAIL=ocr@localhost"}
	format, err := r.Output(ctx, r.configuredRepo, "rev-parse", "--show-object-format")
	if err != nil {
		return nil, err
	}
	probe := filepath.Join(directory, "index-probe.git")
	if _, err := r.Output(ctx, r.configuredRepo, "init", "--bare", "--template=", "--object-format="+strings.TrimSpace(string(format)), probe); err != nil {
		return nil, err
	}
	shared, err := view.Output(ctx, probe, "--git-dir="+probe, "rev-parse", "--shared-index-path")
	if err != nil || len(bytes.TrimSpace(shared)) != 0 {
		return nil, errors.Join(errors.New("cannot isolate the copied Git index from shared indexes"), err)
	}
	return &view, nil
}

func copySnapshotIndex(source, destination string, required bool) error {
	index, err := os.Open(source)
	// Only the default index may be missing, which means empty. The active index
	// can be the temporary index of a commit that has since finished.
	if errors.Is(err, os.ErrNotExist) && !required {
		return nil
	}
	if err != nil {
		return err
	}
	defer index.Close()
	info, err := index.Stat()
	if err != nil {
		return err
	}
	private, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(private, index)
	if err := errors.Join(err, private.Close()); err != nil {
		return err
	}
	return os.Chtimes(destination, info.ModTime(), info.ModTime())
}

// viewEnvKeys lists the environment variables that change how Git interprets
// the repository for every subprocess. ForAnalysis refuses to reproduce a Git
// view while any of them is set, because the analysis cache would otherwise be
// keyed against a view it cannot re-derive.
var viewEnvKeys = []string{
	"GIT_DIR", "GIT_COMMON_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_INDEX_FILE",
	"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS",
	"GIT_ATTR_SOURCE", "GIT_ATTR_NOSYSTEM", "GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_ICASE_PATHSPECS",
	"GIT_REPLACE_REF_BASE", "GIT_NO_REPLACE_OBJECTS", "GIT_GRAFT_FILE", "GIT_SHALLOW_FILE",
}

// ForWorkspaceCapture is ForAnalysis for a workspace snapshot, which may be taken
// in a Git hook. Git exports GIT_DIR and GIT_INDEX_FILE to its hooks, so both are
// accepted when they belong to repo. The index of commit -a or commit <path> is a
// temporary file, which the snapshot copies in place of the default index.
func (r *Runner) ForWorkspaceCapture(ctx context.Context, repo string) (*Runner, error) {
	view, err := r.localView(ctx, repo, "GIT_DIR", "GIT_INDEX_FILE")
	if err != nil {
		return nil, err
	}
	_, dirSet := os.LookupEnv("GIT_DIR")
	index, indexSet := os.LookupEnv("GIT_INDEX_FILE")
	if !dirSet && !indexSet {
		return view, nil
	}
	locate := []string{"rev-parse", "--show-prefix", "--absolute-git-dir"}
	found, err := view.Output(ctx, view.configuredRepo, locate...)
	if dirSet {
		named, namedErr := (&Runner{sem: view.sem}).Output(ctx, view.configuredRepo, locate...)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil || namedErr != nil || !bytes.Equal(named, found) {
			return nil, &UnsupportedViewError{"GIT_DIR"}
		}
	}
	if err != nil {
		return nil, err
	}
	if !indexSet {
		return view, nil
	}
	if !filepath.IsAbs(index) {
		index = filepath.Join(view.configuredRepo, index)
	}
	// Dir drops link/.. by name, so open the index by the cleaned path as well.
	index = filepath.Clean(index)
	_, gitDir, _ := strings.Cut(string(found), "\n")
	own, ownErr := os.Stat(strings.TrimSuffix(gitDir, "\n"))
	parent, parentErr := os.Stat(filepath.Dir(index))
	// A link can lead to an index of another repository. A missing index is
	// reported when it is copied.
	file, fileErr := os.Lstat(index)
	linked := fileErr == nil && file.Mode()&os.ModeSymlink != 0
	if ownErr != nil || parentErr != nil || !os.SameFile(own, parent) || linked {
		return nil, &UnsupportedViewError{"GIT_INDEX_FILE"}
	}
	capture := *view
	capture.activeIndex = index
	return &capture, nil
}

func (r *Runner) ForAnalysis(ctx context.Context, repo string) (*Runner, error) {
	return r.localView(ctx, repo)
}

func (r *Runner) localView(ctx context.Context, repo string, checked ...string) (*Runner, error) {
	for _, key := range viewEnvKeys {
		if _, set := os.LookupEnv(key); set && !slices.Contains(checked, key) {
			return nil, &UnsupportedViewError{key}
		}
	}
	if count := os.Getenv("GIT_CONFIG_COUNT"); count != "" && count != "0" {
		return nil, &UnsupportedViewError{"GIT_CONFIG_COUNT"}
	}
	absolute, err := filepath.Abs(repo)
	if err != nil {
		return nil, err
	}
	if r == nil {
		r = New(1)
	}
	if r.configuredRepo == absolute {
		return r, nil
	}
	local := &Runner{sem: r.sem, configuredRepo: absolute, configArgs: []string{
		"-c", "core.fsmonitor=false", "-c", "log.showSignature=false", "-c", "core.hooksPath=" + os.DevNull,
		"-c", "credential.interactive=false", "-c", "maintenance.auto=false",
	}}
	if _, set := os.LookupEnv("GIT_NO_LAZY_FETCH"); set {
		value, err := local.Output(ctx, repo, "--config-env=analysis.noLazyFetch=GIT_NO_LAZY_FETCH", "config", "--type=bool", "--get", "analysis.noLazyFetch")
		if err != nil {
			return nil, fmt.Errorf("read GIT_NO_LAZY_FETCH: %w", err)
		}
		local.noLazyFetch = strings.TrimSpace(string(value)) == "true"
	}
	keys, err := local.Output(ctx, repo, "config", "--null", "--name-only", "--list")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for key := range strings.SplitSeq(string(keys), "\x00") {
		index := strings.LastIndexByte(key, '.')
		if !strings.HasPrefix(key, "filter.") || index <= len("filter.") {
			continue
		}
		driver := key[:index]
		switch key[index+1:] {
		case "process", "clean", "smudge":
		default:
			continue
		}
		if strings.ContainsAny(driver, "=\r\n") {
			return nil, fmt.Errorf("unsupported Git filter configuration")
		}
		if !seen[driver] {
			seen[driver] = true
			for _, setting := range []string{".process=", ".clean=", ".smudge=", ".required=true"} {
				local.configArgs = append(local.configArgs, "-c", driver+setting)
			}
		}
	}
	return local, nil
}

func (r *Runner) command(ctx context.Context, repoDir string, args ...string) *exec.Cmd {
	if len(r.configArgs) > 0 {
		args = append(append([]string{}, r.configArgs...), args...)
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = repoDir
	if r.configuredRepo != "" {
		for _, entry := range cmd.Environ() {
			key, _, _ := strings.Cut(entry, "=")
			switch strings.ToUpper(key) {
			case "GIT_CEILING_DIRECTORIES", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_NOSYSTEM",
				"GIT_ALLOW_PROTOCOL", "GIT_PROTOCOL_FROM_USER", "GIT_NO_LAZY_FETCH",
				"GIT_SSH", "GIT_SSH_COMMAND", "GIT_SSH_VARIANT", "GIT_PROXY_COMMAND",
				"GIT_SSL_CAINFO", "GIT_SSL_CAPATH", "GIT_SSL_CERT", "GIT_SSL_KEY", "GIT_SSL_VERSION", "GIT_SSL_CIPHER_LIST",
				"GIT_SSL_CERT_TYPE", "GIT_SSL_KEY_TYPE", "GIT_SSL_CERT_PASSWORD_PROTECTED",
				"GIT_PROXY_SSL_CAINFO", "GIT_PROXY_SSL_CERT", "GIT_PROXY_SSL_KEY", "GIT_PROXY_SSL_CERT_PASSWORD_PROTECTED",
				"GIT_HTTP_PROXY_AUTHMETHOD", "GIT_HTTP_LOW_SPEED_LIMIT", "GIT_HTTP_LOW_SPEED_TIME":
			default:
				if strings.HasPrefix(strings.ToUpper(key), "GIT_") {
					continue
				}
			}
			cmd.Env = append(cmd.Env, entry)
		}
		cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS_REQUIRE=force", "SSH_ASKPASS=")
		cmd.Env = append(cmd.Env, r.snapshotEnv...)
		if r.noLazyFetch {
			cmd.Env = append(cmd.Env, "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=")
		}
	} else if r.effectiveConfig {
		cmd.Env = slices.DeleteFunc(cmd.Environ(), func(entry string) bool {
			key, _, _ := strings.Cut(entry, "=")
			return strings.EqualFold(key, "GIT_CONFIG")
		})
	}
	return cmd
}

var ErrAnalysisGitRead = errors.New("Git could not complete the requested read")
var missingGrepBlob = regexp.MustCompile(`(?m)^error: '[^\r\n]+': unable to read (?:[0-9a-f]{40}|[0-9a-f]{64})\r?$`)

func (r *Runner) analysisExitError(err error) bool {
	var exitErr *exec.ExitError
	return r.configuredRepo != "" && errors.As(err, &exitErr)
}

// New creates a Runner that allows at most maxConcurrent simultaneous git
// subprocesses. If maxConcurrent <= 0 the default (16) is used.
func New(maxConcurrent int) *Runner {
	if maxConcurrent <= 0 {
		maxConcurrent = defaultMaxConcurrent
	}
	return &Runner{sem: make(chan struct{}, maxConcurrent)}
}

func (r *Runner) acquire(ctx context.Context) error {
	if r.sem == nil {
		return fmt.Errorf("gitcmd.Runner not initialized; use gitcmd.New()")
	}
	select {
	case r.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Runner) release() { <-r.sem }

func (r *Runner) start(ctx context.Context, cmd *exec.Cmd) (func(), error) {
	if r.configuredRepo == "" {
		return func() {}, cmd.Start()
	}
	cmd.Cancel = nil
	killTree, closeTree, err := startAnalysisTree(cmd)
	if err != nil {
		return nil, err
	}
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(done)
		killTree()
	})
	return func() {
		if !stop() {
			<-done
		} else if ctx.Err() != nil {
			killTree()
		}
		closeTree()
	}, nil
}

// outputPipe is a pipe pair owned by the Runner instead of by exec.Cmd. Owning
// both ends lets the Runner decide when the read side stops waiting: os/exec
// closes its own pipe only when Wait returns, and Wait does not return while an
// inherited grandchild still holds the write end.
//
// Because both ends are *os.File, os/exec hands the descriptors straight to the
// child and creates no copying goroutines of its own — Wait therefore returns as
// soon as the direct child is reaped, regardless of who still holds the pipe.
type outputPipe struct {
	r *os.File
	w *os.File
}

func newOutputPipe() (*outputPipe, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	return &outputPipe{r: r, w: w}, nil
}

// closeWrite drops the parent's copy of the write end so that EOF becomes
// visible once every child copy is closed.
func (p *outputPipe) closeWrite() {
	if p.w != nil {
		_ = p.w.Close()
		p.w = nil
	}
}

// closeRead unblocks a pending read. It is safe to call repeatedly and
// concurrently with the reader: closing the file makes Read return.
func (p *outputPipe) closeRead() {
	if p.r != nil {
		_ = p.r.Close()
	}
}

func (p *outputPipe) closeAll() {
	p.closeWrite()
	if p.r != nil {
		_ = p.r.Close()
		p.r = nil
	}
}

// startGrace returns a stop func. Once ctx is done it waits cancelGracePeriod
// and then calls closeReads, which unblocks any copy still waiting on a pipe
// held by an orphaned descendant. On the success path it does nothing.
//
// stop joins the watcher goroutine before returning: the callback touches the
// same pipe handles the caller's deferred closeAll tears down, and without the
// join that teardown can race with a callback that already selected timer.C.
func startGrace(ctx context.Context, closeReads func()) (stop func()) {
	stopped := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case <-ctx.Done():
		case <-stopped:
			return
		}
		timer := time.NewTimer(cancelGracePeriod)
		defer timer.Stop()
		select {
		case <-timer.C:
			closeReads()
		case <-stopped:
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() { close(stopped) })
		<-done
	}
}

// Limits mirror the retention policy of exec.Cmd.Output, which keeps at most a
// 32 KiB prefix and a 32 KiB suffix of a command's stderr (prefixSuffixSaver).
// Diagnostics are only ever read from the beginning and the end, so retaining
// the whole stream just makes memory grow with the noisiest tool output.
const (
	boundedStderrPrefixLimit = 32 << 10
	boundedStderrSuffixLimit = 32 << 10
)

// stderrCollector drains a stderr pipe; Bytes reports what was retained.
type stderrCollector interface {
	io.Writer
	Bytes() []byte
}

// boundedStderr retains the first and last boundedStderr*Limit bytes of a
// stream while still draining all of it, so the child never blocks on a full
// pipe and a successful command's memory stays bounded.
type boundedStderr struct {
	prefix []byte
	suffix []byte
	total  int
}

func (b *boundedStderr) Write(p []byte) (int, error) {
	n := len(p)
	b.total += n
	if room := boundedStderrPrefixLimit - len(b.prefix); room > 0 {
		take := min(n, room)
		b.prefix = append(b.prefix, p[:take]...)
		p = p[take:]
	}
	if len(p) > 0 {
		b.suffix = append(b.suffix, p...)
		if len(b.suffix) > boundedStderrSuffixLimit {
			b.suffix = b.suffix[len(b.suffix)-boundedStderrSuffixLimit:]
		}
	}
	return n, nil
}

func (b *boundedStderr) Bytes() []byte {
	out := make([]byte, 0, len(b.prefix)+len(b.suffix)+48)
	out = append(out, b.prefix...)
	if skipped := b.total - len(b.prefix) - len(b.suffix); skipped > 0 {
		out = append(out, []byte("\n...("+strconv.Itoa(skipped)+" bytes skipped)...\n")...)
	}
	out = append(out, b.suffix...)
	return out
}

// capture runs a git command and returns its stdout and stderr. With combined
// set, stderr is folded into the same pipe so relative write order is preserved,
// matching exec.Cmd.CombinedOutput.
func (r *Runner) capture(ctx context.Context, repoDir string, input io.Reader, combined bool, stderrSink stderrCollector, args ...string) ([]byte, []byte, error) {
	outPipe, err := newOutputPipe()
	if err != nil {
		return nil, nil, err
	}
	defer outPipe.closeAll()

	var errPipe *outputPipe
	if !combined {
		if errPipe, err = newOutputPipe(); err != nil {
			return nil, nil, err
		}
		defer errPipe.closeAll()
	}

	closeReads := func() {
		outPipe.closeRead()
		if errPipe != nil {
			errPipe.closeRead()
		}
	}

	cmd := r.command(ctx, repoDir, args...)
	cmd.Stdin = input
	cmd.Stdout = outPipe.w
	if combined {
		cmd.Stderr = outPipe.w
	} else {
		cmd.Stderr = errPipe.w
	}

	finish, err := r.start(ctx, cmd)
	if err != nil {
		return nil, nil, err
	}
	defer finish()
	// The child holds its own descriptors now; ours would hide EOF otherwise.
	outPipe.closeWrite()
	if errPipe != nil {
		errPipe.closeWrite()
	}

	var (
		stdoutBuf bytes.Buffer
		wg        sync.WaitGroup
	)
	wg.Go(func() {
		_, _ = io.Copy(&stdoutBuf, outPipe.r)
	})
	if errPipe != nil {
		wg.Go(func() {
			_, _ = io.Copy(stderrSink, errPipe.r)
		})
	}

	// Arm the deadline before waiting: either Wait or the copy can be the one
	// held up by an inherited pipe.
	stopGrace := startGrace(ctx, closeReads)

	waitErr := cmd.Wait()
	wg.Wait()
	stopGrace()

	var stderrBytes []byte
	if stderrSink != nil {
		stderrBytes = stderrSink.Bytes()
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return stdoutBuf.Bytes(), stderrBytes, ctxErr
	}
	if waitErr != nil {
		// Mirror exec.Cmd.Output: callers read stderr off the ExitError.
		if exitErr, ok := waitErr.(*exec.ExitError); ok && !combined {
			exitErr.Stderr = stderrBytes
		}
	}
	return stdoutBuf.Bytes(), stderrBytes, waitErr
}

// Run returns combined output for ordinary commands and stdout alone for Analysis.
func (r *Runner) Run(ctx context.Context, repoDir string, args ...string) (string, error) {
	if r.configuredRepo != "" {
		out, err := r.Output(ctx, repoDir, args...)
		return string(out), err
	}
	if err := r.acquire(ctx); err != nil {
		return "", err
	}
	defer r.release()

	out, _, err := r.capture(ctx, repoDir, nil, true, nil, args...)
	return string(out), err
}

// Output executes a git command and returns stdout only.
func (r *Runner) Output(ctx context.Context, repoDir string, args ...string) ([]byte, error) {
	return r.OutputWithInput(ctx, repoDir, nil, args...)
}

func (r *Runner) OutputWithInput(ctx context.Context, repoDir string, input io.Reader, args ...string) ([]byte, error) {
	if err := r.acquire(ctx); err != nil {
		return nil, err
	}
	defer r.release()

	// Keep Output's stderr retention bounded like exec.Cmd.Output; a caller
	// that wants the full diagnostic stream uses RunSplit.
	out, _, err := r.capture(ctx, repoDir, input, false, &boundedStderr{}, args...)
	if r.analysisExitError(err) {
		return nil, ErrAnalysisGitRead
	}
	return out, err
}

// RunSplit returns stdout and stderr separately. Analysis never returns Git stderr.
func (r *Runner) RunSplit(ctx context.Context, repoDir string, args ...string) (string, string, error) {
	return r.runSplit(ctx, repoDir, false, args...)
}

func (r *Runner) RunGrep(ctx context.Context, repoDir string, args ...string) (string, string, error) {
	return r.runSplit(ctx, repoDir, true, args...)
}

func (r *Runner) runSplit(ctx context.Context, repoDir string, grep bool, args ...string) (string, string, error) {
	if err := r.acquire(ctx); err != nil {
		return "", "", err
	}
	defer r.release()

	var stderrBuf bytes.Buffer
	out, stderr, err := r.capture(ctx, repoDir, nil, false, &stderrBuf, args...)
	if r.configuredRepo == "" {
		return string(out), stderrBuf.String(), err
	}
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			return "", "", err
		}
		if exitErr.ExitCode() != 1 || len(out) != 0 {
			return "", "", ErrAnalysisGitRead
		}
		if len(stderr) == 0 {
			return "", "", err
		}
		if grep && !r.noLazyFetch && !missingGrepBlob.Match(stderr) {
			return "", "", r.confirmGrepMiss(ctx, repoDir, args...)
		}
		return "", "", ErrAnalysisGitRead
	}
	if missingGrepBlob.Match(stderr) {
		return "", "", ErrAnalysisGitRead
	}
	return string(out), "", nil
}

func (r *Runner) confirmGrepMiss(ctx context.Context, repoDir string, args ...string) error {
	offline := r.WithoutLazyFetch()
	stdout, stderr, err := offline.capture(ctx, repoDir, nil, false, &boundedStderr{}, args...)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var exitErr *exec.ExitError
	if len(stdout) == 0 && len(stderr) == 0 && errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return err
	}
	return ErrAnalysisGitRead
}

// Stream acquires the semaphore, starts a git command, and passes its stdout as
// an io.Reader to consume. The semaphore is held for the full duration.
//
// consume MUST fully drain the stdout reader before returning nil. Returning
// early closes the read end and may surface a broken-pipe error from git.
//
// The stdout read end is closed as soon as consume returns, so a descendant that
// inherited the pipe cannot hold the semaphore past the call.
func (r *Runner) Stream(ctx context.Context, repoDir string, consume func(stdout io.Reader) error, args ...string) error {
	if err := r.acquire(ctx); err != nil {
		return err
	}
	defer r.release()

	outPipe, err := newOutputPipe()
	if err != nil {
		return err
	}
	defer outPipe.closeAll()

	errPipe, err := newOutputPipe()
	if err != nil {
		return err
	}
	defer errPipe.closeAll()

	closeReads := func() {
		outPipe.closeRead()
		errPipe.closeRead()
	}

	commandCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := r.command(commandCtx, repoDir, args...)
	cmd.Stdout = outPipe.w
	cmd.Stderr = errPipe.w

	finish, err := r.start(commandCtx, cmd)
	if err != nil {
		return err
	}
	defer finish()
	outPipe.closeWrite()
	errPipe.closeWrite()

	var stderrBuf bytes.Buffer
	var stderrWG sync.WaitGroup
	stderrWG.Go(func() {
		var sink io.Writer = &stderrBuf
		if r.configuredRepo != "" {
			sink = io.Discard
		}
		_, _ = io.Copy(sink, errPipe.r)
	})

	// consume runs in its own goroutine so that a read blocked on an inherited
	// pipe can still be unblocked by the grace timer.
	consumeCh := make(chan error, 1)
	go func() { consumeCh <- consume(outPipe.r) }()

	stopGrace := startGrace(ctx, closeReads)

	consumeErr := <-consumeCh
	// The contract says consume drains stdout; closing here releases the child
	// if it did not and never blocks the caller on an unrelated descendant.
	outPipe.closeRead()

	if consumeErr != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	stderrWG.Wait()
	stopGrace()

	// A cancellation explains any read error it caused, so it takes precedence
	// instead of being masked by the transport error.
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if consumeErr != nil {
		return consumeErr
	}
	if waitErr != nil {
		if r.analysisExitError(waitErr) {
			return ErrAnalysisGitRead
		}
		if stderrBuf.Len() > 0 {
			return fmt.Errorf("%w: %s", waitErr, stderrBuf.String())
		}
		return waitErr
	}
	return nil
}
