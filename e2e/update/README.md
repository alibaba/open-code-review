# Update E2E harness

This directory verifies `ocr update` end to end with real package managers.
It builds an older and a newer version from this source tree, publishes them
to a local npm registry and a temporary Homebrew tap, installs the older
version the way a user would, runs `ocr update`, and checks the resulting
installation through the same entry point.

## What runs where

| Runner | Suites | Real package manager |
| --- | --- | --- |
| `ubuntu-latest` | `npm` | npm 11 against a local registry |
| `macos-latest` | `auto` (npm + brew + multi) | npm and Homebrew (real `/opt/homebrew` or `/usr/local`) |
| `windows-latest` | `npm` | npm 11 and the `.cmd` shims |

The workflow is `.github/workflows/e2e-update.yml`. It runs on pushes to
`feat/ocr-update` and on `workflow_dispatch`, uploads logs, captures, and
rendered terminal images as artifacts, and never publishes anything outside the
runner.

## Versions and packages

Both versions are built from the checked-out source with `go build`:

```
go build -ldflags "-s -w -X main.Version=v<version> -X main.GitCommit=<sha> -X main.BuildDate=<date>" ./cmd/opencodereview
```

The harness packs the same npm package layout the release workflow publishes
(root package plus the host platform package, version and optionalDependencies
pinned) with `npm pack`, and serves those tarballs from a tiny registry
implemented in `lib.mjs`. For Homebrew, the same binary is placed in a tarball
and installed by a temporary tap formula (`e2e/tap/open-code-review`). The
formula mirrors the published one (binary installed as `ocr`), but uses
prebuilt tarballs so two versions can be served without an upstream release.

## Suites

### npm

- `npm/basic-upgrade`: old global npm install -> `ocr update` -> new version,
  verified through `ocr version`, package metadata, platform package, and the
  native binary hash.
- `npm/already-up-to-date`: latest copy -> `ocr update` exits 0 without
  downloading or reinstalling anything.
- `npm/no-update-env`: `OCR_NO_UPDATE=1` skips the background check but an
  explicit `ocr update` still upgrades.
- `npm/missing-native-binary`: old copy with the native binary removed is
  repaired by the upgrade; a latest copy with a missing native binary (or
  missing platform package) is reinstalled and verified instead of being
  reported as up to date.
- `npm/manual-binary-untouched`: a binary in a manual install path (the
  install-script layout) refuses to update, prints the manual instructions, and
  stays byte-for-byte unchanged.
- `npm/multiple-node-envs`: two isolated Node/npm environments (NVM-style).
  PATH selects which copy updates; the other copy stays unchanged. The second
  copy is then updated through its absolute path.
- `npm/concurrent-update`: two `ocr update` processes run at once; exactly one
  performs the install and the other reports the lock.
- `npm/failed-update-retry`: a registry failure fails `ocr update`, releases
  the lock, and a retry succeeds.
- `npm/interrupted-update-retry`: a killed `ocr update` leaves a stale lock
  that the next run reclaims.

### brew (macOS)

- `brew/basic-upgrade`: old Homebrew install -> `ocr update` -> new version,
  then a second run reports up to date.
- `brew/multiple-versions-and-keg-entry`: after an upgrade both kegs remain in
  the Cellar; invoking the old keg binary while the prefix entry is linked to
  the new keg verifies through the linked entry and does not downgrade.
- `brew/tampered-linked-entry`: a `bin/ocr` symlink pointing outside the keg
  is rejected before any command runs.
- `brew/no-update-env`: `OCR_NO_UPDATE=1` does not disable explicit Homebrew
  updates.
- `brew/concurrent-update`: concurrent updates; only one runs `brew upgrade`.
- `brew/failed-update-retry`: a failed `brew upgrade` releases the lock and a
  retry succeeds.

### multi (macOS)

- `multi/npm-brew-path-and-absolute`: npm and Homebrew installed on one
  machine. PATH selects which installation updates; invoking each absolute
  path updates only that copy.

## Running locally

```
node e2e/update/run.mjs --suite npm --work-dir /tmp/ocr-e2e
node e2e/update/render.mjs --dir /tmp/ocr-e2e/results
```

Use `--suite auto` (default) to run every suite available on the host,
`--only <substring>` to filter scenarios, and `--old`/`--new` to change the
built versions (default `1.15.0` / `1.16.0`). The results directory contains
`summary.json`, `summary.md`, per-scenario `logs/`, `captures/` for the
transcripts rendered as screenshots, and `screenshots/` when the renderer runs.

## Notes and limits

- The npm registry is a local test registry (the real npm client talks to it).
  Homebrew uses the real `brew` binary and tap mechanism with a temporary tap.
- Old and new versions are builds of this branch with different stamped
  versions; the update logic under test is this branch's code. Published
  releases prior to this feature do not have an `ocr update` command.
- On npm 11.19 the CLI warns that the package's `postinstall` script is not
  covered by `allowScripts` and skips it; the native binary still comes from the
  platform package, which is what the update flow verifies.
- npm probes pass `OCR_NO_UPDATE=1` so background checks cannot race an
  explicit `ocr update` in the harness.
- The screenshots are terminal-style renderings of the captured command
  output, because GitHub-hosted runners are headless.
