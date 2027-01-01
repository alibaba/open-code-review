---
title: Session Viewer
---

```bash
ocr viewer
```

Open the printed URL (default `http://localhost:5483`) if the browser does not open. Choose the repository, then a session ID. Check the branch, files and token usage before reading the findings. Stop the server with `Ctrl+C`.

## Review comments

![Review comments](/images/viewer-finding.png)

Below the task lanes, the session page lists every finding the review
produced as **comment cards**, grouped by file, showing the comment
text, its existing/suggested code where present, and severity/category
badges. Chips on the filter bar narrow the list by severity or category.
Twenty comments fit on a page; the pager stays hidden when there is
only one. Changing a severity or category filter returns to page 1;
marking a finding, toggling **Hide marked**, or clearing marks keeps
the current page where it still exists.

### Marking findings as you fix them

Each card carries three buttons — **Fixed** / **Ignored** /
**Clear** — that set a per-comment mark:

- Marks are mutually exclusive: setting one replaces another, and
  **Clear** removes it. The current state shows as a colored chip on
  the card.
- **Hide marked** (on by default, remembered per browser) keeps marked
  cards out of the way while you work through what is left. The toolbar
  counts how many are marked and hidden; switch the toggle off any time
  to see everything again.
- **Clear all marks** resets the whole session at once.

Marks are viewer state, not review data — the viewer itself stays
read-only:

- They are stored in your browser's `localStorage`, scoped to the
  session page. The viewer never rewrites a session JSONL and exposes no
  write API at all; the only files it writes on the server are the derived
  session list cache files described below.
- Marks belong to one session **and one browser**: another browser or
  machine sees the session unmarked, and clearing the browser's storage
  for the site starts it over.
- Re-running a review of the same change produces a new session, which
  starts unmarked.

### Session list cache {#session-list-cache}

Opening a repository's session list can write derived cache files into
that repository's session directory (`<OCR_HOME>/sessions/<repository>/`).
They hold what a listing would otherwise recompute by parsing journals,
and they are not review data:

- `.ocr-viewer-v1.cache` is the summary snapshot, and
  `.ocr-viewer-v1.cache.guard` is the empty lock file that serialises
  publication of a new one. A `.ocr-viewer-v1.cache.tmp` file exists only
  while a new snapshot is being written. Removing any of them loses no
  review.
- Only stable, ended journals of at least 64 KiB are eligible. A journal
  still being written, an aborted run, or one below that size is parsed
  on every listing instead.
- Invalidation is best effort. An entry is reused while the journal's
  fingerprint still matches — device and file identity, size,
  modification and change time, and a checksum of the first and last
  512 bytes — and is re-parsed when it does not. An edit confined to the
  middle of a large journal is caught only if the metadata changes.
- A read-only session directory still works: the listing parses the
  journals and skips the cache write.
- To rebuild a stale list, remove only `.ocr-viewer-v1.cache` and reopen
  the list. Leave `.ocr-viewer-v1.cache.guard`, the `*.jsonl` journals,
  and the separate CLI cache `.ocr-list-v1.cache` in place.

## Compare two reviews {#compare}

Select **Check** next to a session to compare it with the previous run. Compare the same scope. If the later run has no coverage record, findings that were not rechecked may appear as resolved.

| Bucket | Meaning |
|---|---|
| New | Only the later run reported it. |
| Persisting | Both runs reported it. |
| Resolved | Only the earlier run reported it, and the later run did review that file. |
| Not reviewed | Only the earlier run reported it, and the later run never looked at that file. Nobody re-checked it, so it is not resolved. |

## Privacy

Local session records can contain source code, prompts and responses. Restrict access to the storage directory and keep the viewer on localhost unless you intend to share the history.

## Opening the browser

```bash
ocr viewer --open=never
```

`--open=auto` · `--open=always` · `--open=never`

> **DNS-rebinding protection.** The viewer checks the `Host` header
> against a loopback allowlist (`localhost`, `127.0.0.1`, `::1`). A
> concrete bind host (e.g. `--addr 192.168.1.10:5483`) is added
> automatically, but **wildcard** binds (`:3000`, `0.0.0.0`, `::`) are
> not — reaching the UI from a LAN IP or hostname then returns
> `forbidden host`. To expose a wildcard bind, set
> `OCR_VIEWER_ALLOWED_HOSTS` to a comma-separated list of allowed
> hostnames (e.g. `OCR_VIEWER_ALLOWED_HOSTS=box.local,192.168.1.10`).

[Advanced Configuration](../advanced-configuration/) · [CLI Reference](../cli-reference/)
