#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors
"""Fail closed unless every frozen AACR instance has two fresh, complete reviews."""

from __future__ import annotations

import argparse
import hashlib
import json
import re
import sys
from pathlib import Path
from typing import Any

DATASET_FILES = {"aacr_bench_v2_dev.jsonl", "aacr_bench_v2_heldout.jsonl"}
COVERAGE_KEYS = ("selected", "completed", "reused", "failed", "waived", "excluded")
EXCLUDE_REASONS = {
    "user_exclude",
    "unsupported_ext",
    "default_path",
    "secret_exclude",
    "provider_directory",
    "gitignore",
    "deleted",
    "binary",
    "too_large",
}
DIFF_TOOLS = {"task_done", "code_comment", "file_read_diff"}
HEX_256 = re.compile(r"[0-9a-f]{64}")


class PairError(ValueError):
    """A missing, inconsistent, reused, or incomplete experiment pair."""


def _object_without_duplicate_keys(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
    result: dict[str, Any] = {}
    for key, value in pairs:
        if key in result:
            raise PairError(f"Duplicate JSON key: {key}")
        result[key] = value
    return result


def _reject_constant(value: str) -> None:
    raise PairError(f"Invalid JSON constant: {value}")


def _read_json(path: Path) -> Any:
    try:
        text = path.read_text(encoding="utf-8")
    except UnicodeError as error:
        raise PairError(f"Non-UTF-8 input: {path}") from error
    try:
        return json.loads(
            text,
            object_pairs_hook=_object_without_duplicate_keys,
            parse_constant=_reject_constant,
        )
    except json.JSONDecodeError as error:
        raise PairError(f"Malformed JSON in {path}: {error}") from error


def _object(value: Any, where: str) -> dict[str, Any]:
    if not isinstance(value, dict):
        raise PairError(f"{where}: expected a JSON object")
    return value


def _array(value: Any, where: str) -> list[Any]:
    if not isinstance(value, list):
        raise PairError(f"{where}: expected an array")
    return value


def _string(value: Any, where: str, *, empty: bool = False) -> str:
    if not isinstance(value, str) or (not empty and not value):
        raise PairError(f"{where}: expected a {'string' if empty else 'non-empty string'}")
    return value


def _integer(value: Any, where: str, *, positive: bool = False) -> int:
    if isinstance(value, bool) or not isinstance(value, int) or value < (1 if positive else 0):
        qualifier = "positive" if positive else "non-negative"
        raise PairError(f"{where}: expected a {qualifier} integer")
    return value


def _sha256_string(value: Any, where: str) -> str:
    result = _string(value, where)
    if HEX_256.fullmatch(result) is None:
        raise PairError(f"{where}: expected a lowercase SHA-256")
    return result


def result_filename(instance_id: str) -> str:
    """Mirror the official safe_id mapping for per-instance OCR results."""
    return f"{instance_id.replace('/', '__')}.json"


def _load_dataset(path: Path) -> list[dict[str, Any]]:
    if path.name not in DATASET_FILES:
        raise PairError(f"Dataset filename is not a recognized frozen v2 partition: {path.name}")
    try:
        lines = path.read_text(encoding="utf-8").splitlines()
    except UnicodeError as error:
        raise PairError(f"Non-UTF-8 dataset: {path}") from error
    if not lines:
        raise PairError("Frozen dataset is empty")
    records = []
    seen = set()
    for line_number, line in enumerate(lines, 1):
        where = f"{path}:{line_number}"
        if not line.strip():
            raise PairError(f"{where}: blank JSONL line")
        try:
            record = json.loads(
                line,
                object_pairs_hook=_object_without_duplicate_keys,
                parse_constant=_reject_constant,
            )
        except json.JSONDecodeError as error:
            raise PairError(f"Malformed JSON in {where}: {error}") from error
        record = _object(record, where)
        instance_id = _string(record.get("instance_id"), f"{where}.instance_id")
        for key in ("repo", "base_commit", "head_commit"):
            _string(record.get(key), f"{where}.{key}")
        if instance_id in seen:
            raise PairError(f"Duplicate frozen instance ID: {instance_id}")
        seen.add(instance_id)
        records.append(record)
    return records


def _regular_file(path: Path, where: str) -> None:
    if path.is_symlink() or not path.is_file():
        raise PairError(f"{where}: expected a non-symlink regular file: {path}")


def _claim_file(path: Path, where: str, claims: dict[tuple[int, int], str]) -> None:
    stat = path.stat()
    identity = (stat.st_dev, stat.st_ino)
    if identity in claims:
        raise PairError(f"{where}: reused file also used by {claims[identity]}: {path}")
    claims[identity] = where


def _result_path(results_dir: Path, instance_id: str, summary_path: str) -> Path:
    filename = result_filename(instance_id)
    candidates = [results_dir / "instances" / filename, results_dir / filename]
    existing = [path for path in candidates if path.exists() or path.is_symlink()]
    if len(existing) != 1:
        raise PairError(
            f"{instance_id}: expected exactly one per-instance result file; "
            f"found {len(existing)} in instances/ and legacy layouts"
        )
    path = existing[0]
    _regular_file(path, instance_id)
    recorded = Path(_string(summary_path, f"{instance_id}.result_path"))
    if not recorded.is_absolute():
        recorded = results_dir / recorded
    try:
        same = recorded.resolve(strict=True) == path.resolve(strict=True)
    except OSError as error:
        raise PairError(f"{instance_id}: cannot resolve summary result_path: {error}") from error
    if not same:
        raise PairError(f"{instance_id}: summary result_path does not name the official result file")
    return path


def _coverage(manifest: dict[str, Any], where: str) -> None:
    coverage = _object(manifest.get("coverage"), f"{where}.coverage")
    groups = {
        key: _array(coverage.get(key), f"{where}.coverage.{key}") for key in COVERAGE_KEYS
    }
    item_sets = {}
    for key, items in groups.items():
        ids = []
        for index, value in enumerate(items):
            item_where = f"{where}.coverage.{key}[{index}]"
            item = _object(value, item_where)
            ids.append(_string(item.get("item_id"), f"{item_where}.item_id"))
            _string(item.get("path"), f"{item_where}.path")
            if key == "excluded":
                reason = _string(item.get("exclude_reason"), f"{item_where}.exclude_reason")
                if reason not in EXCLUDE_REASONS:
                    raise PairError(f"{item_where}: invalid exclusion reason {reason!r}")
            if key == "waived" and not _string(item.get("reason"), f"{item_where}.reason"):
                raise PairError(f"{item_where}: waived coverage needs a reason")
        if len(ids) != len(set(ids)):
            raise PairError(f"{where}.coverage.{key}: duplicate item IDs")
        item_sets[key] = set(ids)
    if not item_sets["selected"]:
        raise PairError(f"{where}: selected coverage is empty")
    if item_sets["selected"] & item_sets["excluded"]:
        raise PairError(f"{where}: selected and excluded coverage overlap")
    terminal = item_sets["completed"] | item_sets["reused"] | item_sets["failed"] | item_sets["waived"]
    if terminal != item_sets["selected"] or sum(
        len(item_sets[key]) for key in ("completed", "reused", "failed", "waived")
    ) != len(item_sets["selected"]):
        raise PairError(f"{where}: selected coverage is not a disjoint terminal partition")
    if groups["failed"]:
        raise PairError(f"{where}: failed coverage is not eligible for evaluation")
    if groups["reused"]:
        raise PairError(f"{where}: reused file coverage is not eligible for evaluation")
    if groups["waived"]:
        raise PairError(
            f"{where}: waived coverage is not eligible for a complete fresh pair; "
            "every selected file must be reviewed"
        )


def _tools(review: dict[str, Any], arm: str, where: str) -> None:
    calls = _object(review.get("tool_calls"), f"{where}.tool_calls")
    by_tool = _object(calls.get("by_tool"), f"{where}.tool_calls.by_tool")
    total = _integer(calls.get("total"), f"{where}.tool_calls.total")
    counts = {}
    for name, count in by_tool.items():
        counts[_string(name, f"{where}.tool_calls.by_tool name")] = _integer(
            count, f"{where}.tool_calls.by_tool.{name}"
        )
    if total != sum(counts.values()):
        raise PairError(f"{where}: tool_calls.total does not equal by_tool counts")
    failure_by_tool = _object(
        calls.get("failure_by_tool", {}), f"{where}.tool_calls.failure_by_tool"
    )
    for name, count in failure_by_tool.items():
        _integer(count, f"{where}.tool_calls.failure_by_tool.{name}")
    details = _array(calls.get("failure_details", []), f"{where}.tool_calls.failure_details")
    detail_names = [
        _string(_object(detail, f"{where}.tool_calls.failure_details").get("tool_name"),
                f"{where}.tool_calls.failure_details.tool_name")
        for detail in details
    ]
    if arm == "diff":
        executed = {name for name, count in counts.items() if count}
        executed.update(name for name, count in failure_by_tool.items() if count)
        executed.update(detail_names)
        forbidden = executed - DIFF_TOOLS
        if forbidden:
            raise PairError(
                f"{where}: diff arm executed forbidden repository/MCP tools: {sorted(forbidden)}"
            )


def _review(
    record: dict[str, Any], outer: dict[str, Any], arm: str, where: str
) -> tuple[dict[str, Any], str]:
    for key in ("instance_id", "repo", "base_commit", "head_commit"):
        if outer.get(key) != record[key]:
            raise PairError(f"{where}: outer {key} does not match the frozen instance")
    if outer.get("reviewer") != "ocr" or outer.get("ocr_format") != "json":
        raise PairError(f"{where}: expected an official JSON OCR result")
    if isinstance(outer.get("ocr_exit_code"), bool) or outer.get("ocr_exit_code") != 0:
        raise PairError(f"{where}: OCR exit code is not zero")

    review = _object(outer.get("review"), f"{where}.review")
    _array(review.get("comments"), f"{where}.review.comments")
    if review.get("status") != "complete":
        raise PairError(f"{where}: inner review status is not complete")
    if review.get("resume") is not None:
        raise PairError(f"{where}: resumed reviews are not eligible")
    summary = _object(review.get("summary"), f"{where}.review.summary")
    if summary.get("budget_exceeded", False) is not False:
        raise PairError(f"{where}: budget-truncated review is not eligible")
    warnings = _array(review.get("warnings", []), f"{where}.review.warnings")
    for index, value in enumerate(warnings):
        warning = _object(value, f"{where}.review.warnings[{index}]")
        if warning.get("type") in {"token_budget_reached", "review_limit_reached"}:
            raise PairError(f"{where}: budget/limit-truncated review is not eligible")

    manifest = _object(review.get("manifest"), f"{where}.review.manifest")
    if manifest.get("schema_version") != "ocr.run-manifest/v2":
        raise PairError(f"{where}: non-default reviews require downgrade-protected OCR manifest v2")
    if manifest.get("operation") != "review" or manifest.get("terminal_state") != "complete":
        raise PairError(f"{where}: manifest is not a complete review")
    if manifest.get("run_failure") is not None:
        raise PairError(f"{where}: manifest contains a run failure")
    run_id = _string(manifest.get("run_id"), f"{where}.manifest.run_id")
    session_id = _string(review.get("session_id"), f"{where}.review.session_id")
    if run_id != session_id:
        raise PairError(f"{where}: manifest run_id and review session_id differ")
    if manifest.get("parent_run_id"):
        raise PairError(f"{where}: parent/resumed sessions are not eligible")

    manifest_input = _object(manifest.get("input"), f"{where}.manifest.input")
    resolved_base = _string(
        manifest_input.get("resolved_base"), f"{where}.manifest.input.resolved_base"
    )
    expected_input = {
        "mode": "range",
        "requested_from": record["base_commit"],
        "requested_head": record["head_commit"],
        "resolved_head": record["head_commit"],
        "exact_range": f"{resolved_base}..{record['head_commit']}",
    }
    for key, expected in expected_input.items():
        if manifest_input.get(key) != expected:
            raise PairError(f"{where}: manifest input {key} does not match the frozen range")
    artifact = _sha256_string(
        manifest_input.get("source_artifact_sha256"), f"{where}.manifest.input.source_artifact_sha256"
    )
    repository = _object(manifest.get("repository"), f"{where}.manifest.repository")
    repository_identity = repository.get("identity_sha256", "")
    if repository_identity:
        expected_repository = hashlib.sha256(f"github.com/{record['repo']}".encode("utf-8")).hexdigest()
        if repository_identity != expected_repository:
            raise PairError(f"{where}: inner repository identity does not match {record['repo']}")

    execution = _object(manifest.get("execution"), f"{where}.manifest.execution")
    context = execution.get("context_mode", "repo")
    if context != arm:
        raise PairError(f"{where}: expected context {arm!r}, found {context!r}")
    if execution.get("grouping_mode") != "per_file":
        raise PairError(f"{where}: expected pinned per-file grouping")
    if execution.get("planning_mode") != "disabled":
        raise PairError(f"{where}: expected the wrapper's disabled planning mode")
    identity = {
        "ocr_version": _string(execution.get("ocr_version"), f"{where}.execution.ocr_version"),
        "provider": _string(execution.get("provider", ""), f"{where}.execution.provider", empty=True),
        "model": _string(execution.get("model"), f"{where}.execution.model"),
        "configured_concurrency": _integer(
            execution.get("configured_concurrency"), f"{where}.execution.configured_concurrency", positive=True
        ),
        "max_tool_request_times": _integer(
            execution.get("max_tool_request_times"), f"{where}.execution.max_tool_request_times", positive=True
        ),
        "rule_config_sha256": _sha256_string(
            execution.get("rule_config_sha256"), f"{where}.execution.rule_config_sha256"
        ),
        "runtime_config_sha256": _sha256_string(
            execution.get("runtime_config_sha256"), f"{where}.execution.runtime_config_sha256"
        ),
        "grouping_mode": "per_file",
        "planning_mode": "disabled",
    }
    llm = _object(review.get("llm"), f"{where}.review.llm")
    if llm.get("model") != identity["model"] or llm.get("provider", "") != identity["provider"]:
        raise PairError(f"{where}: LLM and manifest provider/model identity differ")

    _coverage(manifest, where)
    _tools(review, arm, where)
    return {
        "execution": identity,
        "source_artifact_sha256": artifact,
        "resolved_base": resolved_base,
    }, run_id


def _load_arm(
    records: list[dict[str, Any]],
    results_dir: Path,
    arm: str,
    file_claims: dict[tuple[int, int], str],
    session_claims: dict[str, str],
) -> dict[str, dict[str, Any]]:
    summary_path = results_dir / "summary_ocr.json"
    _regular_file(summary_path, arm)
    _claim_file(summary_path, f"{arm} summary", file_claims)
    summary = _array(_read_json(summary_path), f"{arm} summary")
    by_id: dict[str, dict[str, Any]] = {}
    for index, value in enumerate(summary):
        entry = _object(value, f"{arm} summary[{index}]")
        instance_id = _string(entry.get("instance_id"), f"{arm} summary[{index}].instance_id")
        if instance_id in by_id:
            raise PairError(f"{arm}: duplicate summary entry for {instance_id}")
        by_id[instance_id] = entry
    expected_ids = {record["instance_id"] for record in records}
    if set(by_id) != expected_ids or len(summary) != len(records):
        raise PairError(
            f"{arm}: summary does not contain every frozen ID exactly once; "
            f"missing={sorted(expected_ids - set(by_id))}, unexpected={sorted(set(by_id) - expected_ids)}"
        )
    instance_dir = results_dir / "instances"
    if instance_dir.exists():
        expected_files = {result_filename(instance_id) for instance_id in expected_ids}
        actual_files = {
            path.name
            for path in instance_dir.iterdir()
            if path.name.endswith(".json") and not path.name.endswith(".partial.json")
        }
        if actual_files != expected_files:
            raise PairError(
                f"{arm}: instances/ JSON files do not exactly match the frozen IDs; "
                f"missing={sorted(expected_files - actual_files)}, "
                f"unexpected={sorted(actual_files - expected_files)}"
            )

    verified = {}
    for record in records:
        instance_id = record["instance_id"]
        entry = by_id[instance_id]
        where = f"{arm}/{instance_id}"
        if (
            entry.get("status") != "ok"
            or isinstance(entry.get("exit_code"), bool)
            or entry.get("exit_code") != 0
        ):
            raise PairError(f"{where}: summary status/exit code is not successful")
        path = _result_path(results_dir, instance_id, entry.get("result_path"))
        _claim_file(path, where, file_claims)
        outer = _object(_read_json(path), where)
        provenance, run_id = _review(record, outer, arm, where)
        if run_id in session_claims:
            raise PairError(
                f"{where}: reused run/session ID also used by {session_claims[run_id]}"
            )
        session_claims[run_id] = where
        provenance["result_path"] = path
        verified[instance_id] = provenance
    return verified


def verify_pairs(
    dataset_path: Path, diff_results: Path, repo_results: Path
) -> dict[str, Any]:
    """Verify all pairs and return non-secret execution evidence."""
    records = _load_dataset(dataset_path)
    if diff_results.resolve() == repo_results.resolve():
        raise PairError("Diff and repository arms must use different result directories")
    file_claims: dict[tuple[int, int], str] = {}
    session_claims: dict[str, str] = {}
    diff = _load_arm(records, diff_results, "diff", file_claims, session_claims)
    repo = _load_arm(records, repo_results, "repo", file_claims, session_claims)
    identities = []
    for record in records:
        instance_id = record["instance_id"]
        if instance_id not in diff or instance_id not in repo:
            raise PairError(f"Incomplete pair: {instance_id}")
        left, right = diff[instance_id], repo[instance_id]
        if left["execution"] != right["execution"]:
            raise PairError(f"{instance_id}: provider/model/planning/rule/runtime identity differs across arms")
        if left["source_artifact_sha256"] != right["source_artifact_sha256"]:
            raise PairError(f"{instance_id}: selected source artifact differs across arms")
        if left["resolved_base"] != right["resolved_base"]:
            raise PairError(f"{instance_id}: resolved merge-base differs across arms")
        identities.append(left["execution"])
    if any(identity != identities[0] for identity in identities[1:]):
        raise PairError("Execution identity is not fixed across all instances")
    return {"instances": len(records), "execution": identities[0]}


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dataset", type=Path, required=True)
    parser.add_argument("--diff-results", type=Path, required=True)
    parser.add_argument("--repo-results", type=Path, required=True)
    args = parser.parse_args(argv)
    try:
        evidence = verify_pairs(args.dataset, args.diff_results, args.repo_results)
    except (PairError, OSError, TypeError, ValueError) as error:
        print(f"pair verification failed: {error}", file=sys.stderr)
        return 1
    print(
        f"pair verification OK: {evidence['instances']} complete fresh pairs; "
        f"model={evidence['execution']['model']}"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
