# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors

"""Transport regressions for bounded GitLab history reads."""

import json
import unittest
import urllib.parse
from unittest import mock

from post_review_test import DEFAULT_CONFIG, FakeResponse, http_error, pr


class HistoryCompletenessTest(unittest.TestCase):
    API_BASE = "https://gitlab.example/api/v4/projects/1/merge_requests/2"
    COMMENT_ID = "ocr-history-cap-42"

    def setUp(self):
        self.config = dict(DEFAULT_CONFIG, max_retries=1, sticky_summary=True)
        self.poster = pr.make_poster(self.API_BASE, "test-token", "PRIVATE-TOKEN",
                                     self.config)

    def history(self, page, marker=False):
        entries = [{"id": str((page - 1) * 100 + index),
                    "notes": [{"body": "historical discussion"}]}
                   for index in range(100)]
        if marker:
            entries[-1]["notes"][0]["body"] = "<!-- %s -->" % self.COMMENT_ID
        return entries

    def post(self, response):
        with mock.patch.object(pr.urllib.request, "urlopen", response), \
                mock.patch.object(pr, "_sleep", lambda _: None):
            return self.poster.post_discussion(
                {"body": "finding\n<!-- %s -->" % self.COMMENT_ID},
                comment_id=self.COMMENT_ID)

    @staticmethod
    def page(req):
        return int(urllib.parse.parse_qs(
            urllib.parse.urlsplit(req.full_url).query)["page"][0])

    def test_capped_history_does_not_repeat_an_ambiguous_post(self):
        for marker_on_last_page in (False, True):
            with self.subTest(marker_on_last_page=marker_on_last_page):
                posts, pages = [], []

                def response(req, timeout=None):
                    if req.method == "POST":
                        posts.append(req)
                        if len(posts) == 1:
                            raise http_error(503, b"response lost after write")
                        return FakeResponse(b'{"id": "duplicate"}')
                    page = self.page(req)
                    pages.append(page)
                    marker = marker_on_last_page and page == 10
                    # An unobserved page may contain the committed POST marker.
                    return FakeResponse(json.dumps(self.history(page, marker)).encode(),
                                        {"X-Next-Page": str(page + 1)})

                result = self.post(response)
                self.assertEqual(len(posts), 1, "incomplete history must not permit a retry")
                self.assertEqual(pages, list(range(1, 11)))
                self.assertEqual(result["success"], marker_on_last_page)
                self.assertEqual(result["reconciled"], marker_on_last_page)
                if not marker_on_last_page:
                    self.assertIn("idempotency check unavailable", result["failed_reason"])

    def test_capped_notes_do_not_create_a_duplicate_summary(self):
        writes, pages = [], []

        def response(req, timeout=None):
            if req.method != "GET":
                writes.append(req)
                return FakeResponse(b'{"id": 1001, "web_url": "https://gitlab.example/duplicate"}')
            page = self.page(req)
            pages.append(page)
            notes = [{"id": (page - 1) * 100 + index, "body": "historical note"}
                     for index in range(100)]
            return FakeResponse(json.dumps(notes).encode(),
                                {"X-Next-Page": str(page + 1)})

        with mock.patch.object(pr.urllib.request, "urlopen", response), \
                mock.patch.object(pr, "_sleep", lambda _: None):
            stats = pr.publish({"comments": [], "message": "fresh result"},
                               None, self.poster, self.config, sleep=lambda _: None)
        self.assertEqual(writes, [], "a summary can exist beyond the unread history")
        self.assertEqual(pages, list(range(1, 11)))
        self.assertIsNone(stats["summary_url"])

    def test_terminal_metadata_allows_a_full_final_page(self):
        for method in ("list_notes", "list_discussions"):
            with self.subTest(method=method):
                pages = []

                def response(req, timeout=None):
                    page = self.page(req)
                    pages.append(page)
                    # Exercise case-insensitive HTTP field names as well.
                    headers = {"X-NEXT-PAGE": "" if page == 10 else str(page + 1)}
                    return FakeResponse(json.dumps(self.history(page)).encode(), headers)

                with mock.patch.object(pr.urllib.request, "urlopen", response), \
                        mock.patch.object(pr, "_sleep", lambda _: None):
                    result = getattr(self.poster, method)()
                self.assertEqual(len(result), 1000)
                self.assertEqual(pages, list(range(1, 11)))

    def test_a_full_capped_page_without_metadata_is_not_complete(self):
        for method in ("list_notes", "list_discussions"):
            with self.subTest(method=method):
                pages = []

                def response(req, timeout=None):
                    page = self.page(req)
                    pages.append(page)
                    return FakeResponse(json.dumps(self.history(page)).encode())

                with mock.patch.object(pr.urllib.request, "urlopen", response), \
                        mock.patch.object(pr, "_sleep", lambda _: None):
                    result = getattr(self.poster, method)()
                self.assertIsNone(result)
                self.assertEqual(pages, list(range(1, 11)))

    def test_a_short_page_with_a_next_header_does_not_prove_absence(self):
        posts, pages = [], []

        def response(req, timeout=None):
            if req.method == "POST":
                posts.append(req)
                if len(posts) == 1:
                    raise http_error(503, b"response lost after write")
                return FakeResponse(b'{"id": "duplicate"}')
            page = self.page(req)
            pages.append(page)
            body = "unrelated" if page == 1 else "<!-- %s -->" % self.COMMENT_ID
            return FakeResponse(json.dumps([{"notes": [{"body": body}]}]).encode(),
                                {"x-next-page": "2" if page == 1 else ""})

        result = self.post(response)
        self.assertTrue(result["success"])
        self.assertTrue(result["reconciled"])
        self.assertEqual(len(posts), 1)
        self.assertEqual(pages, [1, 2])

    def test_complete_absence_still_allows_a_retry(self):
        posts, pages = [], []

        def response(req, timeout=None):
            if req.method == "POST":
                posts.append(req)
                if len(posts) == 1:
                    raise http_error(503, b"temporary server error")
                return FakeResponse(b'{"id": "new-discussion"}')
            page = self.page(req)
            pages.append(page)
            entries = self.history(page) if page == 1 else []
            return FakeResponse(json.dumps(entries).encode())

        result = self.post(response)
        self.assertTrue(result["success"])
        self.assertFalse(result["reconciled"])
        self.assertEqual(len(posts), 2)
        self.assertEqual(pages, [1, 2])

    def test_read_failure_retains_a_marker_already_observed(self):
        for found in (False, True):
            with self.subTest(found=found):
                posts = []

                def response(req, timeout=None):
                    if req.method == "POST":
                        posts.append(req)
                        raise http_error(503, b"response lost after write")
                    page = self.page(req)
                    if page > 1:
                        raise http_error(503, b"history read unavailable")
                    return FakeResponse(json.dumps(self.history(page, found)).encode(),
                                        {"X-Next-Page": "2"})

                result = self.post(response)
                self.assertEqual(len(posts), 1)
                self.assertEqual(result["success"], found)
                self.assertEqual(result["reconciled"], found)

    def test_invalid_collection_or_continuation_is_unknown(self):
        cases = [
            (None, {}),
            ({"message": "unexpected successful payload"}, {}),
            ([], {"X-Next-Page": "not-a-page"}),
            ([], {"X-Next-Page": "1"}),
        ]
        for method in ("list_notes", "list_discussions"):
            for entries, headers in cases:
                with self.subTest(method=method, entries=entries, headers=headers):
                    with mock.patch.object(pr.urllib.request, "urlopen",
                                           lambda req, timeout=None:
                                           FakeResponse(json.dumps(entries).encode(), headers)), \
                            mock.patch.object(pr, "_sleep", lambda _: None):
                        self.assertIsNone(getattr(self.poster, method)())


if __name__ == "__main__":
    unittest.main()
