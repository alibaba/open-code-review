#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors
"""Synthetic fail-closed tests for paired AACR metric analysis."""

import io
import json
import math
import random
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path
from types import SimpleNamespace

import compare_metrics

ROOT = Path(__file__).resolve().parent
REFERENCE_SENTINEL = "synthetic private reference body"
GENERATED_SENTINEL = "synthetic private generated body"


def write_json(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value, indent=1), encoding="utf-8")


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8"))


def official_micro(counts):
    precision = round(counts.matched_generated / counts.generated, 3) if counts.generated else 0.0
    recall = round(counts.matched_reference / counts.expected, 3) if counts.expected else 0.0
    f1 = round(2 * precision * recall / (precision + recall), 3) if precision + recall else 0.0
    return precision, recall, f1


class CompareMetricsTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix=".test-compare-", dir=ROOT)
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.records = [
            {"instance_id": "owner__a@0000001", "repo": "owner/a"},
            {"instance_id": "owner__a@0000002", "repo": "owner/a"},
            {"instance_id": "owner__b@0000003", "repo": "owner/b"},
        ]
        self.specs = {
            "diff": [
                compare_metrics.Counts(2, 2, 1, 1),
                compare_metrics.Counts(1, 1, 0, 0),
                compare_metrics.Counts(1, 2, 1, 1),
            ],
            "repo": [
                compare_metrics.Counts(2, 2, 2, 2),
                compare_metrics.Counts(1, 0, 0, 0),
                compare_metrics.Counts(1, 1, 0, 0),
            ],
        }

    def make_case(self, name, specs=None, zero_diff_usage=False):
        case = self.root / name
        specs = specs or self.specs
        dataset = case / "frozen/aacr_bench_v2_dev.jsonl"
        dataset.parent.mkdir(parents=True)
        dataset.write_text(
            "".join(json.dumps(record) + "\n" for record in self.records), encoding="utf-8"
        )
        paths = {"dataset": dataset}
        for arm in ("diff", "repo"):
            results = case / arm / "results"
            instances = results / "instances"
            instances.mkdir(parents=True)
            summary = []
            counts = compare_metrics.ZERO_COUNTS
            usage_totals = {"input_tokens": 0, "cache_read_tokens": 0, "output_tokens": 0}
            durations = []
            for index, (record, instance_counts) in enumerate(zip(self.records, specs[arm])):
                counts += instance_counts
                multiplier = 1 if arm == "diff" else 2
                if arm == "diff" and zero_diff_usage:
                    multiplier = 0
                usage = {
                    "input_tokens": 100 * multiplier,
                    "cache_read_tokens": 40 * multiplier,
                    "output_tokens": 20 * multiplier,
                }
                usage["total_tokens"] = usage["input_tokens"] + usage["output_tokens"]
                duration = float(multiplier)
                durations.append(duration)
                for key in usage_totals:
                    usage_totals[key] += usage[key]
                result = {
                    "instance_id": record["instance_id"],
                    "repo": record["repo"],
                    "reviewer": "ocr",
                    "ocr_exit_code": 0,
                    "duration_seconds": duration,
                    "review": {"summary": usage},
                }
                path = instances / compare_metrics._result_filename(record["instance_id"])
                write_json(path, result)
                summary.append(
                    {
                        "instance_id": record["instance_id"],
                        "status": "ok",
                        "exit_code": 0,
                        "result_path": str(path),
                    }
                )
            write_json(results / "summary_ocr.json", summary)
            precision, recall, f1 = official_micro(counts)
            metrics = {
                "ex_info": {
                    "results_dir": str(results),
                    "reviewer": "ocr",
                    "score_mode": "file_semantic",
                    "missing_instance_ids": [],
                },
                "summary": {
                    "total_instances": len(self.records),
                    "candidate_instances": len(self.records),
                    "evaluated_instances": len(self.records),
                    "missing_instances": 0,
                    "expected_notes": counts.expected,
                    "generated_notes": counts.generated,
                    "matched_file_semantic_notes": counts.matched_reference,
                    "matched_generated_notes": counts.matched_generated,
                    "file_semantic_match_rate": precision,
                    "file_semantic_recall_rate": recall,
                    "balanced_score": f1,
                    "total_input_tokens": usage_totals["input_tokens"],
                    "total_output_tokens": usage_totals["output_tokens"],
                    "total_tokens": usage_totals["input_tokens"] + usage_totals["output_tokens"],
                    "total_duration_seconds": round(math.fsum(durations), 2),
                },
                "eval_res": [
                    self.eval_entry(record, instance_counts)
                    for record, instance_counts in zip(self.records, specs[arm])
                ],
            }
            metrics_path = case / arm / "metrics.json"
            write_json(metrics_path, metrics)
            paths[f"{arm}_results"] = results
            paths[f"{arm}_metrics"] = metrics_path
        return SimpleNamespace(**paths)

    def eval_entry(self, record, counts):
        self.assertLessEqual(counts.matched_generated, counts.matched_reference)
        self.assertLessEqual(counts.matched_reference, counts.expected)
        self.assertLessEqual(counts.matched_generated, counts.generated)
        hits = [[] for _ in range(counts.generated)]
        for reference_index in range(counts.matched_reference):
            generated_index = min(reference_index, counts.matched_generated - 1)
            hits[generated_index].append(reference_index)
        generated = []
        covered = set()
        for indices in hits:
            new_hits = set(indices) - covered
            generated.append(
                {
                    "note": GENERATED_SENTINEL,
                    "matched_gt_indices": indices,
                    "hit_new_gt": bool(new_hits),
                }
            )
            covered.update(new_hits)
        return {
            "instance_id": record["instance_id"],
            "repo": record["repo"],
            "comments": [
                {
                    "note": REFERENCE_SENTINEL,
                    "file_semantic_match": index < counts.matched_reference,
                }
                for index in range(counts.expected)
            ],
            "generated_comments": generated,
        }

    def compare(self, case, **kwargs):
        kwargs.setdefault("repetitions", 20)
        return compare_metrics.compare_metrics(
            case.dataset,
            case.diff_metrics,
            case.repo_metrics,
            case.diff_results,
            case.repo_results,
            **kwargs,
        )

    def assert_rejected(self, case):
        with self.assertRaises(compare_metrics.ComparisonError):
            self.compare(case)

    def test_micro_consistency_delta_usage_and_ratio(self):
        case = self.make_case("valid")
        report = self.compare(case)
        diff = report["arms"]["diff"]
        repo = report["arms"]["full_repository"]
        self.assertEqual(diff["counts"]["generated"], 5)
        self.assertEqual(diff["counts"]["matched_reference"], 2)
        self.assertEqual(diff["counts"]["matched_generated"], 2)
        self.assertAlmostEqual(diff["micro"]["precision"], 0.4)
        self.assertAlmostEqual(diff["micro"]["recall"], 0.5)
        self.assertAlmostEqual(diff["micro"]["f1"], 4 / 9)
        self.assertAlmostEqual(repo["micro"]["f1"], 4 / 7)
        difference = report["difference_full_repository_minus_diff"]
        self.assertAlmostEqual(difference["micro"]["f1"], 8 / 63)
        self.assertAlmostEqual(difference["micro"]["precision"], 2 / 3 - 0.4)
        self.assertEqual(diff["usage"]["total_tokens"], 360)
        self.assertEqual(repo["usage"]["total_tokens"], 720)
        self.assertEqual(diff["usage"]["elapsed_seconds"], 3)
        self.assertEqual(repo["usage"]["elapsed_seconds"], 6)
        self.assertEqual(report["full_repository_over_diff_token_ratio"]["value"], 2)
        serialized = json.dumps(report)
        self.assertNotIn(REFERENCE_SENTINEL, serialized)
        self.assertNotIn(GENERATED_SENTINEL, serialized)

    def test_missing_duplicate_and_mismatched_instances_fail_closed(self):
        for mutation in ("missing_eval", "duplicate_eval", "unexpected_eval", "missing_result", "duplicate_dataset"):
            with self.subTest(mutation=mutation):
                case = self.make_case(mutation)
                if mutation == "duplicate_dataset":
                    with case.dataset.open("a", encoding="utf-8") as handle:
                        handle.write(json.dumps(self.records[0]) + "\n")
                else:
                    if mutation == "missing_result":
                        path = case.diff_results / "summary_ocr.json"
                        value = read_json(path)
                        value.pop()
                    else:
                        path = case.diff_metrics
                        value = read_json(path)
                        if mutation == "missing_eval":
                            value["eval_res"].pop()
                        elif mutation == "duplicate_eval":
                            value["eval_res"].append(value["eval_res"][0])
                        else:
                            value["eval_res"][0]["instance_id"] = "unexpected"
                    write_json(path, value)
                self.assert_rejected(case)

    def test_non_object_incomplete_and_inconsistent_summaries_fail(self):
        mutations = (
            "non_object_metrics",
            "missing_instances",
            "wrong_count",
            "wrong_score",
            "wrong_tokens",
            "wrong_duration",
            "non_object_usage",
        )
        for mutation in mutations:
            with self.subTest(mutation=mutation):
                case = self.make_case(mutation)
                if mutation == "non_object_usage":
                    result_path = case.diff_results / "instances" / compare_metrics._result_filename(
                        self.records[0]["instance_id"]
                    )
                    result = read_json(result_path)
                    result["review"]["summary"] = []
                    write_json(result_path, result)
                else:
                    metrics = read_json(case.diff_metrics)
                    if mutation == "non_object_metrics":
                        metrics["summary"] = []
                    elif mutation == "missing_instances":
                        metrics["summary"]["missing_instances"] = 1
                    elif mutation == "wrong_count":
                        metrics["summary"]["generated_notes"] += 1
                    elif mutation == "wrong_score":
                        metrics["summary"]["balanced_score"] = 1
                    elif mutation == "wrong_tokens":
                        metrics["summary"]["total_tokens"] += 1
                    else:
                        metrics["summary"]["total_duration_seconds"] += 1
                    write_json(case.diff_metrics, metrics)
                self.assert_rejected(case)

    def test_zero_denominators_are_explicit(self):
        zero_specs = {
            arm: [compare_metrics.ZERO_COUNTS for _ in self.records] for arm in ("diff", "repo")
        }
        case = self.make_case("zero", specs=zero_specs, zero_diff_usage=True)
        report = self.compare(case)
        for arm in report["arms"].values():
            self.assertEqual(arm["micro"], {"precision": 0.0, "recall": 0.0, "f1": 0.0})
        ratio = report["full_repository_over_diff_token_ratio"]
        self.assertIsNone(ratio["value"])
        self.assertEqual(ratio["status"], "undefined_zero_diff_tokens")
        self.assertEqual(report["bootstrap"]["percentile_95_interval"], [0.0, 0.0])

    def test_missing_cache_read_tokens_means_zero(self):
        case = self.make_case("cache-absent")
        for index, record in enumerate(self.records):
            result_path = case.diff_results / "instances" / compare_metrics._result_filename(
                record["instance_id"]
            )
            result = read_json(result_path)
            del result["review"]["summary"]["cache_read_tokens"]
            write_json(result_path, result)
        report = self.compare(case)
        self.assertEqual(report["arms"]["diff"]["usage"]["cache_read_tokens"], 0)
        self.assertEqual(report["arms"]["diff"]["usage"]["uncached_input_tokens"], 300)

    def test_repository_cluster_bootstrap_is_deterministic(self):
        case = self.make_case("bootstrap")
        first = self.compare(case, seed=19, repetitions=32)["bootstrap"]
        second = self.compare(case, seed=19, repetitions=32)["bootstrap"]
        self.assertEqual(first, second)
        self.assertEqual(first["resampling_unit"], "repository")
        self.assertEqual(first["repository_count"], 2)
        self.assertIn("not generalizable", first["warning"])

        names = ["owner/a", "owner/b"]
        per_repo = {}
        for arm in ("diff", "repo"):
            per_repo[arm] = {}
            for name in names:
                selected = [
                    counts
                    for record, counts in zip(self.records, self.specs[arm])
                    if record["repo"] == name
                ]
                per_repo[arm][name] = sum(selected, compare_metrics.ZERO_COUNTS)
        rng = random.Random(19)
        expected = []
        for _ in range(32):
            sampled = {arm: compare_metrics.ZERO_COUNTS for arm in ("diff", "repo")}
            for _ in names:
                name = names[rng.randrange(len(names))]
                for arm in ("diff", "repo"):
                    sampled[arm] += per_repo[arm][name]
            expected.append(official_micro_unrounded(sampled["repo"]) - official_micro_unrounded(sampled["diff"]))
        expected.sort()
        self.assertAlmostEqual(first["percentile_95_interval"][0], percentile(expected, 0.025))
        self.assertAlmostEqual(first["percentile_95_interval"][1], percentile(expected, 0.975))

    def test_reviewer_cost_formula_and_judge_exclusion(self):
        case = self.make_case("cost")
        pricing = case.dataset.parent / "pricing.json"
        write_json(pricing, {"prompt": 0.01, "cache_read": 0.001, "completion": 0.1})
        report = self.compare(case, pricing_path=pricing)
        cost = report["reviewer_cost"]
        self.assertAlmostEqual(cost["arms"]["diff"]["total"], 7.92)
        self.assertAlmostEqual(cost["arms"]["full_repository"]["total"], 15.84)
        self.assertAlmostEqual(cost["difference_full_repository_minus_diff"], 7.92)
        self.assertEqual(cost["judge_cost"], "excluded")
        self.assertIn("Uncached input", " ".join(cost["assumptions"]))

    def test_malformed_data_pricing_and_cache_accounting_never_fail_open(self):
        for mutation in ("malformed_json", "bad_hit", "bad_pricing", "negative_pricing", "excess_cache"):
            with self.subTest(mutation=mutation):
                case = self.make_case(mutation)
                pricing = None
                if mutation == "malformed_json":
                    case.diff_metrics.write_text("{", encoding="utf-8")
                elif mutation == "bad_hit":
                    metrics = read_json(case.diff_metrics)
                    metrics["eval_res"][0]["generated_comments"][0]["hit_new_gt"] = False
                    write_json(case.diff_metrics, metrics)
                elif mutation in ("bad_pricing", "negative_pricing"):
                    pricing = case.dataset.parent / "pricing.json"
                    value = {"prompt": 0.01, "cache_read": 0.001, "completion": 0.1}
                    if mutation == "bad_pricing":
                        del value["cache_read"]
                    else:
                        value["prompt"] = -1
                    write_json(pricing, value)
                else:
                    result_path = case.diff_results / "instances" / compare_metrics._result_filename(
                        self.records[0]["instance_id"]
                    )
                    result = read_json(result_path)
                    result["review"]["summary"]["cache_read_tokens"] = 101
                    write_json(result_path, result)
                with self.assertRaises(compare_metrics.ComparisonError):
                    self.compare(case, pricing_path=pricing)

    def test_cli_outputs_only_aggregates_and_returns_failure(self):
        case = self.make_case("cli")
        stdout = io.StringIO()
        stderr = io.StringIO()
        with redirect_stdout(stdout), redirect_stderr(stderr):
            status = compare_metrics.main(
                [
                    "--dataset", str(case.dataset),
                    "--diff-metrics", str(case.diff_metrics),
                    "--repo-metrics", str(case.repo_metrics),
                    "--diff-results", str(case.diff_results),
                    "--repo-results", str(case.repo_results),
                    "--repetitions", "5",
                ]
            )
        self.assertEqual(status, 0)
        self.assertNotIn(REFERENCE_SENTINEL, stdout.getvalue())
        self.assertNotIn(GENERATED_SENTINEL, stdout.getvalue())
        self.assertEqual(stderr.getvalue(), "")

        metrics = read_json(case.diff_metrics)
        metrics["summary"]["missing_instances"] = 1
        write_json(case.diff_metrics, metrics)
        stdout = io.StringIO()
        with redirect_stdout(stdout), redirect_stderr(stderr):
            status = compare_metrics.main(
                [
                    "--dataset", str(case.dataset),
                    "--diff-metrics", str(case.diff_metrics),
                    "--repo-metrics", str(case.repo_metrics),
                    "--diff-results", str(case.diff_results),
                    "--repo-results", str(case.repo_results),
                ]
            )
        self.assertEqual(status, 1)
        self.assertEqual(stdout.getvalue(), "")


def official_micro_unrounded(counts):
    precision = counts.matched_generated / counts.generated if counts.generated else 0.0
    recall = counts.matched_reference / counts.expected if counts.expected else 0.0
    return 2 * precision * recall / (precision + recall) if precision + recall else 0.0


def percentile(values, probability):
    position = (len(values) - 1) * probability
    lower = math.floor(position)
    upper = math.ceil(position)
    fraction = position - lower
    return values[lower] * (1 - fraction) + values[upper] * fraction


if __name__ == "__main__":
    unittest.main()
