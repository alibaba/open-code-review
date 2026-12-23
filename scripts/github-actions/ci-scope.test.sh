#!/usr/bin/env bash

# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors

set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/ci-scope.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export GIT_CONFIG_GLOBAL=/dev/null
git init -q "$tmp/repo"
cd "$tmp/repo"
git config user.name CI
git config user.email ci@example.com

commit_files() {
  local path
  for path in "$@"; do
    mkdir -p "$(dirname "$path")"
    echo fixture >> "$path"
  done
  git add -A
  git commit -qm fixture
}

expect_go() {
  local expected=$1 base=$2 actual
  actual=$(bash "$script" "$base")
  if [[ "$actual" != "run_go=$expected" ]]; then
    echo "Expected run_go=$expected, got $actual for base $base" >&2
    git show --oneline --name-only HEAD >&2
    exit 1
  fi
}

commit_files README.md acp/go.mod
start=$(git rev-parse HEAD)
expect_go true "$start"
expect_go true ''
expect_go true 0000000000000000000000000000000000000000

commit_files pages/package.json pages/smoke-build.mjs extensions/vscode/src/main.ts \
  extensions/frontend/style.css extensions/idea/Plugin.kt examples/ci.yml imgs/logo.svg \
  acp/cmd/main.go README.md docs/i18n/README.id-ID.md $'pages/file\nwith spaces.ts'
expect_go false "$start"

for path in cmd/ocr/main.go internal/viewer/static/style.css internal/config/template/prompts/example.md \
  go.mod go.sum .github/workflows/ci.yml bin/ocr.js package.json unknown/file \
  extensions/frontend/src/shared/providers.generated.ts extensions/idea/src/ProviderNames.generated.kt \
  pages/src/content/docs/en/{cli-reference,review-rules,integrations/delegate}.md \
  pages/go.mod acp/go.mod examples/new.go; do
  commit_files "$path" pages/index.html
  expect_go true "$(git rev-parse HEAD^)"
done

git mv internal/viewer/static/style.css pages/style.css
commit_files
expect_go true "$(git rev-parse HEAD^)"

git rm -q acp/go.mod
commit_files
expect_go true "$(git rev-parse HEAD^)"
commit_files acp/cmd/main.go
expect_go true "$(git rev-parse HEAD^)"

before=$(git rev-parse HEAD)
commit_files pages/index.html
commit_files imgs/logo.svg
expect_go true "$start"
git clone -q --no-local --depth=2 . "$tmp/shallow"
cd "$tmp/shallow"
expect_go false "$before"
git remote remove origin
expect_go true "$start" 2>"$tmp/fetch-error"
grep -q 'Cannot resolve the CI base' "$tmp/fetch-error"

echo 'CI path selection passed.'
