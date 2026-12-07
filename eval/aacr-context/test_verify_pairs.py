#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors
"""Synthetic adversarial tests for pre-evaluation pair verification."""

import hashlib
import json
import os
import tempfile
import unittest
from pathlib import Path

import verify_pairs

ROOT = Path(__file__).resolve().parent


def write_json(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value, indent=1), encoding="utf-8")


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8"))


class PairVerifierTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix=".test-pairs-", dir=ROOT)
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.records = [
            {
                "instance_id": "owner__project@0000001",
                "repo": "owner/project",
                "base_commit": "1" * 40,
                "head_commit": "a" * 40,
            },
            {
                "instance_id": "owner__project@0000002",
                "repo": "owner/project",
                "base_commit": "2" * 40,
                "head_commit": "b" * 40,
            },
        ]

    def result(self, record, arm, index):
        base = record["base_commit"]
        head = record["head_commit"]
        run_id = f"{arm}-session-{index}"
        selected = {"item_id": f"item-{index}", "path": "module.py"}
        execution = {
            "ocr_version": "synthetic-ocr",
            "provider": "synthetic-provider",
            "model": "synthetic-model",
            "configured_concurrency": 1,
            "max_tool_request_times": 50,
            "rule_config_sha256": "1" * 64,
            "runtime_config_sha256": "2" * 64,
            "grouping_mode": "per_file",
            "planning_mode": "disabled",
        }
        if arm == "diff":
            execution["context_mode"] = "diff"
        tools = {"file_read_diff": 1} if arm == "diff" else {"file_read": 1, "code_comment": 1}
        review = {
            "status": "complete",
            "llm": {"provider": "synthetic-provider", "model": "synthetic-model"},
            "summary": {"files_reviewed": 1, "comments": 0, "budget_exceeded": False},
            "tool_calls": {
                "total": sum(tools.values()),
                "by_tool": tools,
                "failure": 0,
                "failure_by_tool": {},
                "failure_details": [],
            },
            "comments": [],
            "session_id": run_id,
            "manifest": {
                "schema_version": "ocr.run-manifest/v2",
                "run_id": run_id,
                "operation": "review",
                "terminal_state": "complete",
                "repository": {
                    "identity_sha256": hashlib.sha256(
                        f"github.com/{record['repo']}".encode("utf-8")
                    ).hexdigest()
                },
                "input": {
                    "mode": "range",
                    "requested_from": base,
                    "requested_head": head,
                    "resolved_base": base,
                    "resolved_head": head,
                    "exact_range": f"{base}..{head}",
                    "source_artifact_sha256": "a" * 64,
                },
                "execution": execution,
                "coverage": {
                    "selected": [selected],
                    "completed": [selected],
                    "reused": [],
                    "failed": [],
                    "waived": [],
                    "excluded": [
                        {
                            "item_id": f"excluded-{index}",
                            "path": "image.png",
                            "exclude_reason": "binary",
                        }
                    ],
                },
                "elapsed_ms": 1,
            },
        }
        return {
            "instance_id": record["instance_id"],
            "repo": record["repo"],
            "base_commit": base,
            "head_commit": head,
            "reviewer": "ocr",
            "ocr_exit_code": 0,
            "ocr_format": "json",
            "review": review,
        }

    def make_arm(self, results_dir, arm, legacy=False):
        instances = results_dir if legacy else results_dir / "instances"
        instances.mkdir(parents=True)
        summary = []
        for index, record in enumerate(self.records):
            path = instances / verify_pairs.result_filename(record["instance_id"])
            write_json(path, self.result(record, arm, index))
            summary.append(
                {
                    "instance_id": record["instance_id"],
                    "status": "ok",
                    "exit_code": 0,
                    "result_path": str(path),
                }
            )
        write_json(results_dir / "summary_ocr.json", summary)

    def make_pair(self, name, legacy=False):
        case = self.root / name
        dataset = case / "frozen/aacr_bench_v2_dev.jsonl"
        dataset.parent.mkdir(parents=True)
        dataset.write_text(
            "".join(json.dumps(record) + "\n" for record in self.records),
            encoding="utf-8",
        )
        diff = case / "diff"
        repo = case / "repo"
        self.make_arm(diff, "diff", legacy=legacy)
        self.make_arm(repo, "repo", legacy=legacy)
        return dataset, diff, repo

    def payload_path(self, results_dir, index=0):
        return results_dir / "instances" / verify_pairs.result_filename(
            self.records[index]["instance_id"]
        )

    def edit_payload(self, results_dir, index=0):
        path = self.payload_path(results_dir, index)
        payload = read_json(path)
        return path, payload

    def assert_rejected(self, dataset, diff, repo):
        with self.assertRaises(verify_pairs.PairError):
            verify_pairs.verify_pairs(dataset, diff, repo)

    def test_valid_complete_pairs_and_valid_exclusion_reason(self):
        dataset, diff, repo = self.make_pair("valid")
        evidence = verify_pairs.verify_pairs(dataset, diff, repo)
        self.assertEqual(evidence["instances"], 2)
        self.assertEqual(evidence["execution"]["model"], "synthetic-model")
        self.assertEqual(evidence["execution"]["planning_mode"], "disabled")

    def test_non_default_v1_manifest_is_rejected_for_downgrade_safety(self):
        dataset, diff, repo = self.make_pair("legacy-non-default")
        path, payload = self.edit_payload(diff)
        payload["review"]["manifest"]["schema_version"] = "ocr.run-manifest/v1"
        write_json(path, payload)
        self.assert_rejected(dataset, diff, repo)

    def test_official_filename_mapping_and_legacy_layout(self):
        self.assertEqual(
            verify_pairs.result_filename("owner/project@abcdef1"),
            "owner__project@abcdef1.json",
        )
        dataset, diff, repo = self.make_pair("legacy", legacy=True)
        self.assertEqual(verify_pairs.verify_pairs(dataset, diff, repo)["instances"], 2)
        with self.subTest("cold-cache fallback requires v2 filename"):
            wrong_name = dataset.with_name("dev.jsonl")
            dataset.rename(wrong_name)
            self.assert_rejected(wrong_name, diff, repo)

    def test_wrong_requested_or_resolved_range_is_rejected(self):
        for field in (
            "requested_from",
            "requested_head",
            "resolved_base",
            "resolved_head",
            "exact_range",
        ):
            with self.subTest(field=field):
                dataset, diff, repo = self.make_pair(field)
                path, payload = self.edit_payload(diff)
                payload["review"]["manifest"]["input"][field] = "wrong-range"
                write_json(path, payload)
                self.assert_rejected(dataset, diff, repo)

    def test_merge_base_resolution_is_accepted_and_must_match_across_arms(self):
        dataset, diff, repo = self.make_pair("merge-base")
        for results_dir in (diff, repo):
            for index in range(len(self.records)):
                path, payload = self.edit_payload(results_dir, index)
                manifest_input = payload["review"]["manifest"]["input"]
                resolved_base = "c" * 40
                manifest_input["resolved_base"] = resolved_base
                manifest_input["exact_range"] = f"{resolved_base}..{self.records[index]['head_commit']}"
                write_json(path, payload)
        self.assertEqual(verify_pairs.verify_pairs(dataset, diff, repo)["instances"], 2)

        path, payload = self.edit_payload(repo)
        manifest_input = payload["review"]["manifest"]["input"]
        manifest_input["resolved_base"] = "d" * 40
        manifest_input["exact_range"] = f"{'d' * 40}..{self.records[0]['head_commit']}"
        write_json(path, payload)
        self.assert_rejected(dataset, diff, repo)

    def test_remote_less_snapshot_uses_artifact_identity(self):
        dataset, diff, repo = self.make_pair("remote-less")
        for results_dir in (diff, repo):
            for index in range(len(self.records)):
                path, payload = self.edit_payload(results_dir, index)
                payload["review"]["manifest"]["repository"] = {}
                write_json(path, payload)
        self.assertEqual(verify_pairs.verify_pairs(dataset, diff, repo)["instances"], 2)

        path, payload = self.edit_payload(repo)
        payload["review"]["manifest"]["repository"]["identity_sha256"] = "wrong"
        write_json(path, payload)
        self.assert_rejected(dataset, diff, repo)

    def test_absent_custom_provider_normalizes_to_empty(self):
        dataset, diff, repo = self.make_pair("provider-absent")
        for results_dir in (diff, repo):
            for index in range(len(self.records)):
                path, payload = self.edit_payload(results_dir, index)
                del payload["review"]["manifest"]["execution"]["provider"]
                del payload["review"]["llm"]["provider"]
                write_json(path, payload)
        self.assertEqual(verify_pairs.verify_pairs(dataset, diff, repo)["instances"], 2)

    def test_wrong_context_model_provider_rule_or_runtime_is_rejected(self):
        for mutation in ("context", "model", "provider", "rule", "runtime"):
            with self.subTest(mutation=mutation):
                dataset, diff, repo = self.make_pair(mutation)
                target = diff if mutation == "context" else repo
                path, payload = self.edit_payload(target)
                execution = payload["review"]["manifest"]["execution"]
                if mutation == "context":
                    execution["context_mode"] = "repo"
                elif mutation in ("model", "provider"):
                    execution[mutation] = "changed"
                    payload["review"]["llm"][mutation] = "changed"
                else:
                    execution[f"{mutation}_config_sha256"] = "f" * 64
                write_json(path, payload)
                self.assert_rejected(dataset, diff, repo)

    def test_disabled_planning_is_required_and_pinned_across_arms(self):
        for mutation in ("missing", "default", "different_across_arms"):
            with self.subTest(mutation=mutation):
                dataset, diff, repo = self.make_pair(f"planning-{mutation}")
                target = repo if mutation == "different_across_arms" else diff
                path, payload = self.edit_payload(target)
                execution = payload["review"]["manifest"]["execution"]
                if mutation == "missing":
                    del execution["planning_mode"]
                elif mutation == "default":
                    execution["planning_mode"] = "default"
                else:
                    execution["planning_mode"] = "enabled"
                write_json(path, payload)
                with self.assertRaisesRegex(verify_pairs.PairError, "disabled planning"):
                    verify_pairs.verify_pairs(dataset, diff, repo)

    def test_partial_budget_and_invalid_coverage_are_rejected(self):
        for mutation in ("partial", "budget_flag", "budget_warning", "budget_coverage", "bad_exclusion"):
            with self.subTest(mutation=mutation):
                dataset, diff, repo = self.make_pair(mutation)
                path, payload = self.edit_payload(diff)
                review = payload["review"]
                manifest = review["manifest"]
                if mutation == "partial":
                    manifest["terminal_state"] = "partial"
                    review["status"] = "partial"
                elif mutation == "budget_flag":
                    review["summary"]["budget_exceeded"] = True
                elif mutation == "budget_warning":
                    review["warnings"] = [{"type": "review_limit_reached", "message": "round limit"}]
                elif mutation == "budget_coverage":
                    selected = manifest["coverage"]["selected"][0]
                    manifest["coverage"]["completed"] = []
                    manifest["coverage"]["failed"] = [
                        {**selected, "classification": "budget", "reason": "token limit"}
                    ]
                    manifest["terminal_state"] = "partial"
                    review["status"] = "partial"
                else:
                    manifest["coverage"]["excluded"][0]["exclude_reason"] = "budget"
                write_json(path, payload)
                self.assert_rejected(dataset, diff, repo)

    def test_waived_selected_coverage_is_rejected(self):
        dataset, diff, repo = self.make_pair("waived-coverage")
        path, payload = self.edit_payload(repo)
        coverage = payload["review"]["manifest"]["coverage"]
        selected = coverage["selected"][0]
        coverage["completed"] = []
        coverage["waived"] = [{**selected, "reason": "accepted without review"}]
        write_json(path, payload)
        with self.assertRaisesRegex(verify_pairs.PairError, "waived coverage"):
            verify_pairs.verify_pairs(dataset, diff, repo)

    def test_malformed_or_non_object_review_is_rejected(self):
        for mutation in ("string_review", "invalid_json", "missing_comments", "null_comments"):
            with self.subTest(mutation=mutation):
                dataset, diff, repo = self.make_pair(mutation)
                path, payload = self.edit_payload(diff)
                if mutation == "string_review":
                    payload["review"] = json.dumps(payload["review"])
                elif mutation == "invalid_json":
                    path.write_text("{", encoding="utf-8")
                elif mutation == "missing_comments":
                    del payload["review"]["comments"]
                else:
                    payload["review"]["comments"] = None
                if mutation != "invalid_json":
                    write_json(path, payload)
                self.assert_rejected(dataset, diff, repo)

    def test_diff_arm_rejects_repository_and_mcp_tools(self):
        for tool in ("file_read", "file_find", "code_search", "search_docs"):
            with self.subTest(tool=tool):
                dataset, diff, repo = self.make_pair(tool)
                path, payload = self.edit_payload(diff)
                payload["review"]["tool_calls"].update(
                    total=1, by_tool={tool: 1}, failure_by_tool={}, failure_details=[]
                )
                write_json(path, payload)
                self.assert_rejected(dataset, diff, repo)

    def test_missing_duplicate_and_ambiguous_pairs_are_rejected(self):
        for mutation in (
            "missing_summary",
            "duplicate_summary",
            "unexpected_summary",
            "unexpected_result",
            "missing_result",
            "two_layouts",
            "duplicate_dataset_id",
        ):
            with self.subTest(mutation=mutation):
                dataset, diff, repo = self.make_pair(mutation)
                summary_path = diff / "summary_ocr.json"
                summary = read_json(summary_path)
                if mutation == "missing_summary":
                    summary.pop()
                    write_json(summary_path, summary)
                elif mutation == "duplicate_summary":
                    summary.append(summary[0])
                    write_json(summary_path, summary)
                elif mutation == "unexpected_summary":
                    summary.append({**summary[0], "instance_id": "injected"})
                    write_json(summary_path, summary)
                elif mutation == "unexpected_result":
                    write_json(diff / "instances/copy.json", self.result(self.records[0], "diff", 0))
                elif mutation == "missing_result":
                    self.payload_path(diff).unlink()
                elif mutation == "two_layouts":
                    source = self.payload_path(diff)
                    target = diff / source.name
                    target.write_bytes(source.read_bytes())
                else:
                    dataset.write_text(
                        dataset.read_text(encoding="utf-8") + json.dumps(self.records[0]) + "\n",
                        encoding="utf-8",
                    )
                self.assert_rejected(dataset, diff, repo)

    def test_reused_files_sessions_and_resume_coverage_are_rejected(self):
        for mutation in ("session", "hardlink", "parent", "resume", "reused_coverage"):
            with self.subTest(mutation=mutation):
                dataset, diff, repo = self.make_pair(mutation)
                if mutation == "hardlink":
                    destination = self.payload_path(repo)
                    destination.unlink()
                    os.link(self.payload_path(diff), destination)
                else:
                    path, payload = self.edit_payload(repo)
                    review = payload["review"]
                    manifest = review["manifest"]
                    if mutation == "session":
                        reused = read_json(self.payload_path(diff))["review"]["session_id"]
                        review["session_id"] = reused
                        manifest["run_id"] = reused
                    elif mutation == "parent":
                        manifest["parent_run_id"] = "old-session"
                    elif mutation == "resume":
                        review["resume"] = {"resumed_from": "old-session", "reused_files": 0}
                    else:
                        selected = manifest["coverage"]["selected"]
                        manifest["coverage"]["completed"] = []
                        manifest["coverage"]["reused"] = selected
                    write_json(path, payload)
                self.assert_rejected(dataset, diff, repo)


if __name__ == "__main__":
    unittest.main()
