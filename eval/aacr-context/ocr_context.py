#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors
"""Pin OCR review options and select diff or repository context."""

import os
import sys

FIXED_REVIEW_ARGUMENTS = [
    "--effort",
    "low",
    "--no-filter",
    "--no-plan",
    "--no-llm-grouping",
]
PINNED_REVIEW_FLAGS = (
    "--effort",
    "--context",
    "--no-filter",
    "--no-plan",
    "--no-llm-grouping",
)


class WrapperError(ValueError):
    """Invalid wrapper invocation or environment."""


def build_command(argv: list[str], environment: dict[str, str]) -> list[str]:
    binary = environment.get("OCR_BINARY")
    context = environment.get("OCR_CONTEXT")
    if not binary:
        raise WrapperError("OCR_BINARY must name the real OCR executable")
    if context not in ("repo", "diff"):
        raise WrapperError("OCR_CONTEXT must be exactly 'repo' or 'diff'")
    if not argv or argv[0] not in ("version", "review"):
        raise WrapperError("Only 'version' and 'review' are supported")
    if argv[0] == "version":
        return [binary, *argv]
    for argument in argv[1:]:
        for flag in PINNED_REVIEW_FLAGS:
            if argument == flag or argument.startswith(f"{flag}="):
                raise WrapperError(f"{flag} is pinned by the wrapper and cannot be overridden")
    return [
        binary,
        "review",
        *FIXED_REVIEW_ARGUMENTS,
        "--context",
        context,
        *argv[1:],
    ]


def main(argv: list[str] | None = None) -> int:
    arguments = sys.argv[1:] if argv is None else argv
    try:
        command = build_command(arguments, os.environ)
    except WrapperError as error:
        print(f"OCR wrapper failed: {error}", file=sys.stderr)
        return 2
    try:
        os.execvp(command[0], command)
    except OSError as error:
        print(f"OCR wrapper failed: could not execute {command[0]}: {error}", file=sys.stderr)
        return 127
    return 127


if __name__ == "__main__":
    sys.exit(main())
