#!/usr/bin/env python3

# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors

"""Post an OpenCodeReview result onto an Azure DevOps pull request.

Reads the JSON emitted by `ocr review --format json` and publishes it through
the pull request threads API:

  - a finding with a line range becomes an active thread on those lines. Of
    several findings on the same lines, only the most severe one is posted;
  - a finding that overlaps an earlier thread by at least half is not posted
    until the commented code is edited, whatever the status of that thread;
  - one closed thread holds the summary, plus every finding that could not be
    placed on a line, such as one about deleted code. Later runs edit it, or
    replace it after posting new findings, so that it stays above them.

The predefined pipeline variables identify the pull request. Only
SYSTEM_ACCESSTOKEN has to be mapped into the step explicitly.

Standard library only, so it runs on any agent with Python 3.7 or later.
"""

import argparse
import hashlib
import http.client
import json
import os
import re
import subprocess
import sys
import time
import urllib.error
import urllib.request

API_VERSION = "7.1"
MAX_ATTEMPTS = 3
# http.client raises errors of its own, for example when an answer is cut off.
NETWORK_ERRORS = (OSError, http.client.HTTPException)
# Azure DevOps rejects a comment above 150,000 UTF-16 units. Python counts an emoji once, not twice.
MAX_COMMENT_LEN = 140_000
TRUNCATED = "\n\n[truncated]"
MAX_LISTED_FILES = 20
# The largest offset stands for the end of the line, as in the threads Azure DevOps returns.
END_OF_LINE = 2**31 - 1
# Line ranges that overlap by at least half count as the same lines.
OVERLAP_THRESHOLD = 0.5
SEVERITY_ORDER = {"critical": 0, "high": 1, "medium": 2, "low": 3}
# First line of the summary, hidden, so that a later run recognizes it and the push it is about.
SUMMARY_MARKER = "<!-- ocr-summary push={} -->"
# The first line of a finding starts with this, hidden as well.
INLINE_PREFIX = "<!-- ocr-inline "
CLEAN_STATUSES = ("complete", "success")
REQUIRED_ENV = (
    "SYSTEM_COLLECTIONURI",
    "SYSTEM_TEAMPROJECTID",
    "BUILD_REPOSITORY_ID",
    "SYSTEM_PULLREQUEST_PULLREQUESTID",
    "SYSTEM_PULLREQUEST_SOURCECOMMITID",
    "SYSTEM_ACCESSTOKEN",
)

# Injectable so tests can run without real delays; production uses time.sleep.
_sleep = time.sleep


def log(message):
    print(message, file=sys.stderr)


def same_place(a, b):
    overlap = min(a[1], b[1]) - max(a[0], b[0]) + 1
    union = max(a[1], b[1]) - min(a[0], b[0]) + 1
    return overlap / union >= OVERLAP_THRESHOLD


def code_at(commit, path, span):
    file = subprocess.run(["git", "cat-file", "blob", f"{commit}:{path.lstrip('/')}"],
                          stdout=subprocess.PIPE).stdout  # git's errors go to the log
    return b"\n".join(file.split(b"\n")[span[0] - 1:span[1]])


def bare_lines(code):
    """Return the lines as OCR compares them: without blank lines, indentation and diff markers."""
    lines = (re.sub(r"^\+?-?", "", line.strip()).strip() for line in code.split("\n"))
    return [line for line in lines if line]


def inline_marker(code):
    """Return the hidden first line of a finding: a hash of the code it is on.

    It changes once these lines are edited, but not when they only move.
    """
    return f"{INLINE_PREFIX}{hashlib.sha256(code).hexdigest()[:16]} -->"


def fenced(code, inline):
    """Fence code with more backticks than any run it contains.

    The pull request page can apply a `suggestion` block to the lines of an
    inline comment, but it reads three backticks only.
    """
    longest = max((len(run) for run in re.findall(r"`+", code)), default=0)
    fence = "`" * max(3, longest + 1)
    return f"{fence}{'suggestion' if inline and len(fence) == 3 else ''}\n{code.rstrip()}\n{fence}"


def format_finding(comment, inline=True):
    labels = [str(comment[key]) for key in ("category", "severity") if comment.get(key)]
    parts = [f"**[{' · '.join(labels)}]**"] if labels else []
    parts.append(comment.get("content") or "")
    quoted, suggestion = comment.get("existing_code"), comment.get("suggestion_code")
    if quoted and not inline:
        parts.append("**Code:**\n" + fenced(quoted, inline))
    if suggestion and suggestion != quoted:
        parts.append("**Suggestion:**\n" + fenced(suggestion, inline))
    return "\n\n".join(parts)


def format_status(result, commit):
    """State how far the review got, naming the files it did not cover."""
    status = result.get("status") or "unknown"
    coverage = (result.get("manifest") or {}).get("coverage") or {}
    selected = coverage.get("selected") or []
    failed = coverage.get("failed") or []

    line = f"**OpenCodeReview: {status.replace('_', ' ')}**"
    if status not in CLEAN_STATUSES and status != "skipped":
        line = "⚠️ " + line
    if selected:
        covered = len(coverage.get("completed") or []) + len(coverage.get("reused") or [])
        line += f" · {covered} of {len(selected)} selected files covered"
    line += f" · commit {commit[:8]}"

    parts = [line]
    if not selected and status not in CLEAN_STATUSES and result.get("message"):
        parts.append(result["message"])
    if failed:
        rows = [f"- `{item.get('path')}`: {item.get('reason') or item.get('classification')}"
                for item in failed[:MAX_LISTED_FILES]]
        if len(failed) > MAX_LISTED_FILES:
            rows.append(f"- and {len(failed) - MAX_LISTED_FILES} more")
        parts.append("Not reviewed:\n\n" + "\n".join(rows))
    return "\n\n".join(parts)


def format_summary(result, commit, posted, skipped, unplaced):
    parts = [format_status(result, commit)]
    total = posted + skipped + len(unplaced)
    if total:
        counts = ((posted, "posted inline"),
                  (skipped, "on lines that already have a comment"),
                  (len(unplaced), "not placed on a line"))
        detail = ", ".join(f"{n} {where}" for n, where in counts if n)
        parts.append(f"{total} finding{'' if total == 1 else 's'}: {detail}.")
    elif result.get("status") in CLEAN_STATUSES and not result.get("warnings"):
        parts.append("No issues found.")
    if result.get("warnings"):
        rows = [f"- `{w['file']}`: {w.get('message')}" if w.get("file") else f"- {w.get('message')}"
                for w in result["warnings"]]
        parts.append("⚠️ Warnings:\n\n" + "\n".join(rows))
    for location, reason, comment in unplaced:
        parts.append(f"---\n\n`{location}`\n\n⚠️ Could not be posted inline: {reason}\n\n"
                     f"{format_finding(comment, inline=False)}")
    return "\n\n".join(parts)


def mark(marker, body):
    room = MAX_COMMENT_LEN - len(marker) - 1
    if len(body) > room:
        body = body[:room - len(TRUNCATED)] + TRUNCATED
    return f"{marker}\n{body}"


class ApiError(Exception):
    """A failed Azure DevOps call. `code` is 0 when no complete response arrived."""

    def __init__(self, code, message):
        super().__init__(message)
        self.code = code


class PullRequest:
    """The threads of one pull request, through the Azure DevOps REST API."""

    def __init__(self, url, token):
        self.url = url
        self.token = token

    def call(self, method, path, body=None):
        url = f"{self.url}{path}{'&' if '?' in path else '?'}api-version={API_VERSION}"
        data = None if body is None else json.dumps(body).encode("utf-8")
        status = None
        for attempt in range(1, MAX_ATTEMPTS + 1):
            request = urllib.request.Request(url, data=data, method=method)
            # Unredirected, so that a redirect to another host never gets the token.
            request.add_unredirected_header("Authorization", f"Bearer {self.token}")
            request.add_header("Content-Type", "application/json")
            try:
                with urllib.request.urlopen(request, timeout=30) as response:
                    status = response.status
                    raw = response.read().decode("utf-8", "replace")
                break
            except urllib.error.HTTPError as error:
                # A rate-limited request was refused before it was handled, and only
                # POST adds a comment, so repeating these cannot post twice.
                repeatable = error.code == 429 or (error.code >= 500 and method != "POST")
                if not repeatable or attempt == MAX_ATTEMPTS:
                    raise ApiError(error.code, f"HTTP {error.code}: {error_message(error)}") from error
                _sleep(retry_delay(error.headers, attempt))
            except NETWORK_ERRORS as error:
                if status == 200 and method != "GET":
                    return None  # The write was accepted. Only the rest of the answer is missing.
                if method == "POST" or attempt == MAX_ATTEMPTS:
                    cause = getattr(error, "reason", None) or error  # without "<urlopen error ...>"
                    raise ApiError(0, f"cannot reach {self.url}: {cause}") from error
                _sleep(2 ** attempt)
        if method == "DELETE":
            return None  # The answer has no body.
        try:
            return json.loads(raw)
        except ValueError:
            # An invalid token gets a sign-in page with a 2xx status, not a 401.
            raise ApiError(status, "expected JSON, got a web page. "
                                   "Azure DevOps answers an invalid token with its sign-in page") from None

    def reviewed_push(self, commit):
        """Return the push that ended with `commit`, the newest push, and the changed files.

        Pushes are given by their number. The files are those of the whole pull
        request, as a dict of path to tracking id.
        """
        commits = {push["id"]: push["sourceRefCommit"]["commitId"]
                   for push in self.call("GET", "/iterations")["value"]}
        if commit not in commits.values():
            sys.exit(f"error: commit {commit} is not the last commit of any push to this pull request, "
                     "so nothing was posted.")
        push = max(number for number in commits if commits[number] == commit)
        changes = self.call("GET", f"/iterations/{push}/changes?$top=2000")["changeEntries"]
        return push, max(commits), {change["item"]["path"]: change["changeTrackingId"] for change in changes}

    def own_threads(self, push, newest, commit, files):
        """Return what earlier runs of this script left on the pull request.

        That is the summary to update, as (thread id, comment id) or None, the push
        of the newest one, and the (path, span) of every finding on unchanged code.
        """
        summary, summarized, places = None, 0, []
        # Both parameters are needed to get the lines as they are after `push`.
        threads = self.call("GET", f"/threads?$iteration={push}&$baseIteration={push}")["value"]
        for thread in sorted(threads, key=lambda thread: thread["id"]):  # the newest summary counts
            first, *replies = thread.get("comments") or [{}]
            body = first.get("content") or ""
            context = thread.get("threadContext") or {}
            marker = re.match(SUMMARY_MARKER.format(r"(\d{1,9})"), body)
            if marker and int(marker[1]) <= newest:  # anyone who can comment can write a marker
                summarized = int(marker[1])
                # Once someone has replied to it, it stays as it is and a new one is posted.
                replied = any(not reply.get("isDeleted") for reply in replies)
                summary = None if replied else (thread["id"], first["id"])
            # Another tool's thread may lack an end line, so only the script's own are read.
            elif body.startswith(INLINE_PREFIX) and context.get("rightFileStart"):
                path = context["filePath"]
                span = context["rightFileStart"]["line"], context["rightFileEnd"]["line"]
                # A later push may have removed the file from the pull request.
                if path in files and body.startswith(inline_marker(code_at(commit, path, span))):
                    places.append((path, span))
        return summary, summarized, places

    def add_thread(self, body, status, context=None, push_context=None):
        self.call("POST", "/threads", {
            "comments": [{"parentCommentId": 0, "content": body, "commentType": "text"}],
            "status": status,
            "threadContext": context,
            "pullRequestThreadContext": push_context,
        })

    def save_summary(self, existing, body, replace):
        if existing:
            thread, comment = existing
            try:
                if not replace:
                    return self.call("PATCH", f"/threads/{thread}/comments/{comment}", {"content": body})
                self.call("DELETE", f"/threads/{thread}/comments/{comment}")
            except ApiError as error:
                # Another account wrote it, for example before the job authorization scope
                # changed. Editing it is refused with a 403, deleting it with a 400.
                if error.code not in (400, 403):
                    raise
        # Closed, so that the summary never blocks a "check for comment resolution" policy.
        self.add_thread(body, "closed")


class DryRun(PullRequest):
    """Prints the requests that would change a pull request without comments."""

    def __init__(self, files):
        super().__init__("", "")
        self.files = files

    def call(self, method, path, body=None):
        print(json.dumps({"method": method, "path": path, "body": body},
                         ensure_ascii=False, indent=2))

    def reviewed_push(self, commit):
        return 1, 1, dict.fromkeys(self.files, 1)

    def own_threads(self, push, newest, commit, files):
        return None, 0, []


def error_message(error):
    raw = ""
    try:
        raw = error.read().decode("utf-8", "replace").strip()
        return json.loads(raw)["message"]
    except (*NETWORK_ERRORS, ValueError, KeyError, TypeError):
        # Not the start of a web page, because the message also goes into the summary.
        return raw[:300] if raw and "<" not in raw[:300] else str(error.reason)


def retry_delay(headers, attempt):
    try:
        return min(float(headers.get("Retry-After")), 60)
    except (TypeError, ValueError):
        return 2 ** attempt


def publish(result, pull_request, commit):
    """Post the findings, then the summary. Return what was done."""
    push, newest, files = pull_request.reviewed_push(commit)
    summary, summarized, places = pull_request.own_threads(push, newest, commit, files)
    # A newer push alone does not stop this run: Azure DevOps may start no review
    # for a push that leaves the code unchanged.
    if summarized > push:
        return "A newer push has already been reviewed, so nothing was posted."
    posted = skipped = 0
    chosen, unplaced = [], []
    comments = sorted(result.get("comments") or [],
                      key=lambda comment: SEVERITY_ORDER.get(comment.get("severity"), 4))
    for comment in comments:
        path, start = f"/{comment.get('path')}", comment.get("start_line") or 0
        span = start, comment.get("end_line") or start
        code = code_at(commit, path, span)
        location, reason = path[1:], None
        if not start:  # OCR writes 0 when it cannot find the line
            reason = "no line information provided"
        elif bare_lines(code.decode("utf-8", "replace")) != bare_lines(comment.get("existing_code") or ""):
            # OCR then gives the lines in the old file. They would mislead, so they are left out.
            reason = "the quoted code was not found at the reported lines"
        else:
            location += f":{span[0]}-{span[1]}"
            if path not in files:
                reason = "Azure DevOps did not list the file as changed"
        if reason:
            unplaced.append((location, reason, comment))
            continue
        if any(path == other and same_place(span, place) for other, place in places):
            skipped += 1
            continue
        places.append((path, span))
        chosen.append((location, path, span, code, comment))
    # The Overview tab shows the newest thread first, so the most severe finding goes last.
    for location, path, span, code, comment in reversed(chosen):
        try:
            body = mark(inline_marker(code), format_finding(comment))
            pull_request.add_thread(body, "active", {
                "filePath": path,
                "rightFileStart": {"line": span[0], "offset": 1},
                "rightFileEnd": {"line": span[1], "offset": END_OF_LINE},
            }, {
                # Names the push these lines belong to. Azure DevOps then shows
                # the thread in the right place even if the branch moved on.
                "changeTrackingId": files[path],
                "iterationContext": {"firstComparingIteration": push, "secondComparingIteration": push},
            })
            posted += 1
        except ApiError as error:
            # Below 400 the answer is a web page, such as the sign-in page that an invalid token gets.
            if 0 < error.code < 400 or error.code in (401, 403):  # the next one would fail as well
                raise
            log(f"warning: {location} goes into the summary: {error}")
            unplaced.append((location, error, comment))
    body = format_summary(result, commit, posted, skipped, unplaced)
    # An edited summary would stay below the new findings, so it is replaced. Without
    # new findings it is edited, which adds no comment to the pull request.
    pull_request.save_summary(summary, mark(SUMMARY_MARKER.format(push), body), replace=posted > 0)
    return f"Posted {posted} new comment(s) and the summary."


def main(argv=None):
    parser = argparse.ArgumentParser(
        description="Post `ocr review --format json` output onto an Azure DevOps pull request.")
    parser.add_argument("input", help="file that holds the review result")
    parser.add_argument("--dry-run", action="store_true",
                        help="print the requests instead of sending them")
    args = parser.parse_args(argv)

    env = os.environ
    missing = [name for name in REQUIRED_ENV if not env.get(name)]
    if missing and not args.dry_run:
        log(f"error: missing {', '.join(missing)}. Run this step in a pull request build "
            "and map SYSTEM_ACCESSTOKEN: $(System.AccessToken) in its env.")
        return 1

    try:
        with open(args.input, encoding="utf-8") as f:
            result = json.load(f)
        if not isinstance(result, dict):
            raise ValueError("expected the JSON output of ocr review")
    except (OSError, ValueError) as error:
        log(f"error: cannot read the review result {args.input}: {error}. "
            "The logs of the earlier steps show why.")
        return 1

    commit = env.get("SYSTEM_PULLREQUEST_SOURCECOMMITID", "HEAD")  # only a dry run may lack it
    if args.dry_run:
        pull_request = DryRun(f"/{comment.get('path')}" for comment in result.get("comments") or [])
    else:
        pull_request = PullRequest(
            f"{env['SYSTEM_COLLECTIONURI'].rstrip('/')}/{env['SYSTEM_TEAMPROJECTID']}"
            f"/_apis/git/repositories/{env['BUILD_REPOSITORY_ID']}"
            f"/pullRequests/{env['SYSTEM_PULLREQUEST_PULLREQUESTID']}",
            env["SYSTEM_ACCESSTOKEN"])

    try:
        outcome = publish(result, pull_request, commit)
    except ApiError as error:
        log(f"error: Azure DevOps request failed: {error}")
        if error.code == 403:
            log("Allow \"Contribute to pull requests\" for the project's build service "
                "account in the repository's security settings.")
        return 1
    if not args.dry_run:
        log(outcome)
    return 0


if __name__ == "__main__":
    # Not every Windows console can show every character. Escape those instead of failing.
    sys.stdout.reconfigure(errors="backslashreplace")
    sys.exit(main())
