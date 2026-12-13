// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/knowledge"
	"github.com/alibaba/open-code-review/internal/tool"
	"github.com/spf13/cobra"
)

func openMemory(ctx context.Context, database, repo string, runner *gitcmd.Runner, write bool) (*knowledge.Store, error) {
	identity := diff.NewWorkspaceProvider(repo, runner).RemoteIdentity(ctx)
	if identity == "" {
		common, err := runner.Output(ctx, repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
		if err != nil {
			return nil, err
		}
		identity = "local:" + filepath.Clean(strings.TrimSpace(string(common)))
	}
	return knowledge.Open(ctx, database, identity, write)
}

type memoryOpener func(*cobra.Command, bool) (*knowledge.Store, knowledge.Tree, error)

type memoryAction func(context.Context, *knowledge.Store, knowledge.Tree, []string) (any, error)

// Each subcommand owns one store for its selected repository and revision.
// Revoke has no response body. All other successful operations emit JSON.
func (open memoryOpener) run(write bool, action memoryAction) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		store, tree, err := open(cmd, write)
		if err != nil {
			return err
		}
		defer store.Close()
		out, err := action(cmd.Context(), store, tree, args)
		if err != nil || out == nil {
			return err
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(out)
	}
}

func newMemoryCommand() *cobra.Command {
	var database, repoDir, ref string
	root := &cobra.Command{Use: "memory", Short: "Manage versioned repository evidence for review"}
	root.PersistentFlags().StringVar(&database, "memory-db", "", "trusted SQLite memory database path")
	root.PersistentFlags().StringVar(&repoDir, "repo", "", "Git repository (default: current directory)")
	root.PersistentFlags().StringVar(&ref, "ref", "HEAD", "commit at which to read the evidence")
	_ = root.MarkPersistentFlagRequired("memory-db")
	open := memoryOpener(func(cmd *cobra.Command, write bool) (*knowledge.Store, knowledge.Tree, error) {
		var tree knowledge.Tree
		repo, err := resolveRepoDir(repoDir)
		if err != nil {
			return nil, tree, err
		}
		runner := gitcmd.New(1)
		oid, err := runner.Output(cmd.Context(), repo, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
		if err != nil {
			return nil, tree, fmt.Errorf("resolve memory revision %q: %w", ref, err)
		}
		tree = knowledge.Tree{Repo: repo, Commit: strings.TrimSpace(string(oid)), Git: runner}
		s, err := openMemory(cmd.Context(), database, repo, runner, write)
		return s, tree, err
	})
	for _, name := range []string{"learn", "decide"} {
		var scope, prop, review, finding, reason, lines, expires string
		cmd := &cobra.Command{Use: name + " <schema.json>", Args: exactArgs(1), Short: "Extract direct property const and enum constraints from a committed JSON schema"}
		if name == "decide" {
			cmd.Use = "decide <evidence-file>"
			cmd.Short = "Record a review-local decision backed by a committed file"
			cmd.Flags().StringVar(&scope, "scope", "", "reviewed file relative to the repository")
			cmd.Flags().StringVar(&lines, "evidence-lines", "", "source lines supporting the decision, e.g. 15-20")
			cmd.Flags().StringVar(&expires, "expires-at", "", "expire this review decision at an RFC3339 timestamp")
			cmd.Flags().StringVar(&review, "review-id", "", "PR, MR or local review identifier")
			cmd.Flags().StringVar(&finding, "finding", "", "review finding that was discussed")
			cmd.Flags().StringVar(&reason, "reason", "", "why this finding needs no change")
			for _, flag := range []string{"review-id", "finding", "reason"} {
				_ = cmd.MarkFlagRequired(flag)
			}
		} else {
			cmd.Flags().StringVar(&scope, "scope", "", "repository-relative file or directory governed by the schema")
			cmd.Flags().StringVar(&prop, "property", "", "select one named schema property")
		}
		_ = cmd.MarkFlagRequired("scope")
		cmd.RunE = open.run(true, func(ctx context.Context, s *knowledge.Store, tree knowledge.Tree, args []string) (any, error) {
			if name == "learn" {
				return s.Learn(ctx, tree, args[0], scope, prop)
			}
			start, end, err := parseEvidenceLines(lines)
			if err != nil {
				return nil, err
			}
			fact, err := tree.DecideWithCitation(ctx, args[0], scope, review, finding, reason, start, end)
			if err != nil {
				return nil, err
			}
			if expires != "" {
				until, err := time.Parse(time.RFC3339, expires)
				if err != nil {
					return nil, fmt.Errorf("parse --expires-at: %w", err)
				}
				fact.ExpiresAt = until.UTC().Format(time.RFC3339)
			}
			facts := []knowledge.Fact{fact}
			return facts, s.Save(ctx, facts)
		})
		root.AddCommand(cmd)
	}
	var review, search, asOf string
	list := &cobra.Command{Use: "list", Args: cobra.NoArgs, Short: "Show recorded evidence and its status at the selected commit", RunE: open.run(false, func(ctx context.Context, s *knowledge.Store, tree knowledge.Tree, _ []string) (any, error) {
		var err error
		tree.Now, err = parseMemoryTime(asOf)
		if err != nil {
			return nil, err
		}
		facts, err := s.ListAt(ctx, review, "", tree.Now)
		if err != nil {
			return nil, err
		}
		checked, err := tree.Check(ctx, facts)
		if err != nil {
			return nil, err
		}
		if search != "" {
			// Compute conflicts before narrowing output to the matching text.
			matches, err := s.ListAt(ctx, review, search, tree.Now)
			if err != nil {
				return nil, err
			}
			ids := make(map[string]bool, len(matches))
			for _, f := range matches {
				ids[f.ID] = true
			}
			checked = slices.DeleteFunc(checked, func(c knowledge.Checked) bool {
				if c.ReviewReply != nil {
					return !strings.Contains(strings.ToLower(c.Finding+"\n"+c.Reason+"\n"+c.Scope), strings.ToLower(search))
				}
				if c.Category == knowledge.CategoryDiscussionSource {
					return !c.MatchesDiscussionSearch(search)
				}
				return !ids[c.ID]
			})
		}
		return checked, nil
	})}
	list.Flags().StringVar(&review, "review-id", "", "also include decisions from this review")
	list.Flags().StringVar(&search, "search", "", "literal full-text phrase (at least three characters)")
	list.Flags().StringVar(&asOf, "as-of", "", "evaluate evidence and feedback at this RFC3339 timestamp")
	root.AddCommand(list, &cobra.Command{Use: "revoke <id>", Args: exactArgs(1), Short: "Withdraw a memory from future reviews", RunE: open.run(true, func(ctx context.Context, s *knowledge.Store, _ knowledge.Tree, args []string) (any, error) {
		return nil, s.Revoke(ctx, args[0])
	})})
	root.AddCommand(newMemorySync(open), newMemoryFeedback(open))
	return root
}

func reviewMemory(ctx context.Context, cc *commonContext, opts reviewOptions, code *reviewCodeTools) (knowledge.Snapshot, error) {
	if opts.memoryDB == "" {
		return nil, nil
	}
	s, err := openMemory(ctx, opts.memoryDB, cc.RepoDir, cc.GitRunner, false)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	review := opts.reviewID
	if review == "" && len(opts.memoryDiscussions) == 1 {
		review = knowledge.DiscussionReviewID(opts.memoryDiscussions[0])
	}
	facts, err := s.ListAt(ctx, review, "", opts.memoryTime)
	if err != nil {
		return nil, err
	}
	tree := reviewMemoryTree(cc, opts, code)
	tree.ProposalRepliesOnly = opts.reviewID == "" && review != ""
	if cc.FileFilter != nil {
		facts = slices.DeleteFunc(facts, func(f knowledge.Fact) bool {
			// Resolve note editions first, including edits that moved out of the
			// selected files. The tree checks the current root and reply scopes.
			return f.ReviewReply == nil && (cc.FileFilter.IsUserExcluded(f.Scope) || slices.ContainsFunc(f.EvidencePaths(), cc.FileFilter.IsUserExcluded))
		})
	}
	return tree.ReviewSnapshot(ctx, code.resolution.ResolvedBase, facts)
}

func reviewMemoryTree(cc *commonContext, opts reviewOptions, code *reviewCodeTools) knowledge.Tree {
	tree := knowledge.Tree{Repo: cc.RepoDir, Git: cc.GitRunner, Commit: code.resolution.ResolvedHead, Workspace: code.reader.Mode == tool.ModeWorkspace, Now: opts.memoryTime}
	if code.snapshot != nil {
		tree.Commit, tree.Git = code.snapshot.Head, code.snapshot.Runner
	} else if tree.Workspace {
		tree.Commit = code.resolution.ResolvedBase
	}
	if cc.FileFilter != nil {
		tree.AllowPath = func(p string) bool { return !cc.FileFilter.IsUserExcluded(p) }
	}
	return tree.WithoutDiscussionExports(opts.memoryDiscussions)
}
