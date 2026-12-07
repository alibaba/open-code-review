#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors
"""Compare verified diff and full-repository AACR metrics without model calls."""

from __future__ import annotations

import argparse
import json
import math
import random
import sys
from dataclasses import dataclass
from pathlib import Path
from typing import Any

SCORE_TOLERANCE = 0.002
DURATION_TOLERANCE_SECONDS = 0.006
DEFAULT_SEED = 42
DEFAULT_REPETITIONS = 2000
PRICING_KEYS = {"prompt", "cache_read", "completion"}


class ComparisonError(ValueError):
    """Input is missing, malformed, incomplete, or internally inconsistent."""


@dataclass(frozen=True)
class Counts:
    expected: int
    generated: int
    matched_reference: int
    matched_generated: int

    def __add__(self, other: "Counts") -> "Counts":
        return Counts(
            self.expected + other.expected,
            self.generated + other.generated,
            self.matched_reference + other.matched_reference,
            self.matched_generated + other.matched_generated,
        )


ZERO_COUNTS = Counts(0, 0, 0, 0)


def _object_without_duplicate_keys(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
    result: dict[str, Any] = {}
    for key, value in pairs:
        if key in result:
            raise ComparisonError(f"Duplicate JSON key: {key}")
        result[key] = value
    return result


def _reject_constant(value: str) -> None:
    raise ComparisonError(f"Invalid JSON constant: {value}")


def _read_text(path: Path, where: str) -> str:
    try:
        return path.read_text(encoding="utf-8")
    except (OSError, UnicodeError) as error:
        raise ComparisonError(f"Cannot read {where}: {path}: {error}") from error


def _decode_json(text: str, where: str) -> Any:
    try:
        return json.loads(
            text,
            object_pairs_hook=_object_without_duplicate_keys,
            parse_constant=_reject_constant,
        )
    except json.JSONDecodeError as error:
        raise ComparisonError(f"Malformed JSON in {where}: {error}") from error


def _read_json(path: Path, where: str) -> Any:
    return _decode_json(_read_text(path, where), where)


def _object(value: Any, where: str) -> dict[str, Any]:
    if not isinstance(value, dict):
        raise ComparisonError(f"{where}: expected a JSON object")
    return value


def _array(value: Any, where: str) -> list[Any]:
    if not isinstance(value, list):
        raise ComparisonError(f"{where}: expected an array")
    return value


def _string(value: Any, where: str) -> str:
    if not isinstance(value, str) or not value:
        raise ComparisonError(f"{where}: expected a non-empty string")
    return value


def _integer(value: Any, where: str) -> int:
    if isinstance(value, bool) or not isinstance(value, int) or value < 0:
        raise ComparisonError(f"{where}: expected a non-negative integer")
    return value


def _number(value: Any, where: str) -> float:
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        raise ComparisonError(f"{where}: expected a finite non-negative number")
    result = float(value)
    if not math.isfinite(result) or result < 0:
        raise ComparisonError(f"{where}: expected a finite non-negative number")
    return result


def _load_dataset(path: Path) -> list[dict[str, str]]:
    records = []
    seen = set()
    text = _read_text(path, "frozen dataset")
    if not text.splitlines():
        raise ComparisonError("Frozen dataset is empty")
    for line_number, line in enumerate(text.splitlines(), 1):
        where = f"dataset line {line_number}"
        if not line.strip():
            raise ComparisonError(f"{where}: blank JSONL line")
        record = _object(_decode_json(line, where), where)
        instance_id = _string(record.get("instance_id"), f"{where}.instance_id")
        repo = _string(record.get("repo"), f"{where}.repo")
        if instance_id in seen:
            raise ComparisonError(f"Duplicate frozen instance ID: {instance_id}")
        seen.add(instance_id)
        records.append({"instance_id": instance_id, "repo": repo})
    return records


def _result_filename(instance_id: str) -> str:
    return f"{instance_id.replace('/', '__')}.json"


def _check_exact_ids(
    values: list[Any], records: list[dict[str, str]], where: str
) -> dict[str, dict[str, Any]]:
    expected = {record["instance_id"] for record in records}
    by_id: dict[str, dict[str, Any]] = {}
    for index, value in enumerate(values):
        entry = _object(value, f"{where}[{index}]")
        instance_id = _string(entry.get("instance_id"), f"{where}[{index}].instance_id")
        if instance_id in by_id:
            raise ComparisonError(f"{where}: duplicate instance ID: {instance_id}")
        by_id[instance_id] = entry
    if set(by_id) != expected or len(values) != len(records):
        raise ComparisonError(
            f"{where}: frozen IDs are not present exactly once; "
            f"missing={sorted(expected - set(by_id))}, unexpected={sorted(set(by_id) - expected)}"
        )
    return by_id


def _instance_counts(
    entry: dict[str, Any], record: dict[str, str], where: str
) -> Counts:
    if entry.get("repo") != record["repo"]:
        raise ComparisonError(f"{where}: repository does not match the frozen dataset")
    comments = _array(entry.get("comments"), f"{where}.comments")
    generated = _array(entry.get("generated_comments"), f"{where}.generated_comments")
    matched_reference = 0
    reference_matches = []
    for index, value in enumerate(comments):
        comment = _object(value, f"{where}.comments[{index}]")
        _string(comment.get("note"), f"{where}.comments[{index}].note")
        match = comment.get("file_semantic_match")
        if not isinstance(match, bool):
            raise ComparisonError(f"{where}.comments[{index}].file_semantic_match: expected a boolean")
        reference_matches.append(match)
        matched_reference += int(match)

    covered: set[int] = set()
    matched_generated = 0
    for index, value in enumerate(generated):
        comment = _object(value, f"{where}.generated_comments[{index}]")
        indices = _array(
            comment.get("matched_gt_indices"), f"{where}.generated_comments[{index}].matched_gt_indices"
        )
        hits = set()
        for raw_index in indices:
            reference_index = _integer(
                raw_index, f"{where}.generated_comments[{index}].matched_gt_indices"
            )
            if reference_index >= len(comments):
                raise ComparisonError(f"{where}: generated comment has an out-of-range reference index")
            hits.add(reference_index)
        new_hits = hits - covered
        hit_new_gt = comment.get("hit_new_gt")
        if not isinstance(hit_new_gt, bool) or hit_new_gt != bool(new_hits):
            raise ComparisonError(f"{where}: hit_new_gt is inconsistent with matched_gt_indices")
        if new_hits:
            matched_generated += 1
            covered.update(new_hits)

    if reference_matches != [index in covered for index in range(len(comments))]:
        raise ComparisonError(f"{where}: reference matches are inconsistent with generated matches")
    return Counts(len(comments), len(generated), matched_reference, matched_generated)


def _micro(counts: Counts) -> dict[str, float]:
    precision = counts.matched_generated / counts.generated if counts.generated else 0.0
    recall = counts.matched_reference / counts.expected if counts.expected else 0.0
    f1 = 2 * precision * recall / (precision + recall) if precision + recall else 0.0
    return {"precision": precision, "recall": recall, "f1": f1}


def _load_metrics(
    path: Path, records: list[dict[str, str]], results_dir: Path, arm: str
) -> tuple[dict[str, Any], Counts, dict[str, Counts]]:
    metrics = _object(_read_json(path, f"{arm} metrics"), f"{arm} metrics")
    ex_info = _object(metrics.get("ex_info"), f"{arm} metrics.ex_info")
    if ex_info.get("reviewer") != "ocr" or ex_info.get("score_mode") != "file_semantic":
        raise ComparisonError(f"{arm} metrics: expected official OCR file_semantic evaluation")
    if _array(ex_info.get("missing_instance_ids"), f"{arm} missing_instance_ids"):
        raise ComparisonError(f"{arm} metrics: missing_instance_ids must be empty")
    recorded_results = Path(_string(ex_info.get("results_dir"), f"{arm} ex_info.results_dir"))
    try:
        results_match = recorded_results.resolve(strict=True) == results_dir.resolve(strict=True)
    except OSError as error:
        raise ComparisonError(f"{arm}: cannot resolve result directory: {error}") from error
    if not results_match:
        raise ComparisonError(f"{arm}: metrics ex_info.results_dir does not match --{arm}-results")

    entries = _check_exact_ids(
        _array(metrics.get("eval_res"), f"{arm} metrics.eval_res"), records, f"{arm} eval_res"
    )
    by_repository = {record["repo"]: ZERO_COUNTS for record in records}
    total = ZERO_COUNTS
    for record in records:
        instance_id = record["instance_id"]
        counts = _instance_counts(entries[instance_id], record, f"{arm}/{instance_id}")
        total += counts
        by_repository[record["repo"]] += counts
    summary = _object(metrics.get("summary"), f"{arm} metrics.summary")
    return {"summary": summary}, total, by_repository


def _result_path(
    results_dir: Path, instance_id: str, recorded_path: Any, where: str
) -> Path:
    filename = _result_filename(instance_id)
    candidates = [results_dir / "instances" / filename, results_dir / filename]
    existing = [path for path in candidates if path.exists() or path.is_symlink()]
    if len(existing) != 1:
        raise ComparisonError(f"{where}: expected exactly one official per-instance result file")
    path = existing[0]
    if path.is_symlink() or not path.is_file():
        raise ComparisonError(f"{where}: result must be a non-symlink regular file")
    recorded = Path(_string(recorded_path, f"{where}.result_path"))
    if not recorded.is_absolute():
        recorded = results_dir / recorded
    try:
        matches = recorded.resolve(strict=True) == path.resolve(strict=True)
    except OSError as error:
        raise ComparisonError(f"{where}: cannot resolve result_path: {error}") from error
    if not matches:
        raise ComparisonError(f"{where}: summary result_path does not name the official result file")
    return path


def _load_usage(results_dir: Path, records: list[dict[str, str]], arm: str) -> dict[str, Any]:
    summary_path = results_dir / "summary_ocr.json"
    if summary_path.is_symlink() or not summary_path.is_file():
        raise ComparisonError(f"{arm}: missing non-symlink summary_ocr.json")
    summary = _array(_read_json(summary_path, f"{arm} result summary"), f"{arm} result summary")
    entries = _check_exact_ids(summary, records, f"{arm} result summary")
    totals = {
        "input_tokens": 0,
        "cache_read_tokens": 0,
        "output_tokens": 0,
        "total_tokens": 0,
    }
    durations = []
    for record in records:
        instance_id = record["instance_id"]
        where = f"{arm}/{instance_id}"
        entry = entries[instance_id]
        if entry.get("status") != "ok" or isinstance(entry.get("exit_code"), bool) or entry.get("exit_code") != 0:
            raise ComparisonError(f"{where}: result summary is not successful")
        path = _result_path(results_dir, instance_id, entry.get("result_path"), where)
        result = _object(_read_json(path, f"{where} result"), f"{where} result")
        if result.get("instance_id") != instance_id or result.get("repo") != record["repo"]:
            raise ComparisonError(f"{where}: result identity does not match the frozen dataset")
        if result.get("reviewer") != "ocr" or isinstance(result.get("ocr_exit_code"), bool) or result.get("ocr_exit_code") != 0:
            raise ComparisonError(f"{where}: expected a successful official OCR result")
        durations.append(_number(result.get("duration_seconds"), f"{where}.duration_seconds"))
        review = _object(result.get("review"), f"{where}.review")
        usage = _object(review.get("summary"), f"{where}.review.summary")
        input_tokens = _integer(usage.get("input_tokens"), f"{where}.input_tokens")
        # OCR omits this field when zero; the other token fields are mandatory.
        cache_read = _integer(usage.get("cache_read_tokens", 0), f"{where}.cache_read_tokens")
        output_tokens = _integer(usage.get("output_tokens"), f"{where}.output_tokens")
        total_tokens = _integer(usage.get("total_tokens"), f"{where}.total_tokens")
        if cache_read > input_tokens:
            raise ComparisonError(f"{where}: cache_read_tokens exceeds input_tokens")
        if total_tokens != input_tokens + output_tokens:
            raise ComparisonError(f"{where}: total_tokens does not equal input plus output tokens")
        totals["input_tokens"] += input_tokens
        totals["cache_read_tokens"] += cache_read
        totals["output_tokens"] += output_tokens
        totals["total_tokens"] += total_tokens
    totals["uncached_input_tokens"] = totals["input_tokens"] - totals["cache_read_tokens"]
    totals["elapsed_seconds"] = math.fsum(durations)
    return totals


def _check_summary(
    metrics: dict[str, Any], counts: Counts, usage: dict[str, Any], records: int, arm: str
) -> None:
    summary = metrics["summary"]
    expected_integers = {
        "total_instances": records,
        "candidate_instances": records,
        "evaluated_instances": records,
        "missing_instances": 0,
        "expected_notes": counts.expected,
        "generated_notes": counts.generated,
        "matched_file_semantic_notes": counts.matched_reference,
        "matched_generated_notes": counts.matched_generated,
        "total_input_tokens": usage["input_tokens"],
        "total_output_tokens": usage["output_tokens"],
        "total_tokens": usage["total_tokens"],
    }
    for key, expected in expected_integers.items():
        actual = _integer(summary.get(key), f"{arm} summary.{key}")
        if actual != expected:
            raise ComparisonError(f"{arm} summary.{key}: expected {expected}, found {actual}")
    micro = _micro(counts)
    for key, recomputed in zip(
        ("file_semantic_match_rate", "file_semantic_recall_rate", "balanced_score"),
        (micro["precision"], micro["recall"], micro["f1"]),
    ):
        official = _number(summary.get(key), f"{arm} summary.{key}")
        if official > 1 or not math.isclose(
            official, recomputed, rel_tol=0.0, abs_tol=SCORE_TOLERANCE
        ):
            raise ComparisonError(f"{arm} summary.{key}: disagrees with recomputed micro score")
    duration = _number(summary.get("total_duration_seconds"), f"{arm} summary.total_duration_seconds")
    if not math.isclose(
        duration, usage["elapsed_seconds"], rel_tol=0.0, abs_tol=DURATION_TOLERANCE_SECONDS
    ):
        raise ComparisonError(f"{arm} summary.total_duration_seconds: disagrees with result durations")


def _percentile(sorted_values: list[float], probability: float) -> float:
    position = (len(sorted_values) - 1) * probability
    lower = math.floor(position)
    upper = math.ceil(position)
    fraction = position - lower
    return sorted_values[lower] * (1 - fraction) + sorted_values[upper] * fraction


def _bootstrap(
    repositories: list[str],
    diff: dict[str, Counts],
    repo: dict[str, Counts],
    seed: int,
    repetitions: int,
) -> dict[str, Any]:
    rng = random.Random(seed)
    differences = []
    for _ in range(repetitions):
        sampled_diff = ZERO_COUNTS
        sampled_repo = ZERO_COUNTS
        for _ in repositories:
            repository = repositories[rng.randrange(len(repositories))]
            sampled_diff += diff[repository]
            sampled_repo += repo[repository]
        differences.append(_micro(sampled_repo)["f1"] - _micro(sampled_diff)["f1"])
    differences.sort()
    return {
        "direction": "full_repository_minus_diff",
        "statistic": "micro_f1",
        "resampling_unit": "repository",
        "seed": seed,
        "repetitions": repetitions,
        "repository_count": len(repositories),
        "percentile_95_interval": [
            _percentile(differences, 0.025),
            _percentile(differences, 0.975),
        ],
        "warning": (
            f"This pilot has {len(repositories)} repositories; the cluster bootstrap is "
            "descriptive and small pilots are not generalizable."
        ),
    }


def _load_pricing(path: Path) -> dict[str, float]:
    pricing = _object(_read_json(path, "pricing"), "pricing")
    if set(pricing) != PRICING_KEYS:
        raise ComparisonError("Pricing must contain exactly prompt, cache_read, and completion rates")
    return {key: _number(pricing[key], f"pricing.{key}") for key in sorted(PRICING_KEYS)}


def _cost(usage: dict[str, Any], rates: dict[str, float]) -> dict[str, Any]:
    uncached = usage["uncached_input_tokens"] * rates["prompt"]
    cached = usage["cache_read_tokens"] * rates["cache_read"]
    completion = usage["output_tokens"] * rates["completion"]
    return {
        "uncached_input": uncached,
        "cache_read": cached,
        "completion": completion,
        "total": math.fsum((uncached, cached, completion)),
    }


def compare_metrics(
    dataset_path: Path,
    diff_metrics_path: Path,
    repo_metrics_path: Path,
    diff_results_path: Path,
    repo_results_path: Path,
    *,
    pricing_path: Path | None = None,
    seed: int = DEFAULT_SEED,
    repetitions: int = DEFAULT_REPETITIONS,
) -> dict[str, Any]:
    """Return aggregate paired analysis; verify_pairs must already have succeeded."""
    if isinstance(seed, bool) or not isinstance(seed, int):
        raise ComparisonError("Bootstrap seed must be an integer")
    if isinstance(repetitions, bool) or not isinstance(repetitions, int) or repetitions < 1:
        raise ComparisonError("Bootstrap repetitions must be a positive integer")
    try:
        if diff_results_path.resolve() == repo_results_path.resolve():
            raise ComparisonError("Diff and repository result directories must differ")
        if diff_metrics_path.resolve() == repo_metrics_path.resolve():
            raise ComparisonError("Diff and repository metrics files must differ")
    except OSError as error:
        raise ComparisonError(f"Cannot resolve input paths: {error}") from error

    records = _load_dataset(dataset_path)
    diff_metrics, diff_counts, diff_by_repo = _load_metrics(
        diff_metrics_path, records, diff_results_path, "diff"
    )
    repo_metrics, repo_counts, repo_by_repo = _load_metrics(
        repo_metrics_path, records, repo_results_path, "repo"
    )
    diff_usage = _load_usage(diff_results_path, records, "diff")
    repo_usage = _load_usage(repo_results_path, records, "repo")
    _check_summary(diff_metrics, diff_counts, diff_usage, len(records), "diff")
    _check_summary(repo_metrics, repo_counts, repo_usage, len(records), "repo")

    diff_micro = _micro(diff_counts)
    repo_micro = _micro(repo_counts)
    ratio = (
        repo_usage["total_tokens"] / diff_usage["total_tokens"]
        if diff_usage["total_tokens"]
        else None
    )
    report: dict[str, Any] = {
        "dataset": {
            "instances": len(records),
            "repositories": len({record["repo"] for record in records}),
        },
        "arms": {
            "diff": {"counts": diff_counts.__dict__, "micro": diff_micro, "usage": diff_usage},
            "full_repository": {
                "counts": repo_counts.__dict__,
                "micro": repo_micro,
                "usage": repo_usage,
            },
        },
        "difference_full_repository_minus_diff": {
            "micro": {key: repo_micro[key] - diff_micro[key] for key in diff_micro},
            "total_tokens": repo_usage["total_tokens"] - diff_usage["total_tokens"],
            "elapsed_seconds": repo_usage["elapsed_seconds"] - diff_usage["elapsed_seconds"],
        },
        "full_repository_over_diff_token_ratio": {
            "value": ratio,
            "status": "ok" if ratio is not None else "undefined_zero_diff_tokens",
        },
        "bootstrap": _bootstrap(
            sorted(diff_by_repo), diff_by_repo, repo_by_repo, seed, repetitions
        ),
    }
    if pricing_path is not None:
        rates = _load_pricing(pricing_path)
        diff_cost = _cost(diff_usage, rates)
        repo_cost = _cost(repo_usage, rates)
        report["reviewer_cost"] = {
            "rates_per_token": rates,
            "assumptions": [
                "Rates are monetary units per token in the caller's chosen currency.",
                "Uncached input equals input_tokens minus cache_read_tokens.",
                "Cache-read tokens are charged only at the cache_read rate.",
                "Semantic judge cost is excluded; these are reviewer estimates only.",
            ],
            "judge_cost": "excluded",
            "arms": {"diff": diff_cost, "full_repository": repo_cost},
            "difference_full_repository_minus_diff": repo_cost["total"] - diff_cost["total"],
        }
    return report


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dataset", type=Path, required=True)
    parser.add_argument("--diff-metrics", type=Path, required=True)
    parser.add_argument("--repo-metrics", type=Path, required=True)
    parser.add_argument("--diff-results", type=Path, required=True)
    parser.add_argument("--repo-results", type=Path, required=True)
    parser.add_argument("--pricing", type=Path)
    parser.add_argument("--seed", type=int, default=DEFAULT_SEED)
    parser.add_argument("--repetitions", type=int, default=DEFAULT_REPETITIONS)
    args = parser.parse_args(argv)
    try:
        report = compare_metrics(
            args.dataset,
            args.diff_metrics,
            args.repo_metrics,
            args.diff_results,
            args.repo_results,
            pricing_path=args.pricing,
            seed=args.seed,
            repetitions=args.repetitions,
        )
        output = json.dumps(report, indent=2, sort_keys=True, allow_nan=False)
    except (ComparisonError, OSError, TypeError, ValueError) as error:
        print(f"comparison failed: {error}", file=sys.stderr)
        return 1
    print(output)
    return 0


if __name__ == "__main__":
    sys.exit(main())
