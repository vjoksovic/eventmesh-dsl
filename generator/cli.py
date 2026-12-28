"""Command-line interface for the EventMesh generator."""

from __future__ import annotations

import argparse
import sys
import warnings
from collections.abc import Sequence

from textx.exceptions import TextXError

from dsl import EventMeshWarning
from generator.pipeline import generate_project
from generator.writer import WriteError


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="eventmesh",
        description="Generate Go microservices from an EventMesh model.",
    )
    subparsers = parser.add_subparsers(dest="command", required=True)

    generate_parser = subparsers.add_parser(
        "generate",
        help="Generate services from a .em model",
    )
    generate_parser.add_argument("model", help="Path to the .em model file")
    generate_parser.add_argument(
        "-o",
        "--output",
        default="output",
        help="Output directory (default: output)",
    )
    return parser


def main(argv: Sequence[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)

    if args.command != "generate":
        parser.error(f"unknown command: {args.command}")

    try:
        with warnings.catch_warnings(record=True) as caught:
            warnings.simplefilter("always", EventMeshWarning)
            generate_project(args.model, args.output)
        for warning in caught:
            print(warning.message, file=sys.stderr)
    except (OSError, TextXError, WriteError, ValueError) as exc:
        print(f"eventmesh: {exc}", file=sys.stderr)
        return 1

    print(f"Generated {args.model} -> {args.output}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
