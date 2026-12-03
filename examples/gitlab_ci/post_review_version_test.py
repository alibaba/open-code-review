#!/usr/bin/env python3

# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors

"""Exercise version selection and diff positions through the publishing CLI."""

import json
import os
import tempfile
import unittest
from pathlib import Path
from unittest import mock
from urllib.parse import urlsplit

import post_review as pr
from post_review_test import FakeResponse, http_error


class VersionedDiffPublicationTest(unittest.TestCase):
    OLD_PATCH = "@@ -4,2 +5,3 @@\n context\n+reviewed change\n tail\n"
    NEW_PATCH = "@@ -1,2 +5,3 @@\n context\n+later change\n tail\n"
    VERSIONS = [
        {"id": 101, "base_commit_sha": "base", "start_commit_sha": "target",
         "head_commit_sha": "reviewed", "created_at": "2026-12-03T07:00:00Z"},
        {"id": 102, "base_commit_sha": "base", "start_commit_sha": "target",
         "head_commit_sha": "latest", "created_at": "2026-12-03T08:00:00Z"},
    ]

    def publish(self, head="reviewed", version_error=None, version_changes=None,
                version_ids=True, discussion_error=False, refs_error=False, single_line=False):
        requests, discussions, notes = [], [], []
        versions = [dict(version) for version in self.VERSIONS]
        if not version_ids:
            for version in versions:
                version.pop("id")

        def urlopen(request, timeout=None):
            url = urlsplit(request.full_url)
            endpoint = url.path.split("/merge_requests/2", 1)[1]
            requests.append((request.method, endpoint))
            if endpoint == "/versions":
                if refs_error:
                    raise http_error(404, b"not found")
                data = versions
            elif endpoint.startswith("/versions/"):
                if version_error:
                    raise http_error(version_error, b"version unavailable")
                version_id = int(endpoint.rsplit("/", 1)[1])
                data = dict(next(v for v in self.VERSIONS if v["id"] == version_id))
                data.update(state="collected", diffs=[{
                    "old_path": "main.py", "new_path": "main.py",
                    "diff": self.OLD_PATCH if version_id == 101 else self.NEW_PATCH,
                }])
                data.update(version_changes or {})
            elif endpoint == "/diffs":
                data = [{"old_path": "main.py", "new_path": "main.py", "diff": self.NEW_PATCH}]
            elif request.method == "GET" and endpoint == "/notes":
                data = []
            elif endpoint == "/discussions":
                discussions.append(json.loads(request.data))
                if discussion_error:
                    raise http_error(400, b'{"message":{"line_code":["must be a valid line code"]}}')
                data = {"id": "discussion"}
            elif endpoint == "/notes" or endpoint.startswith("/notes/"):
                notes.append(json.loads(request.data)["body"])
                data = {"id": 900, "web_url": "https://gitlab.example/note/900"}
            else:
                self.fail("Unexpected request: %s %s" % (request.method, endpoint))
            return FakeResponse(json.dumps(data).encode())

        result = {"comments": [
            {"path": "main.py", "start_line": 5, "end_line": 6, "content": "First finding"},
            {"path": "main.py", "start_line": 6, "end_line": 7, "content": "Second finding"},
        ]}
        if single_line:
            result["comments"] = [dict(result["comments"][0], start_line=6)]
        if head is not None:
            result["manifest"] = {"input": {"resolved_head": head, "resolved_base": "base"}}
        env = {"CI_SERVER_URL": "https://gitlab.example", "CI_PROJECT_ID": "1",
               "CI_MERGE_REQUEST_IID": "2", "GITLAB_API_TOKEN": "fixture-token",
               "OCR_MAX_RETRIES": "0"}
        with tempfile.TemporaryDirectory() as directory:
            input_path, stats_path = Path(directory) / "result.json", Path(directory) / "stats.env"
            input_path.write_text(json.dumps(result), encoding="utf-8")
            with mock.patch.dict(os.environ, env, clear=True), \
                    mock.patch.object(pr.urllib.request, "urlopen", urlopen), \
                    mock.patch.object(pr, "_sleep", lambda _: None), \
                    mock.patch.object(pr, "log", lambda _: None):
                status = pr.main([str(input_path), "--stats-file", str(stats_path)])
            stats = stats_path.read_text(encoding="utf-8")
        self.assertEqual(status, 0)
        return requests, discussions, stats, notes

    def test_positions_use_the_selected_version(self):
        for head, version_id, old_line in [
            ("reviewed", 101, 4), ("latest", 102, 1),
            (None, 102, 1), ("unavailable-head", 102, 1),
        ]:
            with self.subTest(head=head):
                requests, discussions, stats, _ = self.publish(head=head)
                self.assertEqual(len(discussions), 2)
                first = discussions[0]["position"]
                self.assertEqual(first["head_sha"], "reviewed" if version_id == 101 else "latest")
                self.assertEqual(first["line_range"]["start"], {
                    "line_code": "f1bdda93d9a278e358509d498e17d97764c1fb29_%d_5" % old_line,
                    "type": None, "old_line": old_line, "new_line": 5,
                })
                self.assertEqual(discussions[1]["position"]["line_range"]["end"]["old_line"], old_line + 1)
                self.assertEqual(requests.count(("GET", "/versions/%d" % version_id)), 1)
                self.assertNotIn(("GET", "/diffs"), requests)
                self.assertIn("OCR_COMMENTS_INLINE=2\n", stats)

    def test_failed_version_request_does_not_mix_in_current_diffs(self):
        for status in (404, 503):
            with self.subTest(status=status):
                requests, discussions, stats, notes = self.publish(version_error=status, discussion_error=True)
                self.assertEqual(requests.count(("GET", "/versions/101")), 1)
                self.assertNotIn(("GET", "/diffs"), requests)
                self.assertTrue(all("line_range" not in d["position"] for d in discussions))
                self.assertIn("OCR_COMMENTS_FAILED=2\n", stats)
                self.assertIn("line resolution failure (unknown)", notes[-1])
                self.assertIn("First finding", notes[-1])
                self.assertIn("Second finding", notes[-1])

    def test_mismatched_or_missing_version_data_is_unavailable(self):
        for changes in ({"head_commit_sha": "other"}, {"base_commit_sha": "other"},
                        {"start_commit_sha": "other"}, {"diffs": None}):
            with self.subTest(changes=changes):
                requests, discussions, _, _ = self.publish(version_changes=changes)
                self.assertNotIn(("GET", "/diffs"), requests)
                self.assertTrue(all("line_range" not in d["position"] for d in discussions))

    def test_legacy_refs_without_version_id_keep_current_diff_fallback(self):
        requests, discussions, stats, _ = self.publish(version_ids=False)
        self.assertEqual(requests.count(("GET", "/diffs")), 1)
        self.assertEqual(discussions[0]["position"]["line_range"]["start"]["old_line"], 1)
        self.assertIn("OCR_COMMENTS_INLINE=2\n", stats)

    def test_missing_refs_keep_findings_in_summary(self):
        requests, discussions, stats, _ = self.publish(refs_error=True)
        self.assertEqual(discussions, [])
        self.assertNotIn(("GET", "/diffs"), requests)
        self.assertNotIn(("GET", "/versions/101"), requests)
        self.assertIn("OCR_COMMENTS_FAILED=2\n", stats)

    def test_overflow_version_does_not_prove_missing_file_out_of_diff(self):
        changes = {"state": "overflow", "diffs": [
            {"old_path": "other.py", "new_path": "other.py", "diff": self.OLD_PATCH},
        ]}
        requests, discussions, _, notes = self.publish(version_changes=changes, discussion_error=True)
        self.assertEqual(requests.count(("GET", "/versions/101")), 1)
        self.assertNotIn(("GET", "/diffs"), requests)
        self.assertTrue(all("line_range" not in d["position"] for d in discussions))
        self.assertIn("line resolution failure (unknown)", notes[-1])

    def test_successful_single_line_discussion_needs_no_diff_fetch(self):
        requests, discussions, stats, _ = self.publish(single_line=True)
        self.assertEqual(len(discussions), 1)
        self.assertEqual(discussions[0]["position"]["head_sha"], "reviewed")
        self.assertNotIn(("GET", "/versions/101"), requests)
        self.assertNotIn(("GET", "/diffs"), requests)
        self.assertIn("OCR_COMMENTS_INLINE=1\n", stats)


if __name__ == "__main__":
    unittest.main()
