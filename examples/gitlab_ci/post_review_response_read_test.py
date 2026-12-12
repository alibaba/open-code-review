# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors

"""Exercise truncated GitLab HTTP bodies through the actual urllib transport."""

import contextlib
import json
import threading
import unittest
import urllib.parse
from http.server import BaseHTTPRequestHandler, HTTPServer
from unittest import mock

from post_review_test import DEFAULT_CONFIG, DIFF_REFS, FakeResponse, comment, pr


@contextlib.contextmanager
def gitlab_server(respond):
    requests = []

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def handle_request(self):
            method = self.command
            path = urllib.parse.urlsplit(self.path).path
            payload = self.rfile.read(int(self.headers.get("Content-Length", "0")))
            data = json.loads(payload) if payload else None
            requests.append((method, path, data))
            status, body, truncated, headers = respond(method, path, data)
            if status is None:
                self.close_connection = True
                return
            payload = json.dumps(body).encode()
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(payload) + (100 if truncated else 0)))
            for name, value in headers.items():
                self.send_header(name, value)
            self.end_headers()
            self.wfile.write(payload)
            self.wfile.flush()
            self.close_connection = True

        do_GET = handle_request
        do_POST = handle_request
        do_PUT = handle_request

    server = HTTPServer(("127.0.0.1", 0), Handler)
    worker = threading.Thread(target=lambda: server.serve_forever(poll_interval=0.01),
                              daemon=True)
    worker.start()
    try:
        yield "http://127.0.0.1:%s" % server.server_port, requests
    finally:
        server.shutdown()
        server.server_close()
        worker.join(timeout=2)


class ResponseReadTest(unittest.TestCase):
    def setUp(self):
        self.config = dict(DEFAULT_CONFIG, max_retries=1, sticky_summary=True)

    def poster(self, base):
        return pr.make_poster(base, "test-token", "PRIVATE-TOKEN", self.config)

    def test_publish_recovers_incomplete_write_responses_and_continues(self):
        for incomplete_note in (False, True):
            with self.subTest(incomplete_note=incomplete_note):
                notes, discussions = [], []

                def respond(method, path, data):
                    if method == "GET" and path == "/notes":
                        return 200, notes, False, {}
                    if method == "POST" and path == "/notes":
                        note = {"id": len(notes) + 1, "body": data["body"],
                                "web_url": "https://gitlab.example/note"}
                        notes.append(note)
                        return 201, note, incomplete_note, {}
                    if method == "PUT" and path == "/notes/1":
                        notes[0]["body"] = data["body"]
                        return 200, notes[0], False, {}
                    if method == "POST" and path == "/discussions":
                        item = {"id": str(len(discussions) + 1),
                                "notes": [{"body": data["body"]}]}
                        discussions.append(item)
                        return 201, item, len(discussions) == 1, {}
                    if method == "GET" and path == "/discussions":
                        return 200, discussions, False, {}
                    raise AssertionError((method, path))

                findings = [comment(path="a.py", content="first finding"),
                            comment(path="b.py", content="second finding")]
                with gitlab_server(respond) as (base, requests), \
                        mock.patch.object(pr, "_sleep", lambda _: None):
                    stats = pr.publish({"comments": findings}, DIFF_REFS,
                                       self.poster(base), self.config, sleep=lambda _: None)
                self.assertEqual(stats["inline"], 2)
                self.assertEqual(stats["failed"], 0)
                self.assertEqual(stats["summary_url"], "https://gitlab.example/note")
                self.assertEqual(len(discussions), 2)
                self.assertEqual(len(notes), 1)
                self.assertEqual(sum(m == "POST" and p == "/notes"
                                     for m, p, _ in requests), 1)
                self.assertIn("first finding", discussions[0]["notes"][0]["body"])
                self.assertIn("second finding", discussions[1]["notes"][0]["body"])

    def test_incomplete_error_bodies_preserve_status_and_retry_policy(self):
        for status in (400, 429, 503):
            with self.subTest(status=status):
                posts, reads = [], []
                cid = "ocr-response-body"

                def respond(method, path, data):
                    if method == "POST":
                        posts.append(data)
                        if len(posts) == 1:
                            return status, {"message": "server error"}, True, {"Retry-After": "0"}
                        return 201, {"id": "new-discussion"}, False, {}
                    reads.append(path)
                    return 200, [{"notes": [{"body": "<!-- %s -->" % cid}]}], False, {}

                with gitlab_server(respond) as (base, _), \
                        mock.patch.object(pr, "_sleep", lambda _: None):
                    result = self.poster(base).post_discussion(
                        {"body": "finding\n<!-- %s -->" % cid}, comment_id=cid)
                self.assertEqual(result["success"], status != 400)
                if status == 400:
                    self.assertEqual(result["http_status"], 400)
                    self.assertEqual(len(posts), 1)
                    self.assertEqual(reads, [])
                elif status == 429:
                    self.assertEqual(len(posts), 2)
                    self.assertEqual(reads, [])
                else:
                    self.assertTrue(result["reconciled"])
                    self.assertEqual(len(posts), 1)
                    self.assertEqual(reads, ["/discussions"])

    def test_safe_reads_and_updates_retry_an_incomplete_response(self):
        for method in ("GET", "PUT"):
            with self.subTest(method=method):
                calls = []

                def respond(actual_method, path, data):
                    calls.append((actual_method, path, data))
                    body = [] if method == "GET" else {"id": 1, "web_url": "https://gitlab.example/note"}
                    return 200, body, len(calls) == 1, {}

                with gitlab_server(respond) as (base, _), \
                        mock.patch.object(pr, "_sleep", lambda _: None):
                    poster = self.poster(base)
                    if method == "GET":
                        self.assertEqual(poster.list_notes(), [])
                    else:
                        self.assertTrue(poster.update_note(1, "updated")["success"])
                self.assertEqual(len(calls), 2)
                self.assertEqual(calls[0], calls[1])

    def test_disconnect_before_headers_reconciles_the_committed_post(self):
        posts = []
        cid = "ocr-disconnected-response"

        def respond(method, path, data):
            if method == "POST":
                posts.append(data)
                return None, None, False, {}
            return 200, [{"notes": [{"body": posts[0]["body"]}]}], False, {}

        with gitlab_server(respond) as (base, _), \
                mock.patch.object(pr, "_sleep", lambda _: None):
            result = self.poster(base).post_discussion(
                {"body": "finding\n<!-- %s -->" % cid}, comment_id=cid)
        self.assertTrue(result["success"])
        self.assertTrue(result["reconciled"])
        self.assertEqual(len(posts), 1)

    def test_an_incomplete_note_creation_is_not_blindly_repeated(self):
        posts = []

        def respond(method, path, data):
            posts.append((method, path, data))
            return 201, {"id": 1}, True, {}

        with gitlab_server(respond) as (base, _), \
                mock.patch.object(pr, "_sleep", lambda _: None):
            result = self.poster(base).post_note("summary")
        self.assertFalse(result["success"])
        self.assertEqual(len(posts), 1)
        self.assertEqual(posts[0], ("POST", "/notes", {"body": "summary"}))

    def test_unknown_reconciliation_retains_the_finding_in_summary(self):
        notes, discussions = [], []

        def respond(method, path, data):
            if method == "GET" and path == "/notes":
                return 200, notes, False, {}
            if method == "POST" and path == "/notes":
                note = {"id": 1, "body": data["body"], "web_url": "https://gitlab.example/note"}
                notes.append(note)
                return 201, note, False, {}
            if method == "PUT":
                notes[0]["body"] = data["body"]
                return 200, notes[0], False, {}
            if method == "POST" and path == "/discussions":
                discussions.append(data)
                return 201, {"id": "committed"}, True, {}
            if method == "GET" and path == "/discussions":
                return 200, [], True, {}
            raise AssertionError((method, path))

        with gitlab_server(respond) as (base, _), \
                mock.patch.object(pr, "_sleep", lambda _: None):
            stats = pr.publish({"comments": [comment(content="keep this finding")]},
                               DIFF_REFS, self.poster(base), self.config, sleep=lambda _: None)
        self.assertEqual(len(discussions), 1)
        self.assertEqual(stats["inline"], 0)
        self.assertEqual(stats["failed"], 1)
        self.assertIn("keep this finding", notes[0]["body"])

    def test_bare_body_read_errors_return_transport_failures(self):
        for error in (ConnectionResetError("connection reset"), TimeoutError("timed out")):
            with self.subTest(error=type(error).__name__):
                response = FakeResponse()

                def fail():
                    raise error

                response.read = fail
                with mock.patch.object(pr.urllib.request, "urlopen", return_value=response):
                    result = pr._api_request_once("https://gitlab.example", "test",
                                                  "PRIVATE-TOKEN", "/notes")
                self.assertFalse(result["success"])
                self.assertTrue(result["is_network_error"])
                self.assertEqual(result["is_transient"], not isinstance(error, TimeoutError))


if __name__ == "__main__":
    unittest.main()
