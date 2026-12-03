# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors

"""GitLab's real note ordering must preserve newest-summary selection."""

import json
import unittest
import urllib.parse
from datetime import datetime, timedelta, timezone
from unittest import mock

from post_review_test import DEFAULT_CONFIG, FakeResponse, pr


class NoteOrderTest(unittest.TestCase):
    def test_publication_updates_the_newest_matching_primary_summary(self):
        for sticky in (False, True):
            for count in (2, 103):
                with self.subTest(sticky=sticky, count=count):
                    config = dict(DEFAULT_CONFIG, sticky_summary=sticky)
                    run_tag = config["run_tag"]
                    current = pr.wrap_summary_body("previous result", run_tag)
                    other = pr.wrap_summary_body("another run", "different-job")
                    created = datetime(2026, 12, 1, tzinfo=timezone.utc)
                    notes = [{"id": index, "body": "discussion",
                              "created_at": (created + timedelta(seconds=index))
                              .isoformat(timespec="milliseconds").replace("+00:00", "Z")}
                             for index in range(1, count + 1)]
                    notes[0]["body"] = current
                    notes[-1]["body"] = current
                    notes.append({"id": count + 1, "body": pr.CONTINUATION_MARKER + current,
                                  "created_at": "2026-12-02T00:00:00.000Z"})
                    if not sticky:
                        notes.append({"id": count + 2, "body": other,
                                      "created_at": "2026-12-03T00:00:00.000Z"})
                    writes, pages = [], []

                    def response(req, timeout=None):
                        url = urllib.parse.urlsplit(req.full_url)
                        if req.method == "GET":
                            query = urllib.parse.parse_qs(url.query)
                            page = int(query.get("page", ["1"])[0])
                            pages.append(page)
                            # GitLab defaults to created_at descending. The
                            # fixture follows the requested order across pages.
                            ordered = sorted(notes,
                                             key=lambda note: note[query.get("order_by", ["created_at"])[0]],
                                             reverse=query.get("sort", ["desc"]) != ["asc"])
                            start = (page - 1) * 100
                            return FakeResponse(json.dumps(ordered[start:start + 100]).encode())
                        writes.append((req.method, url.path, json.loads(req.data)))
                        note_id = int(url.path.rsplit("/", 1)[1])
                        return FakeResponse(json.dumps({
                            "id": note_id, "web_url": "https://gitlab.example/note_%s" % note_id,
                        }).encode())

                    with mock.patch.object(pr.urllib.request, "urlopen", response), \
                            mock.patch.object(pr, "_sleep", lambda _: None):
                        poster = pr.make_poster("https://gitlab.example/mr/1", "test-token",
                                                "PRIVATE-TOKEN", config)
                        stats = pr.publish({"comments": [], "message": "latest review"},
                                           None, poster, config, sleep=lambda _: None)
                    self.assertEqual(len(writes), 1)
                    self.assertEqual(writes[0][:2], ("PUT", "/mr/1/notes/%s" % count))
                    self.assertIn("latest review", writes[0][2]["body"])
                    self.assertEqual(stats["summary_url"],
                                     "https://gitlab.example/note_%s" % count)
                    self.assertEqual(pages, [1] if count == 2 else [1, 2])

    def test_an_empty_history_still_creates_one_summary(self):
        writes = []

        def response(req, timeout=None):
            if req.method == "GET":
                return FakeResponse(b"[]")
            writes.append((req.method, urllib.parse.urlsplit(req.full_url).path))
            return FakeResponse(b'{"id": 1, "web_url": "https://gitlab.example/note_1"}')

        config = dict(DEFAULT_CONFIG, sticky_summary=True)
        with mock.patch.object(pr.urllib.request, "urlopen", response), \
                mock.patch.object(pr, "_sleep", lambda _: None):
            poster = pr.make_poster("https://gitlab.example/mr/1", "test-token",
                                    "PRIVATE-TOKEN", config)
            stats = pr.publish({"comments": [], "message": "first review"},
                               None, poster, config, sleep=lambda _: None)
        self.assertEqual(writes, [("POST", "/mr/1/notes")])
        self.assertEqual(stats["summary_url"], "https://gitlab.example/note_1")


if __name__ == "__main__":
    unittest.main()
