#!/usr/bin/env bash

# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors

set -euo pipefail

only_independent_changes() {
  local path seen=false
  while IFS= read -r -d '' path; do
    case "$path" in
      # Removing a module boundary can bring packages back into ./...
      acp/go.mod|pages/go.mod) return 1 ;;
      acp/*) [[ -f acp/go.mod ]] || return 1 ;;
      *.go|*/go.mod|*/go.sum) return 1 ;;
      # The root generator and Go contract tests read these files directly.
      extensions/*/providers.generated.ts|extensions/*/ProviderNames.generated.kt) return 1 ;;
      pages/src/content/docs/generated/providers.json) return 1 ;;
      pages/src/content/docs/*/cli-reference.md|pages/src/content/docs/*/review-rules.md|pages/src/content/docs/*/integrations/delegate.md) return 1 ;;
      */open-code-review-delegate/SKILL.md|plugins/*/commands/delegate-review.md) return 1 ;;
      skills/open-code-review/*|plugins/open-code-review/*|scripts/github-actions/test_review_pr.py) ;;
      .agents/plugins/marketplace.json|.claude-plugin/marketplace.json|.kimi-plugin/plugin.json|.antigravity-plugin/*) ;;
      pages/*|extensions/*|examples/*|imgs/*|docs/i18n/*.md) ;;
      README.md|CONTRIBUTING.md|ASSURANCE_CASE.md|CODE_OF_CONDUCT.md|GOVERNANCE.md|ROADMAP.md) ;;
      AGENTS.md|CLAUDE.md|.claude/commands/*.md|.github/*.md|LICENSE|.gitignore) ;;
      *) return 1 ;;
    esac
    seen=true
  done
  [[ "$seen" == true ]]
}

base=${1:-}
if [[ ! "$base" =~ ^[0-9a-f]{40}$ || "$base" =~ ^0+$ ]]; then
  echo 'run_go=true'
  exit 0
fi

# A multi-commit push can start outside the shallow checkout.
if ! git cat-file -e "$base" && ! git fetch --no-tags --depth=1 origin "$base"; then
  echo '::warning::Cannot resolve the CI base; running all Go jobs.' >&2
  echo 'run_go=true'
  exit 0
fi

# Inspect both sides of moves. A failed or empty diff must never skip tests.
if git diff --no-renames --name-only -z "$base" HEAD -- | only_independent_changes; then
  echo 'run_go=false'
else
  echo 'run_go=true'
fi
