#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors
"""Synthetic tests for freezing AACR data and pinning OCR options."""

import io
import json
import os
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import aacr_context
import ocr_context

ROOT = Path(__file__).resolve().parent
ANNOTATION_SENTINEL = "synthetic annotation body"


def read_jsonl(path):
    return [json.loads(line) for line in path.read_text(encoding="utf-8").splitlines()]


def write_jsonl(path, records):
    path.write_text(
        "".join(json.dumps(record, sort_keys=True) + "\n" for record in records),
        encoding="utf-8",
    )


def git(repository, *arguments):
    environment = {
        "PATH": os.environ.get("PATH", os.defpath),
        "GIT_CONFIG_GLOBAL": os.devnull,
        "GIT_CONFIG_NOSYSTEM": "1",
        "GIT_AUTHOR_DATE": "2026-01-01T00:00:00Z",
        "GIT_COMMITTER_DATE": "2026-01-01T00:00:00Z",
    }
    result = subprocess.run(
        ["git", "-C", str(repository), *arguments],
        env=environment,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
        check=False,
    )
    if result.returncode:
        raise AssertionError(result.stderr)
    return result.stdout.strip()


class HarnessTestCase(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix=".test-", dir=ROOT)
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)

    def make_dataset(self, repository, repository_count=10):
        repository.mkdir()
        raw_records = []
        converted_records = []
        for repository_index in range(repository_count):
            pull_count = 2 if repository_index == 0 else 1
            for pull_index in range(pull_count):
                number = repository_index * 2 + pull_index + 1
                repo = f"owner{repository_index}/project{repository_index}"
                base = f"{1000 + number:040x}"
                head = f"{number:07x}{2000 + number:033x}"
                instance_id = f"{repo.replace('/', '__')}@{head[:7]}"
                annotations = [
                    {
                        "path": "module.py",
                        "note": ANNOTATION_SENTINEL,
                        "from_line": 1,
                        "to_line": 1,
                        "side": "right",
                    }
                ]
                references = [
                    {
                        "path": "module.py",
                        "start_line": 1,
                        "end_line": 1,
                        "side": "right",
                        "text": ANNOTATION_SENTINEL,
                    }
                ]
                if number == 1:
                    annotations.append(
                        {
                            "path": "other.py",
                            "note": "second synthetic annotation",
                            "from_line": 3,
                            "to_line": 2,
                            "side": "left",
                        }
                    )
                    references.append(
                        {
                            "path": "other.py",
                            "start_line": 2,
                            "end_line": 3,
                            "side": "left",
                            "text": "second synthetic annotation",
                        }
                    )
                raw_records.append(
                    {
                        "githubPrUrl": f"https://github.com/{repo}/pull/{number}",
                        "source_commit": base,
                        "target_commit": head,
                        "project_main_language": "Python",
                        "comments": annotations,
                    }
                )
                converted_records.append(
                    {
                        "instance_id": instance_id,
                        "repo": repo,
                        "base_commit": base,
                        "head_commit": head,
                        "reference_comments": references,
                    }
                )
        converted_records.reverse()
        raw_path = repository / "dataset/v2/positive_samples.json"
        converted_path = repository / "evaluation/data/aacr_bench_v2.jsonl"
        raw_path.parent.mkdir(parents=True)
        converted_path.parent.mkdir(parents=True)
        raw_path.write_text(json.dumps(raw_records, indent=1), encoding="utf-8")
        write_jsonl(converted_path, converted_records)
        tracked = [
            "evaluation/converters/aacr_bench.py",
            "evaluation/schema.py",
            "evaluation/config.py",
            "evaluation/judge.py",
        ]
        for index, relative in enumerate(tracked):
            path = repository / relative
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(f"# synthetic tracked source {index}\n", encoding="utf-8")
        git(repository, "init", "--quiet")
        git(repository, "add", "--", "dataset/v2/positive_samples.json", *tracked)
        git(
            repository,
            "-c",
            "user.name=Synthetic",
            "-c",
            "user.email=synthetic@example.com",
            "commit",
            "--quiet",
            "-m",
            "synthetic source",
        )
        source_commit = git(repository, "rev-parse", "HEAD")
        return raw_path, converted_path, converted_records, repository, source_commit

    def freeze_dataset(self, name):
        raw, converted, expected_order, repository, commit = self.make_dataset(
            self.root / name
        )
        output = self.root / f"{name}-frozen"
        manifest = aacr_context.freeze(
            raw, converted, output, repository, source_commit=commit
        )
        return raw, converted, expected_order, output, manifest, repository, commit

    def test_deterministic_disjoint_split_preserves_every_record_and_order(self):
        raw1, converted1, order1, output1, manifest1, _, commit1 = self.freeze_dataset("one")
        raw2, converted2, order2, output2, manifest2, _, commit2 = self.freeze_dataset("two")

        self.assertEqual(commit1, commit2)
        self.assertEqual(manifest1, manifest2)
        development = aacr_context.OUTPUT_FILES["development"]
        held_out = aacr_context.OUTPUT_FILES["held_out"]
        self.assertEqual(development, "aacr_bench_v2_dev.jsonl")
        self.assertEqual(held_out, "aacr_bench_v2_heldout.jsonl")
        self.assertEqual((output1 / development).read_bytes(), (output2 / development).read_bytes())
        self.assertEqual((output1 / held_out).read_bytes(), (output2 / held_out).read_bytes())
        self.assertFalse((output1 / "dev.jsonl").exists())
        self.assertFalse((output1 / "heldout.jsonl").exists())
        self.assertEqual(manifest1["counts"]["repositories"], 10)
        self.assertEqual(manifest1["counts"]["development_repositories"], 8)
        self.assertEqual(manifest1["counts"]["held_out_repositories"], 2)
        self.assertEqual(manifest1["counts"]["records"], 11)

        assignments = {
            item["repository"]: item["assignment"]
            for item in manifest1["repositories"]
        }
        partitions = {
            name: read_jsonl(output1 / filename)
            for name, filename in (("development", development), ("held_out", held_out))
        }
        self.assertTrue(partitions["development"])
        self.assertTrue(partitions["held_out"])
        self.assertNotIn(ANNOTATION_SENTINEL, (output1 / "manifest.json").read_text())

        combined_ids = []
        for name, records in partitions.items():
            expected = [
                record["instance_id"]
                for record in order1
                if assignments[record["repo"]] == name
            ]
            self.assertEqual([record["instance_id"] for record in records], expected)
            self.assertTrue(all(assignments[record["repo"]] == name for record in records))
            combined_ids.extend(record["instance_id"] for record in records)
        self.assertCountEqual(combined_ids, [record["instance_id"] for record in order1])
        self.assertEqual(len(combined_ids), len(set(combined_ids)))
        self.assertTrue(
            {record["repo"] for record in partitions["development"]}.isdisjoint(
                record["repo"] for record in partitions["held_out"]
            )
        )
        self.assertEqual(
            aacr_context.verify(raw1, converted1, output1, self.root / "one", source_commit=commit1),
            manifest1,
        )
        self.assertEqual(order1, order2)
        self.assertEqual(raw2.read_bytes(), raw1.read_bytes())
        self.assertEqual(converted2.read_bytes(), converted1.read_bytes())

    def test_tampering_is_rejected(self):
        for mutation in (
            "source_hash",
            "duplicate_id",
            "missing_id",
            "cross_repo_leakage",
            "changed_assignment",
            "altered_content",
            "malformed_manifest",
        ):
            with self.subTest(mutation=mutation):
                raw, converted, _, output, _, repository, commit = self.freeze_dataset(mutation)
                dev = output / aacr_context.OUTPUT_FILES["development"]
                heldout = output / aacr_context.OUTPUT_FILES["held_out"]
                if mutation == "source_hash":
                    raw.write_bytes(raw.read_bytes() + b"\n")
                elif mutation == "duplicate_id":
                    first = dev.read_bytes().splitlines(keepends=True)[0]
                    dev.write_bytes(dev.read_bytes() + first)
                elif mutation == "missing_id":
                    dev.write_bytes(b"".join(dev.read_bytes().splitlines(keepends=True)[1:]))
                elif mutation == "cross_repo_leakage":
                    dev_bytes = dev.read_bytes()
                    dev.write_bytes(heldout.read_bytes())
                    heldout.write_bytes(dev_bytes)
                elif mutation == "changed_assignment":
                    path = output / "manifest.json"
                    manifest = json.loads(path.read_text())
                    manifest["repositories"][0]["assignment"] = (
                        "held_out"
                        if manifest["repositories"][0]["assignment"] == "development"
                        else "development"
                    )
                    path.write_text(json.dumps(manifest), encoding="utf-8")
                elif mutation == "altered_content":
                    records = read_jsonl(dev)
                    records[0]["reference_comments"][0]["text"] = "tampered"
                    write_jsonl(dev, records)
                else:
                    (output / "manifest.json").write_text("{", encoding="utf-8")

                with self.assertRaises(aacr_context.HarnessError):
                    aacr_context.verify(raw, converted, output, repository, source_commit=commit)

    def test_freeze_rejects_duplicate_and_missing_converted_ids(self):
        for mutation in ("duplicate", "missing"):
            with self.subTest(mutation=mutation):
                raw, converted_path, records, repository, commit = self.make_dataset(
                    self.root / mutation
                )
                if mutation == "duplicate":
                    records.append(records[0])
                else:
                    records.pop()
                write_jsonl(converted_path, records)
                with self.assertRaises(aacr_context.HarnessError):
                    aacr_context.freeze(
                        raw,
                        converted_path,
                        self.root / f"{mutation}-out",
                        repository,
                        source_commit=commit,
                    )

    def test_reference_comments_must_match_raw_annotations_exactly(self):
        for mutation in (
            "path",
            "text",
            "start_line",
            "end_line",
            "side",
            "injected",
            "missing",
            "reordered",
            "extra_field",
            "absent_array",
        ):
            with self.subTest(mutation=mutation):
                raw, converted_path, records, repository, commit = self.make_dataset(
                    self.root / mutation
                )
                target = next(record for record in records if len(record["reference_comments"]) == 2)
                comments = target["reference_comments"]
                if mutation in ("path", "text", "start_line", "end_line", "side"):
                    key = mutation
                    comments[0][key] = "tampered" if key in ("path", "text", "side") else 99
                elif mutation == "injected":
                    comments.append(dict(comments[0]))
                elif mutation == "missing":
                    comments.pop()
                elif mutation == "reordered":
                    comments.reverse()
                elif mutation == "extra_field":
                    comments[0]["unexpected"] = True
                else:
                    del target["reference_comments"]
                write_jsonl(converted_path, records)
                with self.assertRaises(aacr_context.HarnessError):
                    aacr_context.freeze(
                        raw, converted_path, self.root / f"{mutation}-out", repository, source_commit=commit
                    )

    def test_source_checkout_and_tracked_tampering_are_enforced(self):
        raw, converted, _, output, _, repository, commit = self.freeze_dataset("checkout")
        judge = repository / "evaluation/judge.py"
        judge.write_text("# independently patched judge\n", encoding="utf-8")
        self.assertEqual(
            aacr_context.verify(raw, converted, output, repository, source_commit=commit),
            json.loads((output / "manifest.json").read_text(encoding="utf-8")),
        )

        converter = repository / "evaluation/converters/aacr_bench.py"
        original = converter.read_bytes()
        converter.write_bytes(original + b"# tampered\n")
        with self.assertRaisesRegex(aacr_context.HarnessError, "Tracked source file differs"):
            aacr_context.verify(raw, converted, output, repository, source_commit=commit)
        converter.write_bytes(original)

        raw_original = raw.read_bytes()
        raw.write_bytes(raw_original + b"\n")
        with self.assertRaisesRegex(aacr_context.HarnessError, "Tracked source file differs"):
            aacr_context.verify(raw, converted, output, repository, source_commit=commit)
        raw.write_bytes(raw_original)

        git(
            repository,
            "-c",
            "user.name=Synthetic",
            "-c",
            "user.email=synthetic@example.com",
            "commit",
            "--quiet",
            "--allow-empty",
            "-m",
            "wrong head",
        )
        with self.assertRaisesRegex(aacr_context.HarnessError, "Source HEAD"):
            aacr_context.verify(raw, converted, output, repository, source_commit=commit)

    def test_cli_requires_an_explicit_source_repo(self):
        with self.assertRaises(SystemExit) as caught:
            aacr_context.main(["freeze"])
        self.assertEqual(caught.exception.code, 2)


class WrapperTests(unittest.TestCase):
    def environment(self, context):
        return {"OCR_BINARY": "/opt/ocr", "OCR_CONTEXT": context}

    def test_version_passes_through_exactly(self):
        self.assertEqual(
            ocr_context.build_command(["version", "--verbose"], self.environment("diff")),
            ["/opt/ocr", "version", "--verbose"],
        )

    def test_review_arms_differ_only_in_context(self):
        pipeline_arguments = [
            "review",
            "--repo",
            "/repo",
            "--from",
            "base",
            "--to",
            "head",
            "--format",
            "json",
            "--preview",
        ]
        expected_suffix = [
            "--effort",
            "low",
            "--no-filter",
            "--no-plan",
            "--no-llm-grouping",
            "--context",
        ]
        diff = ocr_context.build_command(pipeline_arguments, self.environment("diff"))
        repo = ocr_context.build_command(pipeline_arguments, self.environment("repo"))
        self.assertEqual(diff, ["/opt/ocr", "review", *expected_suffix, "diff", *pipeline_arguments[1:]])
        self.assertEqual(repo, ["/opt/ocr", "review", *expected_suffix, "repo", *pipeline_arguments[1:]])
        self.assertEqual(diff[:8], repo[:8])
        self.assertNotEqual(diff[8], repo[8])
        self.assertEqual(diff[9:], repo[9:])

    def test_review_rejects_pinned_flag_overrides(self):
        pinned_flags = ("--effort", "--context", "--no-filter", "--no-plan", "--no-llm-grouping")
        for flag in pinned_flags:
            for arguments in ([flag, "override"], [f"{flag}=override"]):
                with self.subTest(arguments=arguments):
                    with self.assertRaisesRegex(ocr_context.WrapperError, "cannot be overridden"):
                        ocr_context.build_command(
                            ["review", *arguments], self.environment("diff")
                        )

    def test_wrapper_requires_explicit_safe_environment_and_command(self):
        invalid_environments = [
            {},
            {"OCR_BINARY": "/opt/ocr"},
            {"OCR_CONTEXT": "diff"},
            self.environment("repository"),
        ]
        for environment in invalid_environments:
            with self.subTest(environment=environment):
                with self.assertRaises(ocr_context.WrapperError):
                    ocr_context.build_command(["version"], environment)
        with self.assertRaises(ocr_context.WrapperError):
            ocr_context.build_command(["scan"], self.environment("diff"))

    def test_main_executes_the_built_command(self):
        with patch.dict(os.environ, self.environment("repo"), clear=True):
            with patch.object(ocr_context.os, "execvp") as execute:
                ocr_context.main(["version"])
        execute.assert_called_once_with("/opt/ocr", ["/opt/ocr", "version"])

    def test_main_reports_execution_failure(self):
        stderr = io.StringIO()
        with patch.dict(os.environ, self.environment("repo"), clear=True):
            with patch.object(
                ocr_context.os, "execvp", side_effect=OSError("synthetic exec failure")
            ):
                with patch.object(ocr_context.sys, "stderr", stderr):
                    status = ocr_context.main(["version"])
        self.assertEqual(status, 127)
        self.assertIn("OCR wrapper failed: could not execute /opt/ocr", stderr.getvalue())
        self.assertIn("synthetic exec failure", stderr.getvalue())


if __name__ == "__main__":
    unittest.main()
