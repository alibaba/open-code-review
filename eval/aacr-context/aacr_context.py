#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors
"""Freeze and verify repository-disjoint AACR-Bench v2 partitions."""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import subprocess
import sys
from pathlib import Path
from typing import Any

SOURCE_COMMIT = "f9d7b048b15fb3c9b063333e0141c350bd885fe0"
SPLIT_ALGORITHM = (
    "Sort repositories by SHA-256 of '<seed>\\0<repository>', then repository "
    "name. Assign the first floor(repository_count / 5 + 0.5), clamped to "
    "[1, repository_count - 1], to held-out; assign the rest to development."
)
PR_URL = re.compile(r"github\.com/([^/]+)/([^/]+)/pull/\d+", re.IGNORECASE)
COMMIT = re.compile(r"[0-9a-f]{40}")
OUTPUT_FILES = {
    "development": "aacr_bench_v2_dev.jsonl",
    "held_out": "aacr_bench_v2_heldout.jsonl",
}
CONVERTER_FILES = (
    "evaluation/converters/aacr_bench.py",
    "evaluation/schema.py",
    "evaluation/config.py",
)


class HarnessError(ValueError):
    """Invalid or inconsistent experiment data."""


def _sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def _canonical(value: Any) -> bytes:
    return json.dumps(
        value,
        ensure_ascii=False,
        sort_keys=True,
        separators=(",", ":"),
        allow_nan=False,
    ).encode("utf-8")


def _object_without_duplicate_keys(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
    result: dict[str, Any] = {}
    for key, value in pairs:
        if key in result:
            raise HarnessError(f"Duplicate JSON key: {key}")
        result[key] = value
    return result


def _reject_constant(value: str) -> None:
    raise HarnessError(f"Invalid JSON constant: {value}")


def _loads(text: str, where: str) -> Any:
    try:
        return json.loads(
            text,
            object_pairs_hook=_object_without_duplicate_keys,
            parse_constant=_reject_constant,
        )
    except json.JSONDecodeError as error:
        raise HarnessError(f"Malformed JSON in {where}: {error}") from error


def _read_json(path: Path) -> Any:
    try:
        text = path.read_text(encoding="utf-8")
    except UnicodeError as error:
        raise HarnessError(f"Non-UTF-8 input: {path}") from error
    return _loads(text, str(path))


def _read_jsonl(path: Path) -> list[dict[str, Any]]:
    try:
        lines = path.read_text(encoding="utf-8").splitlines()
    except UnicodeError as error:
        raise HarnessError(f"Non-UTF-8 input: {path}") from error
    records = []
    for line_number, line in enumerate(lines, 1):
        if not line.strip():
            raise HarnessError(f"Blank JSONL line: {path}:{line_number}")
        record = _loads(line, f"{path}:{line_number}")
        if not isinstance(record, dict):
            raise HarnessError(f"JSONL record is not an object: {path}:{line_number}")
        records.append(record)
    return records


def _required_string(record: dict[str, Any], key: str, where: str) -> str:
    value = record.get(key)
    if not isinstance(value, str) or not value.strip():
        raise HarnessError(f"{where}: {key} must be a non-empty string")
    if value != value.strip():
        raise HarnessError(f"{where}: {key} has surrounding whitespace")
    return value


def _git(source_repo: Path, *arguments: str) -> bytes:
    environment = {
        "PATH": os.environ.get("PATH", os.defpath),
        "LC_ALL": "C",
        "GIT_CONFIG_GLOBAL": os.devnull,
        "GIT_CONFIG_NOSYSTEM": "1",
        "GIT_TERMINAL_PROMPT": "0",
        "GIT_ALLOW_PROTOCOL": "",
    }
    result = subprocess.run(
        ["git", "--no-optional-locks", "-C", str(source_repo), *arguments],
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        env=environment,
        check=False,
    )
    if result.returncode:
        detail = result.stderr.decode("utf-8", errors="replace").strip()
        raise HarnessError(f"Git source check failed: {detail or arguments[0]}")
    return result.stdout


def _source_files(
    source_repo: Path, raw_path: Path, source_commit: str
) -> dict[str, str]:
    """Bind the raw input and converter implementation to immutable Git blobs."""
    repository = source_repo.resolve()
    try:
        top_level = Path(
            _git(repository, "rev-parse", "--show-toplevel").decode("utf-8").strip()
        ).resolve()
    except UnicodeError as error:
        raise HarnessError("Git returned a non-UTF-8 worktree path") from error
    if top_level != repository:
        raise HarnessError("--source-repo must be the official checkout root")
    head = _git(repository, "rev-parse", "--verify", "HEAD^{commit}").decode(
        "ascii"
    ).strip()
    if head != source_commit:
        raise HarnessError(f"Source HEAD {head} does not equal {source_commit}")

    raw = raw_path.resolve()
    try:
        raw_relative = raw.relative_to(repository).as_posix()
    except ValueError as error:
        raise HarnessError("--raw must be inside --source-repo") from error
    if raw_relative == ".git" or raw_relative.startswith(".git/"):
        raise HarnessError("--raw cannot be inside .git")

    hashes: dict[str, str] = {}
    for relative in (raw_relative, *CONVERTER_FILES):
        path = raw if relative == raw_relative else repository / relative
        expected = _git(repository, "cat-file", "blob", f"{source_commit}:{relative}")
        try:
            actual = path.read_bytes()
        except OSError as error:
            raise HarnessError(f"Cannot read tracked source file {relative}: {error}") from error
        if actual != expected:
            raise HarnessError(
                f"Tracked source file differs from {source_commit}: {relative}"
            )
        hashes[relative] = _sha256_bytes(actual)
    return hashes


def _optional_line(value: Any, where: str) -> int | None:
    if value is None:
        return None
    if isinstance(value, bool) or not isinstance(value, int) or value <= 0:
        raise HarnessError(f"{where}: line must be a positive integer or null")
    return value


def _expected_comments(raw: dict[str, Any], where: str) -> list[dict[str, Any]]:
    annotations = raw.get("comments", [])
    if annotations is None:
        annotations = []
    if not isinstance(annotations, list):
        raise HarnessError(f"{where}: comments must be an array")
    expected = []
    for index, annotation in enumerate(annotations):
        item_where = f"{where} comment {index}"
        if not isinstance(annotation, dict):
            raise HarnessError(f"{item_where}: expected an object")
        path = annotation.get("path")
        text = annotation.get("note")
        if not isinstance(path, str) or not path.strip():
            raise HarnessError(f"{item_where}: path must be a non-empty string")
        if not isinstance(text, str) or not text.strip():
            raise HarnessError(f"{item_where}: note must be a non-empty string")
        start = _optional_line(annotation.get("from_line"), item_where)
        end = _optional_line(annotation.get("to_line"), item_where)
        if start is None:
            start = end
        if end is None:
            end = start
        if start is not None and end is not None and start > end:
            start, end = end, start
        side = annotation.get("side")
        if side is not None:
            if not isinstance(side, str) or side.strip() not in ("left", "right"):
                raise HarnessError(f"{item_where}: side must be left, right, or null")
            side = side.strip()
        comment = {
            "path": path.strip(),
            "start_line": start,
            "end_line": end,
            "text": text.strip(),
        }
        if side is not None:
            comment["side"] = side
        expected.append(comment)
    return expected


def _source_records(raw_path: Path, converted_path: Path) -> tuple[
    dict[str, dict[str, Any]],
    list[dict[str, Any]],
    dict[str, list[str]],
]:
    raw_records = _read_json(raw_path)
    if not isinstance(raw_records, list) or not raw_records:
        raise HarnessError("Raw AACR-Bench input must be a non-empty JSON array")

    raw_by_id: dict[str, dict[str, Any]] = {}
    languages: dict[str, set[str]] = {}
    for index, raw in enumerate(raw_records):
        where = f"raw record {index}"
        if not isinstance(raw, dict):
            raise HarnessError(f"{where}: expected an object")
        url = _required_string(raw, "githubPrUrl", where)
        match = PR_URL.search(url)
        if match is None:
            raise HarnessError(f"{where}: invalid GitHub pull request URL")
        repo = f"{match.group(1)}/{match.group(2)}"
        base = _required_string(raw, "source_commit", where)
        head = _required_string(raw, "target_commit", where)
        language = _required_string(raw, "project_main_language", where)
        instance_id = f"{repo.replace('/', '__')}@{head[:7]}"
        if instance_id in raw_by_id:
            raise HarnessError(f"Duplicate raw instance_id: {instance_id}")
        raw_by_id[instance_id] = {
            "record": raw,
            "repo": repo,
            "base_commit": base,
            "head_commit": head,
            "reference_comments": _expected_comments(raw, where),
        }
        languages.setdefault(repo, set()).add(language)

    converted = _read_jsonl(converted_path)
    seen: set[str] = set()
    for index, record in enumerate(converted):
        where = f"converted record {index}"
        instance_id = _required_string(record, "instance_id", where)
        repo = _required_string(record, "repo", where)
        base = _required_string(record, "base_commit", where)
        head = _required_string(record, "head_commit", where)
        if instance_id in seen:
            raise HarnessError(f"Duplicate converted instance_id: {instance_id}")
        seen.add(instance_id)
        raw = raw_by_id.get(instance_id)
        if raw is None:
            raise HarnessError(f"Converted instance has no raw record: {instance_id}")
        expected = (raw["repo"], raw["base_commit"], raw["head_commit"])
        if (repo, base, head) != expected:
            raise HarnessError(f"Raw/converted commit or repository mismatch: {instance_id}")
        comments = record.get("reference_comments")
        if not isinstance(comments, list):
            raise HarnessError(f"{where}: reference_comments must be an array")
        if comments != raw["reference_comments"]:
            raise HarnessError(
                f"Reference comments differ from raw annotations: {instance_id}; "
                "modified, injected, missing, or reordered comments are not allowed"
            )

    missing = set(raw_by_id) - seen
    if missing:
        raise HarnessError(f"Raw instances missing from conversion: {sorted(missing)}")
    return raw_by_id, converted, {repo: sorted(values) for repo, values in languages.items()}


def _assign(repositories: list[str], seed: int) -> dict[str, str]:
    if len(repositories) < 2:
        raise HarnessError("At least two repositories are required")
    held_out_count = min(
        len(repositories) - 1,
        max(1, (len(repositories) + 2) // 5),
    )
    ranked = sorted(
        repositories,
        key=lambda repo: (
            hashlib.sha256(f"{seed}\0{repo}".encode("utf-8")).digest(),
            repo,
        ),
    )
    held_out = set(ranked[:held_out_count])
    return {
        repo: "held_out" if repo in held_out else "development"
        for repo in repositories
    }


def _jsonl(records: list[dict[str, Any]]) -> bytes:
    return b"".join(_canonical(record) + b"\n" for record in records)


def _expected(
    raw_path: Path,
    converted_path: Path,
    source_repo: Path,
    seed: int,
    source_commit: str,
) -> tuple[dict[str, Any], dict[str, bytes]]:
    if isinstance(seed, bool) or not isinstance(seed, int):
        raise HarnessError("Seed must be an integer")
    if COMMIT.fullmatch(source_commit) is None:
        raise HarnessError("Source commit must be a lowercase 40-character SHA")
    source_files = _source_files(source_repo, raw_path, source_commit)
    raw_by_id, converted, languages = _source_records(raw_path, converted_path)
    repositories = sorted(languages)
    assignments = _assign(repositories, seed)
    partitions = {
        name: [record for record in converted if assignments[record["repo"]] == name]
        for name in ("development", "held_out")
    }
    outputs = {
        "development": _jsonl(partitions["development"]),
        "held_out": _jsonl(partitions["held_out"]),
    }
    manifest = {
        "schema_version": 2,
        "benchmark": "AACR-Bench v2",
        "source_commit": source_commit,
        "source_files": source_files,
        "seed": seed,
        "split_algorithm": SPLIT_ALGORITHM,
        "sources": {
            "raw_sha256": _sha256_bytes(raw_path.read_bytes()),
            "converted_sha256": _sha256_bytes(converted_path.read_bytes()),
        },
        "counts": {
            "records": len(converted),
            "repositories": len(repositories),
            "development_records": len(partitions["development"]),
            "held_out_records": len(partitions["held_out"]),
            "development_repositories": sum(
                value == "development" for value in assignments.values()
            ),
            "held_out_repositories": sum(
                value == "held_out" for value in assignments.values()
            ),
        },
        "repositories": [
            {
                "repository": repo,
                "languages": languages[repo],
                "assignment": assignments[repo],
            }
            for repo in repositories
        ],
        "records": [
            {
                "instance_id": record["instance_id"],
                "repository": record["repo"],
                "raw_sha256": _sha256_bytes(
                    _canonical(raw_by_id[record["instance_id"]]["record"])
                ),
                "converted_sha256": _sha256_bytes(_canonical(record)),
            }
            for record in converted
        ],
        "outputs": {
            name: {
                "file": OUTPUT_FILES[name],
                "sha256": _sha256_bytes(data),
                "instance_ids": [
                    record["instance_id"] for record in partitions[name]
                ],
            }
            for name, data in outputs.items()
        },
    }
    return manifest, outputs


def freeze(
    raw_path: Path,
    converted_path: Path,
    output_dir: Path,
    source_repo: Path,
    seed: int = 42,
    source_commit: str = SOURCE_COMMIT,
) -> dict[str, Any]:
    manifest, outputs = _expected(
        raw_path, converted_path, source_repo, seed, source_commit
    )
    output_dir.mkdir(parents=True, exist_ok=True)
    for name, data in outputs.items():
        (output_dir / OUTPUT_FILES[name]).write_bytes(data)
    manifest_bytes = json.dumps(
        manifest, ensure_ascii=False, sort_keys=True, indent=2, allow_nan=False
    ).encode("utf-8") + b"\n"
    (output_dir / "manifest.json").write_bytes(manifest_bytes)
    return manifest


def verify(
    raw_path: Path,
    converted_path: Path,
    output_dir: Path,
    source_repo: Path,
    seed: int = 42,
    source_commit: str = SOURCE_COMMIT,
) -> dict[str, Any]:
    expected, outputs = _expected(
        raw_path, converted_path, source_repo, seed, source_commit
    )
    actual = _read_json(output_dir / "manifest.json")
    if actual != expected:
        raise HarnessError(
            "Manifest mismatch: source hashes, IDs, content hashes, languages, "
            "or assignments differ"
        )
    for name, expected_bytes in outputs.items():
        path = output_dir / OUTPUT_FILES[name]
        if path.read_bytes() != expected_bytes:
            raise HarnessError(
                f"Partition mismatch: {OUTPUT_FILES[name]} has missing, duplicate, "
                "misordered, leaked, or altered records"
            )
    return expected


def _add_common_arguments(parser: argparse.ArgumentParser) -> None:
    parser.add_argument("--raw", type=Path, required=True)
    parser.add_argument("--converted", type=Path, required=True)
    parser.add_argument("--output-dir", type=Path, required=True)
    parser.add_argument("--source-repo", type=Path, required=True)
    parser.add_argument("--seed", type=int, default=42)
    parser.add_argument("--source-commit", default=SOURCE_COMMIT)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    subparsers = parser.add_subparsers(dest="command", required=True)
    for name in ("freeze", "verify"):
        command = subparsers.add_parser(name)
        _add_common_arguments(command)
    args = parser.parse_args(argv)
    operation = freeze if args.command == "freeze" else verify
    try:
        manifest = operation(
            args.raw,
            args.converted,
            args.output_dir,
            args.source_repo,
            args.seed,
            args.source_commit,
        )
    except (HarnessError, OSError, TypeError, ValueError) as error:
        print(f"{args.command} failed: {error}", file=sys.stderr)
        return 1
    print(
        f"{args.command} OK: {manifest['counts']['records']} records, "
        f"{manifest['counts']['repositories']} repositories"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
