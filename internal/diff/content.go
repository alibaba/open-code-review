// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/model"
)

// LoadSelectedContent populates the full-file fallback for comment resolution.
// Keep the same immutable revision for both batch reads and individual retries.
func LoadSelectedContent(parent context.Context, repo, head string, changes []model.Diff, runner *gitcmd.Runner) error {
	return loadSelectedContent(parent, repo, head, changes, runner, fileContentTimeout)
}

func loadSelectedContent(parent context.Context, repo, head string, changes []model.Diff, runner *gitcmd.Runner, timeout time.Duration) error {
	if err := parent.Err(); err != nil {
		return err
	}
	if !commitIDPattern.MatchString(head) {
		return errors.New("missing resolved review commit")
	}
	if runner == nil {
		runner = gitcmd.New(1)
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	resetSelectedContent(changes)
	const maxBatch = 64
	batch := make([]*model.Diff, 0, maxBatch)
	for i := range changes {
		if ctx.Err() != nil {
			break
		}
		d := &changes[i]
		if !d.ContentUnavailable {
			continue
		}
		// The minimum supported Git uses a newline-delimited batch protocol.
		if strings.ContainsAny(d.NewPath, "\r\n") {
			finalizeDiff(ctx, d, repo, head, runner)
			continue
		}
		batch = append(batch, d)
		if len(batch) == maxBatch {
			loadBatch(ctx, repo, head, batch, runner)
			batch = batch[:0]
		}
	}
	if len(batch) != 0 && ctx.Err() == nil {
		loadBatch(ctx, repo, head, batch, runner)
	}
	// The patch remains reviewable if only the fallback lookup timed out.
	if ctx.Err() != nil && parent.Err() == nil {
		fmt.Fprintln(os.Stderr, "[ocr] WARNING: full-file lookup timed out; some comments may only match within the diff")
	}
	return parent.Err()
}

// An error or deadline may leave some files unrequested. They must not
// retain content from an earlier lookup or look like known empty files.
func resetSelectedContent(changes []model.Diff) {
	for i := range changes {
		d := &changes[i]
		d.NewFileContent = ""
		d.ContentUnavailable = !d.IsDeleted && !d.IsBinary && d.NewPath != "/dev/null"
	}
}

func loadBatch(ctx context.Context, repo, head string, batch []*model.Diff, runner *gitcmd.Runner) {
	var input strings.Builder
	for _, d := range batch {
		input.WriteString(head)
		input.WriteByte(':')
		input.WriteString(d.NewPath)
		input.WriteByte('\n')
	}
	err := runner.StreamWithInput(ctx, repo, strings.NewReader(input.String()), func(src io.Reader) error {
		return readBatch(src, head, batch)
	}, "cat-file", "--batch")
	finishBatch(ctx, repo, head, batch, runner, err)
}

func finishBatch(ctx context.Context, repo, head string, batch []*model.Diff, runner *gitcmd.Runner, err error) {
	// A deadline interrupts an ordered stream. Keep fully framed objects, but
	// discard the batch on protocol or process errors before retrying.
	if err != nil && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		for _, d := range batch {
			d.NewFileContent = ""
			d.ContentUnavailable = true
		}
	}
	// Retry only after releasing the runner slot, even with --max-git-procs=1.
	for _, d := range batch {
		if ctx.Err() != nil {
			return
		}
		if d.ContentUnavailable {
			finalizeDiff(ctx, d, repo, head, runner)
		}
	}
}

func readBatch(src io.Reader, head string, batch []*model.Diff) error {
	r := bufio.NewReader(src)
	for _, d := range batch {
		line, err := r.ReadSlice('\n')
		if err != nil {
			return err
		}
		if string(line) == head+":"+d.NewPath+" missing\n" {
			continue
		}
		oid, length, ok := strings.Cut(string(line[:len(line)-1]), " blob ")
		size, err := strconv.ParseInt(length, 10, 64)
		if !ok || !commitIDPattern.MatchString(oid) || err != nil || size < 0 {
			return errors.New("unexpected git cat-file header")
		}
		var content strings.Builder
		if _, err := io.CopyN(&content, r, size); err != nil {
			return err
		}
		if sep, err := r.ReadByte(); err != nil || sep != '\n' {
			return errors.New("missing git cat-file delimiter")
		}
		d.NewFileContent = content.String()
		d.ContentUnavailable = false
	}
	// Each batch owns one process. os/exec closes stdin after copying the
	// finite request, so any output before EOF here is an extra response.
	if _, err := r.ReadByte(); err != io.EOF {
		return errors.New("unexpected trailing git cat-file output")
	}
	return nil
}
