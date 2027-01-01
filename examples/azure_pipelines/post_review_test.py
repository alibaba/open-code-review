#!/usr/bin/env python3

# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors

"""Tests for post_review.py.

Standard-library unittest only, no network:

    python3 post_review_test.py
"""

import contextlib
import hashlib
import http.client
import io
import json
import os
import subprocess
import sys
import tempfile
import unittest
import urllib.error
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import post_review as pr  # noqa: E402

ENV = {
    "SYSTEM_COLLECTIONURI": "https://dev.azure.com/org/",
    "SYSTEM_TEAMPROJECTID": "project-id",
    "BUILD_REPOSITORY_ID": "repo-id",
    "SYSTEM_PULLREQUEST_PULLREQUESTID": "17",
    "SYSTEM_PULLREQUEST_SOURCECOMMITID": "0123456789abcdef",
    "SYSTEM_ACCESSTOKEN": "job-token",
}
BASE_URL = "https://dev.azure.com/org/project-id/_apis/git/repositories/repo-id/pullRequests/17"


def finding(**overrides):
    comment = {"path": "src/a.go", "content": "possible nil dereference",
               "start_line": 10, "end_line": 12}
    comment.update(overrides)
    lines = range(comment["start_line"], comment["end_line"] + 1)
    return {"existing_code": "\n".join(f"line {n}" for n in lines), **comment}


def review(*comments, status="complete", completed=1, failed=()):
    """A result as `ocr review --format json` writes it. `failed` holds (path, reason) pairs."""
    done = [{"path": f"done{i}.go"} for i in range(completed)]
    missed = [{"path": path, "classification": "timeout", "reason": reason} for path, reason in failed]
    return {
        "status": status,
        "message": "OCR's own account of the run",
        "comments": list(comments) or None,
        "manifest": {"coverage": {"selected": done + missed, "completed": done,
                                  "reused": [], "failed": missed, "waived": []}},
    }


def http_error(code, body=b"", headers=None):
    return urllib.error.HTTPError(BASE_URL, code, "error", headers or {}, io.BytesIO(body))


class FakeResponse(io.BytesIO):
    status = 200


class CutResponse(FakeResponse):
    """The connection ends after the status and the headers."""

    def read(self, *_):
        raise http.client.IncompleteRead(b"")


class FakeAzure:
    """Keeps the threads of one pull request in memory and records every request."""

    def __init__(self):
        reviewed = ENV["SYSTEM_PULLREQUEST_SOURCECOMMITID"]
        self.pushes = [reviewed, reviewed, "newer"]
        self.changed = ("src/a.go", "b.go")
        self.code = {path: [f"line {n}" for n in range(1, 101)] for path in (*self.changed, "unchanged.go")}
        self.threads = []
        self.requests = []
        self.outcomes = {}  # HTTP method -> errors, raw bodies or response classes to use first

    def urlopen(self, request, timeout):
        body = None if request.data is None else json.loads(request.data.decode())
        self.requests.append((request.method, request.full_url, body))
        self.authorization = request.unredirected_hdrs["Authorization"]
        self.content_type = request.get_header("Content-type")
        outcomes = self.outcomes.get(request.method)
        outcome = outcomes.pop(0) if outcomes else FakeResponse
        if isinstance(outcome, Exception):
            raise outcome
        if isinstance(outcome, bytes):
            return FakeResponse(outcome)
        answer = self.answer(request, body)
        return outcome(b"" if answer is None else json.dumps(answer).encode())

    def git(self, command, **_):
        commit, path = command[-1].split(":")
        if len(path) > 131_000:
            raise OSError("Argument list too long")  # as on Linux
        reviewed = commit == os.environ.get("SYSTEM_PULLREQUEST_SOURCECOMMITID", "HEAD")
        return mock.Mock(stdout="\n".join(self.code.get(path, []) if reviewed else []).encode())

    def add_lines_at_the_top(self, path, count):
        """Azure DevOps reports each thread where its lines are after the new push."""
        self.code[path][:0] = ["added"] * count
        for thread in self.threads:
            context = thread.get("threadContext") or {}
            if context.get("filePath") == f"/{path}":
                context["rightFileStart"]["line"] += count
                context["rightFileEnd"]["line"] += count

    def answer(self, request, body):
        url = request.full_url[len(BASE_URL):]
        if url == f"/iterations/{min(2, len(self.pushes))}/changes?$top=2000&api-version=7.1":
            return {"changeEntries": [{"changeTrackingId": n, "item": {"path": f"/{path}"}}
                                      for n, path in enumerate(self.changed, 7)]}
        if url == "/iterations?api-version=7.1":
            return {"value": [{"id": n, "sourceRefCommit": {"commitId": commit}}
                              for n, commit in enumerate(self.pushes, 1)]}
        if request.method == "GET":
            return {"value": self.threads[::-1]}
        if request.method == "POST":
            thread = dict(body, id=len(self.threads) + 1)
            thread["comments"] = [dict(body["comments"][0], id=1)]
            self.threads.append(thread)
            return thread
        comments = self.threads[int(request.full_url.split("/threads/")[1].split("/")[0]) - 1]["comments"]
        if request.method == "DELETE":
            comments[0] = {"id": 1, "isDeleted": True}
            return None
        comments[0].update(body)
        return {}

    def sent(self, method):
        return [(url, body) for m, url, body in self.requests if m == method]

    def posted(self):
        """The last line of every finding that was posted."""
        return [body["comments"][0]["content"].rsplit("\n", 1)[1]
                for _, body in self.sent("POST") if body["threadContext"]]

    def summaries(self):
        """The ids of the threads that hold a summary."""
        return [thread["id"] for thread in self.threads
                if "<!-- ocr-summary push=" in thread["comments"][0].get("content", "")]

    def paths(self, method):
        return [url[len(BASE_URL):].split("?")[0] for url, _ in self.sent(method)]


class PublishTest(unittest.TestCase):
    def setUp(self):
        self.azure = FakeAzure()
        self.sleeps = []

    def run_main(self, result, env=ENV, argv=()):
        text = result if isinstance(result, str) else json.dumps(result, ensure_ascii=False)
        with tempfile.NamedTemporaryFile("w", suffix=".json", delete=False, encoding="utf-8") as f:
            f.write(text)
        self.addCleanup(os.unlink, f.name)
        out, err = io.StringIO(), io.StringIO()
        with mock.patch.dict(os.environ, env, clear=True), \
                mock.patch.object(pr.urllib.request, "urlopen", self.azure.urlopen), \
                mock.patch.object(pr.subprocess, "run", self.azure.git), \
                mock.patch.object(pr, "_sleep", self.sleeps.append), \
                contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = pr.main([f.name, *argv])
        self.out, self.err = out.getvalue(), err.getvalue()
        return code

    def summary(self):
        """The newest thread, which Azure DevOps shows on top. It has to be the summary."""
        text = self.azure.threads[-1]["comments"][0]["content"]
        self.assertRegex(text, r"\A<!-- ocr-summary push=2 -->\n")
        return text

    def test_finding_becomes_an_active_thread_on_its_lines(self):
        self.assertEqual(self.run_main(review(finding(path="b.go", category="bug", severity="high"))), 0)
        url, thread = self.azure.sent("POST")[0]
        self.assertEqual(url, BASE_URL + "/threads?api-version=7.1")
        self.assertEqual(self.azure.authorization, "Bearer job-token")
        self.assertEqual(self.azure.content_type, "application/json")
        self.assertEqual(thread, {
            "comments": [{"parentCommentId": 0, "commentType": "text", "content":
                          "<!-- ocr-inline d21ba93b6f0897c3 -->\n**[bug · high]**\n\npossible nil dereference"}],
            "status": "active",
            "threadContext": {
                "filePath": "/b.go",
                "rightFileStart": {"line": 10, "offset": 1},
                "rightFileEnd": {"line": 12, "offset": 2147483647},
            },
            "pullRequestThreadContext": {
                "changeTrackingId": 8,
                "iterationContext": {"firstComparingIteration": 2, "secondComparingIteration": 2},
            },
        })
        self.assertIn("Posted 1 new comment(s) and the summary.", self.err)

    def test_pull_request_with_a_single_push_is_reviewed(self):
        del self.azure.pushes[1:]
        self.assertEqual(self.run_main(review(finding())), 0)
        self.assertEqual(self.azure.posted(), ["possible nil dereference"])

    def test_summary_becomes_a_closed_thread_without_a_position(self):
        self.run_main(review())
        _, thread = self.azure.sent("POST")[0]
        self.assertEqual((thread["status"], thread["threadContext"]), ("closed", None))

    def test_finding_without_a_changed_line_is_listed_in_the_summary(self):
        self.run_main(review(finding(start_line=0, end_line=0, existing_code=""),
                             finding(path="unchanged.go", severity="high")))
        self.assertEqual(self.azure.posted(), [])
        self.assertIn("2 findings: 2 not placed on a line.", self.summary())
        self.assertIn("`unchanged.go:10-12`\n\n⚠️ Could not be posted inline: Azure DevOps did not list the file "
                      "as changed\n\n**[high]**\n\npossible nil dereference", self.summary())
        self.assertIn("`src/a.go`\n\n⚠️ Could not be posted inline: no line information provided\n\n"
                      "possible nil dereference", self.summary())

    def test_finding_on_deleted_code_is_listed_in_the_summary(self):
        self.run_main(review(finding(existing_code="gone()", suggestion_code="c()")))
        self.assertEqual(self.azure.posted(), [])
        self.assertIn("`src/a.go`\n\n⚠️ Could not be posted inline: the quoted code was not found "
                      "at the reported lines\n\npossible nil dereference\n\n"
                      "**Code:**\n```\ngone()\n```\n\n**Suggestion:**\n```\nc()\n```", self.summary())

    def test_quoted_code_may_differ_in_indentation_blank_lines_and_diff_markers(self):
        self.azure.code["src/a.go"][9:12] = ["\tif a {", "", "\t\t-b - c"]
        for quoted, posted in (("+\tif a {\n+\n+-b - c\n", ["possible nil dereference"]),
                               ("- if a {\n-b - c", ["possible nil dereference"]),
                               ("if a {\nb + c", []),
                               ("if b {\n-b - c", [])):
            with self.subTest(quoted):
                self.azure.threads.clear()
                self.azure.requests.clear()
                self.run_main(review(finding(existing_code=quoted)))
                self.assertEqual(self.azure.posted(), posted)

    def test_long_comment_is_cut_to_what_azure_devops_accepts(self):
        self.run_main(review(finding(content="x" * 150_001),
                             finding(start_line=0, end_line=0, content="x" * 150_001)))
        for _, thread in self.azure.sent("POST"):
            text = thread["comments"][0]["content"]
            self.assertEqual(len(text), 140_000)  # Azure DevOps rejects more than 150,000
            self.assertTrue(text.endswith("x\n\n[truncated]"))

    def test_summary_is_edited_when_nothing_new_is_found(self):
        self.run_main(review(status="partial"))
        self.run_main(review())
        self.assertEqual(self.azure.paths("PATCH"), ["/threads/1/comments/1"])
        self.assertIn("No issues found.", self.summary())

    def test_summary_is_replaced_after_a_new_finding(self):
        self.run_main(review(finding()))
        self.run_main(review(finding(), finding(path="b.go")))
        self.assertEqual(self.azure.paths("DELETE"), ["/threads/2/comments/1"])
        self.assertIn("2 findings: 1 posted inline, 1 on lines that already have a comment.", self.summary())

    def test_same_findings_again_only_edit_the_summary(self):
        for _ in range(2):
            self.run_main(review(finding()))
        self.assertEqual(self.azure.paths("PATCH"), ["/threads/2/comments/1"])
        self.assertIn("1 finding: 1 on lines that already have a comment.", self.summary())

    def test_summary_with_a_reply_stays_as_it_is(self):
        gone, reply = {"id": 2, "isDeleted": True}, {"id": 3, "content": "a reply"}
        for replies, new, summaries in (([gone, reply], [], [1, 2]), ([reply, gone], [finding()], [1, 3])):
            with self.subTest(new=new):
                self.azure = FakeAzure()
                self.run_main(review())
                self.azure.threads[0]["comments"] += replies
                before = json.dumps(self.azure.threads[0])
                self.run_main(review(*new))
                self.assertEqual(json.dumps(self.azure.threads[0]), before)
                self.assertEqual(self.azure.summaries(), summaries)

    def test_deleted_reply_does_not_keep_the_summary(self):
        self.run_main(review())
        self.azure.threads[0]["comments"].append({"id": 2, "isDeleted": True})
        self.run_main(review())
        self.assertEqual(self.azure.summaries(), [1])

    def test_summary_that_another_account_wrote_is_left_alone(self):
        for method, code, new, summaries in (("PATCH", 403, [], [1, 2]), ("DELETE", 400, [finding()], [1, 3])):
            with self.subTest(method):
                self.azure = FakeAzure()
                self.run_main(review())
                self.azure.outcomes[method] = [http_error(code)]
                self.assertEqual(self.run_main(review(*new)), 0)
                self.assertEqual(self.azure.summaries(), summaries)

    def test_only_the_newest_summary_is_updated(self):
        self.azure.threads = [{"id": n, "comments": [{"id": 1, "content": pr.SUMMARY_MARKER.format(n)}]}
                              for n in (1, 2)]
        self.run_main(review())
        self.assertEqual(self.azure.paths("PATCH"), ["/threads/2/comments/1"])

    def test_known_finding_is_skipped_after_its_lines_moved(self):
        self.run_main(review(finding(end_line=13, content="known")))
        self.azure.add_lines_at_the_top("src/a.go", 20)
        self.run_main(review(finding(start_line=31, end_line=32, existing_code="line 11\nline 12",
                                     content="reworded"),
                             finding(path="b.go", start_line=31, end_line=32, content="other file")))
        self.assertIn(BASE_URL + "/threads?$iteration=2&$baseIteration=2&api-version=7.1",
                      [url for url, _ in self.azure.sent("GET")])
        self.assertEqual(self.azure.posted(), ["known", "other file"])
        self.assertIn("2 findings: 1 posted inline, 1 on lines that already have a comment.", self.summary())

    def test_threads_of_others_are_left_alone(self):
        deleted_line = {"filePath": "/src/a.go", "leftFileStart": {"line": 10, "offset": 1},
                        "leftFileEnd": {"line": 12, "offset": 9}}
        without_end = {"filePath": "/src/a.go", "rightFileStart": {"line": 10, "offset": 1}}
        long_path = {"filePath": "/" + "a" * 140_000, "rightFileStart": {"line": 1}, "rightFileEnd": {"line": 1}}
        for name, comment, context in (
                ("quotes a summary", {"content": f"see {pr.SUMMARY_MARKER.format(2)}"}, None),
                ("summary of a push that does not exist", {"content": pr.SUMMARY_MARKER.format(4)}, None),
                ("push number of any length", {"content": pr.SUMMARY_MARKER.format("9" * 5000)}, None),
                ("copy of a finding without a position", {"content": pr.inline_marker(b"")}, None),
                ("copy of a finding on a deleted line", {"content": pr.inline_marker(b"")}, deleted_line),
                ("copy of a finding on a file outside the pull request", {"content": pr.inline_marker(b"")}, long_path),
                ("comment of a tool, without an end line", {"content": "a tool"}, without_end),
                ("deleted comment", {"isDeleted": True}, None)):
            with self.subTest(name):
                self.azure = FakeAzure()
                self.azure.threads = [{"id": 1, "comments": [dict(comment, id=1)], "threadContext": context}]
                self.assertEqual(self.run_main(review(finding())), 0)
                self.assertEqual(self.azure.posted(), ["possible nil dereference"])
                self.assertEqual(self.azure.sent("DELETE"), [])

    def test_older_push_does_not_replace_the_review_of_a_newer_one(self):
        """Not even if someone has replied to the newer one."""
        self.azure.threads = [{"id": 1, "comments": [{"id": 1, "content": pr.SUMMARY_MARKER.format(3)},
                                                     {"id": 2, "content": "a reply"}]}]
        self.assertEqual(self.run_main(review(finding())), 0)
        self.assertEqual({method for method, _, _ in self.azure.requests}, {"GET"})
        self.assertIn("A newer push has already been reviewed", self.err)

    def test_commit_that_ends_no_push_posts_nothing(self):
        self.azure.pushes = ["newer"]
        with self.assertRaisesRegex(SystemExit, ENV["SYSTEM_PULLREQUEST_SOURCECOMMITID"]):
            self.run_main(review(finding()))
        self.assertEqual(self.azure.threads, [])

    def test_most_severe_finding_on_the_same_lines_is_posted(self):
        pairs = (("high", "critical"), ("medium", "high"), ("low", "medium"), (None, "low"))
        self.run_main(review(*(finding(start_line=n * 10, end_line=n * 10 + 3, severity=severity,
                                       content=f"{n} {severity}")
                               for n, pair in enumerate(pairs, 1) for severity in pair)))
        self.assertCountEqual(self.azure.posted(), ["1 critical", "2 high", "3 medium", "4 low"])
        self.assertIn("8 findings: 4 posted inline, 4 on lines that already have a comment.", self.summary())

    def test_most_severe_finding_is_posted_last(self):
        """Azure DevOps shows the newest thread first."""
        self.run_main(review(*(finding(start_line=n, end_line=n, severity=severity, content=severity)
                               for n, severity in enumerate(("high", "low", "critical", "medium"), 1))))
        self.assertEqual(self.azure.posted(), ["low", "medium", "high", "critical"])

    def test_finding_returns_only_when_its_code_is_edited(self):
        for status in ("active", "fixed", "wontFix", "closed"):
            for edited, returned in ((9, 0), (10, 1), (12, 1), (13, 0)):
                with self.subTest(status=status, edited=edited):
                    self.azure = FakeAzure()
                    self.run_main(review(finding()))
                    self.azure.threads[0]["status"] = status
                    self.azure.code["src/a.go"][edited - 1] = "edited"
                    self.azure.requests.clear()
                    now = "\n".join(self.azure.code["src/a.go"][9:12])
                    self.run_main(review(finding(existing_code=now)))
                    self.assertEqual(len(self.azure.posted()), returned)

    def test_rejected_finding_moves_to_the_summary(self):
        limited = [http_error(429) for _ in range(pr.MAX_ATTEMPTS)]  # only these are repeated
        for errors, reason in (([http_error(400, b'{"message": "bad position"}')], "HTTP 400: bad position"),
                               ([http_error(500, b'{"value": "try later"}')], 'HTTP 500: {"value": "try later"}'),
                               ([http_error(500, b'"%s"' % (b"x" * 400))], 'HTTP 500: "' + "x" * 299),
                               ([http_error(502, b"\xef\xbb\xbf<html><style>")], "HTTP 502: error"),
                               (limited, "HTTP 429: error"),
                               ([urllib.error.URLError("timed out")], f"cannot reach {BASE_URL}: timed out"),
                               ([ConnectionResetError("reset")], f"cannot reach {BASE_URL}: reset")):
            with self.subTest(reason):
                self.azure = FakeAzure()
                self.azure.outcomes["POST"] = list(errors)
                self.assertEqual(self.run_main(review(finding(path="b.go"), finding())), 0)
                self.assertEqual(len(self.azure.sent("POST")), len(errors) + 2)
                self.assertIn("2 findings: 1 posted inline, 1 not placed on a line.",
                              self.summary())
                self.assertIn(f"`src/a.go:10-12`\n\n⚠️ Could not be posted inline: {reason}\n\npossible",
                              self.summary())
                self.assertIn(f"src/a.go:10-12 goes into the summary: {reason}\n", self.err)

    def test_missing_fields_do_not_stop_the_run(self):
        whole = finding()
        for name in whole:
            for broken in ({**whole, name: None}, {key: whole[key] for key in whole if key != name}):
                with self.subTest(name, broken=broken):
                    self.azure = FakeAzure()
                    self.assertEqual(self.run_main(review(broken, finding(path="b.go"))), 0)
                    self.assertIn("2 findings: ", self.summary())
        for result in ({}, {"status": None, "comments": [{}], "warnings": [{}, {"file": "a.go"}],
                            "manifest": {"coverage": {"selected": [{}], "failed": [{}]}}}):
            with self.subTest(result):
                self.azure = FakeAzure()
                self.assertEqual(self.run_main(result), 0)
                self.assertIn("⚠️ **OpenCodeReview: unknown** · ", self.summary())

    def test_refused_write_stops_at_once(self):
        for outcome, message, hints in (
                (http_error(403), "HTTP 403: error", 1),
                (urllib.error.HTTPError(BASE_URL, 403, "Forbidden", {}, CutResponse()), "HTTP 403: Forbidden", 1),
                (http_error(401), "HTTP 401: error", 0),
                (b"<html>\xff</html>", "sign-in page", 0)):
            with self.subTest(message):
                self.azure = FakeAzure()
                self.azure.outcomes["POST"] = [outcome]
                self.assertEqual(self.run_main(review(finding(), finding(path="b.go"))), 1)
                self.assertEqual(len(self.azure.sent("POST")), 1)
                self.assertIn(message, self.err)
                self.assertEqual(self.err.count("Contribute to pull requests"), hints)

    def test_rate_limited_request_is_repeated(self):
        for header, wait in (("7", 7), ("3600", 60), ("Wed, 21 Oct 2026 07:28:00 GMT", 2), (None, 2)):
            with self.subTest(header):
                self.azure, self.sleeps = FakeAzure(), []
                self.azure.outcomes["POST"] = [http_error(429, headers={"Retry-After": header})]
                self.assertEqual(self.run_main(review(finding())), 0)
                self.assertEqual(self.sleeps, [wait])
                self.assertEqual(self.azure.posted(), ["possible nil dereference"] * 2)

    def test_failed_request_that_adds_no_comment_is_repeated(self):
        self.run_main(review())
        timed_out = urllib.error.URLError("timed out")
        for method, *failures in (("GET", http_error(500), timed_out), ("PATCH", http_error(503), timed_out),
                                  ("GET", CutResponse, http.client.BadStatusLine(""))):
            with self.subTest(method, failures=failures):
                self.sleeps.clear()
                self.azure.outcomes[method] = failures
                self.assertEqual(self.run_main(review()), 0)
                self.assertEqual(self.sleeps, [2, 4])

    def test_write_whose_answer_is_cut_off_is_not_repeated(self):
        self.azure.outcomes = {"POST": [CutResponse, CutResponse], "PATCH": [CutResponse]}
        self.assertEqual(self.run_main(review(finding())), 0)
        self.assertIn("1 finding: 1 posted inline.", self.summary())
        self.assertEqual(self.run_main(review()), 0)
        self.assertEqual(len(self.azure.sent("PATCH")), 1)

    def test_unreachable_service_fails_the_step(self):
        self.azure.outcomes["GET"] = [urllib.error.URLError("timed out") for _ in range(pr.MAX_ATTEMPTS)]
        self.assertEqual(self.run_main(review()), 1)
        self.assertIn(f"cannot reach {BASE_URL}: timed out", self.err)

    def test_failed_summary_fails_the_step(self):
        self.azure.outcomes["POST"] = [http_error(500)]
        self.assertEqual(self.run_main(review()), 1)

    def test_failed_update_of_the_summary_fails_the_step(self):
        self.run_main(review())
        for method, result in (("PATCH", review()), ("DELETE", review(finding()))):
            with self.subTest(method):
                self.azure.outcomes[method] = [http_error(500) for _ in range(pr.MAX_ATTEMPTS)]
                self.assertEqual(self.run_main(result), 1)

    def test_missing_variables_are_named(self):
        for name in ENV:
            with self.subTest(name):
                self.assertEqual(self.run_main(review(), env={**ENV, name: ""}), 1)
                self.assertIn(f"missing {name}.", self.err)
                self.assertEqual(self.azure.requests, [])

    def test_unreadable_result_posts_nothing(self):
        for text in ("", "null", "[]"):
            with self.subTest(text):
                self.assertEqual(self.run_main(text), 1)
                self.assertIn("cannot read the review result", self.err)
                self.assertEqual(self.azure.requests, [])

    def test_failure_reaches_the_exit_status(self):
        done = subprocess.run([sys.executable, pr.__file__, "missing.json", "--dry-run"], capture_output=True)
        self.assertEqual(done.returncode, 1)
        self.assertIn(b"cannot read the review result missing.json: [Errno 2]", done.stderr)

    def test_dry_run_needs_no_environment_and_sends_nothing(self):
        self.assertEqual(self.run_main(review(finding(), finding(path="b.go")), env={}, argv=["--dry-run"]), 0)
        self.assertEqual(self.azure.requests, [])
        self.assertIn('{\n  "method": "POST",\n  "path": "/threads",\n  "body": {\n', self.out)
        self.assertIn("/src/a.go", self.out)
        self.assertIn("/b.go", self.out)
        self.assertIn("commit HEAD", self.out)
        self.assertEqual(self.err, "")
        self.assertEqual(self.run_main(review(), env={}, argv=["--dry-run"]), 0)

    def test_dry_run_reads_the_committed_code(self):
        """Runs the real git, which the other tests replace, on a machine that does not default to UTF-8."""
        env = {name: value for name, value in os.environ.items()
               if name not in ENV and not name.startswith("GIT_")}  # git sets GIT_DIR for its hooks
        env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1", LC_ALL="C",
                   PYTHONCOERCECLOCALE="0", PYTHONUTF8="0", PYTHONIOENCODING="ascii")
        result = review(finding(path="a.go", start_line=2, end_line=3, existing_code="two\nthree \ufffd",
                                content="caf\xe9"), finding(path="gone.go"))
        with tempfile.TemporaryDirectory() as repo:
            for name, data in (("a.go", b"one\n  two\nthree \xff\nfour\n"),
                               ("result.json", json.dumps(result, ensure_ascii=False).encode())):
                with open(os.path.join(repo, name), "wb") as f:
                    f.write(data)
            for command in ("init", "add a.go", "-c user.name=t -c user.email=t@example.com commit -m x"):
                subprocess.run(["git", *command.split()], cwd=repo, env=env, check=True, capture_output=True)
            done = subprocess.run([sys.executable, pr.__file__, "result.json", "--dry-run"],
                                  cwd=repo, env=env, capture_output=True, check=True)
        code = hashlib.sha256(b"  two\nthree \xff").hexdigest()[:16]
        self.assertIn(f"<!-- ocr-inline {code} -->\\ncaf\\xe9".encode(), done.stdout)
        self.assertIn(b"gone.go", done.stderr)  # git's error is in the log


class SummaryTest(unittest.TestCase):
    def summary(self, result):
        return pr.format_summary(result, "0123456789abcdef", 0, 0, [])

    def test_finished_review_without_findings_reads_as_clean(self):
        self.assertEqual(self.summary(review()), "**OpenCodeReview: complete** · 1 of 1 selected files covered · "
                                                 "commit 01234567\n\nNo issues found.")
        self.assertEqual(self.summary(review(status="success", completed=0)),
                         "**OpenCodeReview: success** · commit 01234567\n\nNo issues found.")

    def test_unfinished_review_does_not_read_as_clean(self):
        for status in ("partial", "failed", "skipped", "completed_with_errors", "completed_with_warnings"):
            with self.subTest(status):
                self.assertNotIn("No issues found.", self.summary(review(status=status)))

    def test_warnings_are_listed_instead_of_no_issues_found(self):
        text = self.summary(dict(review(), warnings=[{"file": "a.go,b.go", "message": "reached a limit"},
                                                     {"file": "", "message": "about no file"}]))
        self.assertTrue(text.endswith("commit 01234567\n\n⚠️ Warnings:\n\n"
                                      "- `a.go,b.go`: reached a limit\n- about no file"))

    def test_partial_review_names_the_files_it_missed(self):
        result = review(status="partial", completed=3, failed=[("a.go", ""), ("b.go", "LLM request timed out")])
        coverage = result["manifest"]["coverage"]
        coverage["reused"].append(coverage["completed"].pop())
        self.assertEqual(self.summary(result),
                         "⚠️ **OpenCodeReview: partial** · 3 of 5 selected files covered · commit 01234567\n\n"
                         "Not reviewed:\n\n- `a.go`: timeout\n- `b.go`: LLM request timed out")

    def test_long_list_of_missed_files_is_cut(self):
        for failed, end in ((20, "- `f19.go`: timeout"), (22, "- `f19.go`: timeout\n- and 2 more")):
            with self.subTest(failed=failed):
                text = self.summary(review(status="partial", failed=[(f"f{i}.go", "") for i in range(failed)]))
                self.assertTrue(text.endswith("\n" + end))

    def test_review_without_coverage_shows_its_message(self):
        text = self.summary({"status": "skipped", "message": "No supported files changed."})
        self.assertEqual(text, "**OpenCodeReview: skipped** · commit 01234567\n\n"
                               "No supported files changed.")


class FormatTest(unittest.TestCase):
    def test_ranges_that_overlap_by_half_are_the_same_place(self):
        for a, b, want in (((10, 12), (11, 13), True), ((10, 12), (11, 14), False),
                           ((5, 5), (5, 5), True), ((5, 5), (6, 6), False), ((5, 5), (1, 10), False)):
            with self.subTest(a=a, b=b):
                self.assertIs(pr.same_place(a, b), want)
                self.assertIs(pr.same_place(b, a), want)

    def test_suggestion_stays_in_one_block(self):
        for code, block in (("  x\n", "```suggestion\n  x\n```"),
                            ("```go\n`x`\n```\n", "````\n```go\n`x`\n```\n````")):
            with self.subTest(code):
                text = pr.format_finding(finding(existing_code="x", suggestion_code=code))
                self.assertTrue(text.endswith("\n\n**Suggestion:**\n" + block))

    def test_suggestion_that_changes_nothing_is_left_out(self):
        for suggestion in ({}, {"suggestion_code": "x"}):
            with self.subTest(suggestion):
                self.assertNotIn("Suggestion", pr.format_finding(finding(existing_code="x", **suggestion)))


if __name__ == "__main__":
    unittest.main()
