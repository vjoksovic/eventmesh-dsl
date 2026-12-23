from pathlib import Path

from generator.render import generate_services
from generator.writer import header_for
from test_ir import make_ecommerce_ir


GOLDEN_ROOT = Path(__file__).resolve().parent / "golden" / "ecommerce"


def _relative_files(root: Path) -> set[str]:
    return {
        path.relative_to(root).as_posix()
        for path in root.rglob("*")
        if path.is_file()
    }


def test_reference_model_matches_golden_files(tmp_path: Path) -> None:
    generate_services(make_ecommerce_ir(), tmp_path)

    generated = _relative_files(tmp_path)
    expected = _relative_files(GOLDEN_ROOT)

    assert generated == expected
    for relative in sorted(expected):
        actual = (tmp_path / relative).read_text(encoding="utf-8")
        golden = (GOLDEN_ROOT / relative).read_text(encoding="utf-8")
        assert actual == golden, relative


def test_incremental_generation_leaves_unchanged_files_untouched(tmp_path: Path) -> None:
    generate_services(make_ecommerce_ir(), tmp_path)
    tracked = tmp_path / "services/order-service/gen/events/order_created.go"
    first = tracked.read_text(encoding="utf-8")
    mtime = tracked.stat().st_mtime_ns

    generate_services(make_ecommerce_ir(), tmp_path)

    assert tracked.read_text(encoding="utf-8") == first
    assert tracked.stat().st_mtime_ns == mtime


def test_incremental_generation_removes_stale_gen_files(tmp_path: Path) -> None:
    generate_services(make_ecommerce_ir(), tmp_path)
    stale = tmp_path / "services/order-service/gen/events/legacy.go"
    stale.write_text(
        header_for(stale, "event.go.j2", "Legacy") + "package events\n",
        encoding="utf-8",
    )

    generate_services(make_ecommerce_ir(), tmp_path)

    assert not stale.exists()
    assert (tmp_path / "services/order-service/gen/events/order_created.go").exists()


def test_incremental_generation_preserves_internal_handlers(tmp_path: Path) -> None:
    generate_services(make_ecommerce_ir(), tmp_path)
    handlers = tmp_path / "services/order-service/internal/handlers/handlers.go"
    handlers.write_text(
        "package handlers\n\n// manual business logic\n",
        encoding="utf-8",
    )

    generate_services(make_ecommerce_ir(), tmp_path)

    assert handlers.read_text(encoding="utf-8") == (
        "package handlers\n\n// manual business logic\n"
    )
