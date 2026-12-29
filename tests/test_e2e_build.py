"""End-to-end verification tests for generated Go code and manual handler integration."""

from __future__ import annotations

import shutil
import subprocess
from pathlib import Path

import pytest

from generator.pipeline import generate_project

PROJECT_ROOT = Path(__file__).resolve().parents[1]
ECOMMERCE_MODEL = PROJECT_ROOT / "examples" / "ecommerce.em"
ECOMMERCE_REF = PROJECT_ROOT / "examples" / "ecommerce"


def _require_go() -> str:
    go = shutil.which("go")
    if go is None:
        pytest.fail("go toolchain not found on PATH; required for E2E build verification")
    return go


def _run_go(cwd: Path, *args: str) -> subprocess.CompletedProcess[str]:
    go = _require_go()
    return subprocess.run(
        [go, *args],
        cwd=cwd,
        text=True,
        capture_output=True,
        check=False,
    )


def _plug_in_reference_manual_code(output_dir: Path) -> None:
    """Copy Issue #18 manual handlers and main.go files into a generated output tree."""
    manual_files = (
        Path("services/order-service/main.go"),
        Path("services/order-service/internal/handlers/handlers.go"),
        Path("services/payment-service/main.go"),
        Path("services/payment-service/internal/handlers/handlers.go"),
    )
    for rel in manual_files:
        shutil.copy2(ECOMMERCE_REF / rel, output_dir / rel)


def test_generated_ecommerce_compiles_with_go_build(tmp_path: Path) -> None:
    """Generating output/ from examples/ecommerce.em produces a buildable Go monorepo."""
    output_dir = tmp_path / "output"
    generate_project(ECOMMERCE_MODEL, output_dir)

    build = _run_go(output_dir, "build", "./...")
    assert build.returncode == 0, f"go build ./... failed:\n{build.stdout}\n{build.stderr}"

    vet = _run_go(output_dir, "vet", "./...")
    assert vet.returncode == 0, f"go vet ./... failed:\n{vet.stdout}\n{vet.stderr}"


def test_manual_handlers_compile_and_model_change_fails_compile_without_overwriting_internal(
    tmp_path: Path,
) -> None:
    """Plugging in Issue #18 handlers builds cleanly; breaking model changes fail go build
    in manual code while preserving internal/ untouched."""
    output_dir = tmp_path / "output"
    generate_project(ECOMMERCE_MODEL, output_dir)
    _plug_in_reference_manual_code(output_dir)

    order_handlers_path = output_dir / "services/order-service/internal/handlers/handlers.go"
    payment_handlers_path = output_dir / "services/payment-service/internal/handlers/handlers.go"
    order_handlers_before = order_handlers_path.read_text(encoding="utf-8")
    payment_handlers_before = payment_handlers_path.read_text(encoding="utf-8")

    # Initial build with manual handlers must succeed.
    initial_build = _run_go(output_dir, "build", "./...")
    assert initial_build.returncode == 0, (
        f"initial go build ./... with manual handlers failed:\n"
        f"{initial_build.stdout}\n{initial_build.stderr}"
    )

    # Modify the .em model: add a field to OrderCreated, change totalAmount type, and add an endpoint.
    modified_model = tmp_path / "ecommerce_modified.em"
    original_dsl = ECOMMERCE_MODEL.read_text(encoding="utf-8")
    updated_dsl = original_dsl.replace(
        "    totalAmount: float required\n",
        "    totalAmount: int required\n    currency: string required\n",
    ).replace(
        '    endpoint GET "/orders/{id}" handler GetOrder\n',
        '    endpoint GET "/orders/{id}" handler GetOrder\n'
        '    endpoint DELETE "/orders/{id}" handler CancelOrder\n',
    )
    assert updated_dsl != original_dsl
    modified_model.write_text(updated_dsl, encoding="utf-8")

    # Regenerate into the same output directory.
    generate_project(modified_model, output_dir)

    # Manual internal/ handlers must NEVER be overwritten.
    assert order_handlers_path.read_text(encoding="utf-8") == order_handlers_before
    assert payment_handlers_path.read_text(encoding="utf-8") == payment_handlers_before

    # Generated event struct reflects the model update.
    order_created_go = (
        output_dir / "services/order-service/gen/events/order_created.go"
    ).read_text(encoding="utf-8")
    assert "Currency" in order_created_go
    assert "TotalAmount int" in order_created_go

    # Go compiler must catch the contract mismatch in manual code.
    rebuilt = _run_go(output_dir, "build", "./...")
    combined_output = f"{rebuilt.stdout}\n{rebuilt.stderr}"
    assert rebuilt.returncode != 0, "expected go build ./... to fail after breaking model change"
    assert "internal/handlers/handlers.go" in combined_output
