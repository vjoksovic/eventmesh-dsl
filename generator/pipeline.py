"""End-to-end generate pipeline: DSL model to output tree with pkg/mesh."""

from __future__ import annotations

import shutil
from pathlib import Path

from dsl.adapter import load_and_validate
from generator.ir import SystemIR
from generator.render import generate_services

_PROJECT_ROOT = Path(__file__).resolve().parents[1]
_MESH_SRC = _PROJECT_ROOT / "runtime" / "pkg" / "mesh"
_RUNTIME_SUM = _PROJECT_ROOT / "runtime" / "go.sum"


def generate_project(model_path: str | Path, output_dir: str | Path) -> SystemIR:
    """Parse a .em model, generate services, and copy the runtime mesh package."""
    source = Path(model_path)
    if not source.is_file():
        raise FileNotFoundError(f"model file not found: {source}")

    output = Path(output_dir)
    output.mkdir(parents=True, exist_ok=True)

    system = load_and_validate(source)
    generate_services(system, output)
    copy_runtime(output)
    return system


def copy_runtime(output_dir: str | Path) -> None:
    """Copy runtime/pkg/mesh and runtime/go.sum into the generated output."""
    output = Path(output_dir)
    if not _MESH_SRC.is_dir():
        raise FileNotFoundError(f"runtime mesh package not found: {_MESH_SRC}")

    destination = output / "pkg" / "mesh"
    destination.mkdir(parents=True, exist_ok=True)

    for source in sorted(_MESH_SRC.iterdir()):
        if source.is_file() and not source.name.endswith("_test.go"):
            shutil.copy2(source, destination / source.name)

    if _RUNTIME_SUM.is_file():
        shutil.copy2(_RUNTIME_SUM, output / "go.sum")
