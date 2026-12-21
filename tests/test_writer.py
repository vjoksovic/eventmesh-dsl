from pathlib import Path

import pytest

from generator.writer import (
    GENERATOR_MARK,
    FileWriter,
    WriteError,
    format_go,
    has_generator_header,
    header_for,
)
from test_ir import make_ecommerce_ir


def _go_body(name: str = "OrderCreated") -> str:
    return f"package events\n\ntype {name} struct{{}}\n"


def test_header_references_template_and_model_without_timestamp() -> None:
    header = header_for("order_created.go", "event.go.j2", "OrderCreated")

    assert header.startswith("// " + GENERATOR_MARK)
    assert "Template: event.go.j2" in header
    assert "Model: OrderCreated" in header
    assert "202" not in header
    assert header_for("Dockerfile", "Dockerfile.j2", "OrderService").startswith("# ")


def test_write_generated_injects_header_and_skips_unchanged_file(tmp_path: Path) -> None:
    writer = FileWriter(tmp_path)
    relative = Path("services/order-service/gen/events/order_created.go")

    assert writer.write_generated(
        relative,
        _go_body(),
        template="event.go.j2",
        element="OrderCreated",
    )
    path = tmp_path / relative
    first = path.read_text(encoding="utf-8")
    mtime = path.stat().st_mtime_ns

    assert has_generator_header(first)
    assert "Template: event.go.j2" in first
    assert "Model: OrderCreated" in first
    assert "package events" in first

    assert (
        writer.write_generated(
            relative,
            _go_body(),
            template="event.go.j2",
            element="OrderCreated",
        )
        is False
    )
    assert path.read_text(encoding="utf-8") == first
    assert path.stat().st_mtime_ns == mtime


def test_write_generated_overwrites_gen_file_when_content_changes(tmp_path: Path) -> None:
    writer = FileWriter(tmp_path)
    relative = Path("services/order-service/gen/events/order_created.go")
    writer.write_generated(
        relative, _go_body(), template="event.go.j2", element="OrderCreated"
    )

    changed = writer.write_generated(
        relative,
        "package events\n\ntype OrderCreated struct{ ID string }\n",
        template="event.go.j2",
        element="OrderCreated",
    )

    assert changed is True
    assert "ID string" in (tmp_path / relative).read_text(encoding="utf-8")


def test_cleanup_removes_only_stale_generated_files(tmp_path: Path) -> None:
    writer = FileWriter(tmp_path)
    kept = Path("services/order-service/gen/events/order_created.go")
    stale = Path("services/order-service/gen/events/legacy.go")
    handwritten = Path("services/order-service/gen/events/notes.go")

    writer.write_generated(kept, _go_body(), template="event.go.j2", element="OrderCreated")
    stale_path = tmp_path / stale
    stale_path.parent.mkdir(parents=True, exist_ok=True)
    stale_path.write_text(
        header_for(stale, "event.go.j2", "Legacy") + "package events\n",
        encoding="utf-8",
    )
    handwritten_path = tmp_path / handwritten
    handwritten_path.write_text("package events\n\n// handwritten helper\n", encoding="utf-8")

    deleted = writer.cleanup_stale_gen()

    assert stale_path in deleted or stale_path.resolve() in {path.resolve() for path in deleted}
    assert not stale_path.exists()
    assert (tmp_path / kept).exists()
    assert handwritten_path.exists()


def test_writer_never_overwrites_internal_or_deletes_removed_service(tmp_path: Path) -> None:
    writer = FileWriter(tmp_path)
    internal = tmp_path / "services/order-service/internal/handlers/handlers.go"
    internal.parent.mkdir(parents=True, exist_ok=True)
    internal.write_text("package handlers\n\n// manual business logic\n", encoding="utf-8")

    removed_service = tmp_path / "services/legacy-service"
    removed_internal = removed_service / "internal/handlers/handlers.go"
    removed_internal.parent.mkdir(parents=True, exist_ok=True)
    removed_internal.write_text("package handlers\n", encoding="utf-8")
    stale_gen = removed_service / "gen/events/legacy.go"
    stale_gen.parent.mkdir(parents=True, exist_ok=True)
    stale_gen.write_text(
        header_for(stale_gen, "event.go.j2", "Legacy") + "package events\n",
        encoding="utf-8",
    )

    with pytest.raises(WriteError, match="internal"):
        writer.write_generated(
            "services/order-service/internal/handlers/handlers.go",
            "package handlers\n",
            template="handlers.go.j2",
            element="OrderService",
        )

    writer.cleanup_stale_gen()

    assert internal.read_text(encoding="utf-8") == "package handlers\n\n// manual business logic\n"
    assert removed_service.exists()
    assert removed_internal.exists()
    assert not stale_gen.exists()


def test_ensure_skeletons_writes_todo_files_only_once(tmp_path: Path) -> None:
    writer = FileWriter(tmp_path)
    system = make_ecommerce_ir()

    created = writer.ensure_skeletons(system)
    go_mod = tmp_path / "go.mod"
    main_go = tmp_path / "services/order-service/main.go"
    handlers = tmp_path / "services/order-service/internal/handlers/handlers.go"

    assert go_mod in created or go_mod.resolve() in {path.resolve() for path in created}
    assert "module github.com/eventmesh/ecommerce" in go_mod.read_text(encoding="utf-8")
    assert "app.Run" in main_go.read_text(encoding="utf-8")
    handlers_text = handlers.read_text(encoding="utf-8")
    assert "TODO" in handlers_text
    assert "OrderServiceHTTPHandler" in handlers_text
    assert "PaymentProcessedHandler" in handlers_text
    assert GENERATOR_MARK not in handlers_text

    go_mod.write_text("module example.com/manual\n\ngo 1.23\n", encoding="utf-8")
    main_go.write_text("package main\n\nfunc main() { println(\"manual\") }\n", encoding="utf-8")
    handlers.write_text("package handlers\n\n// manual implementation\n", encoding="utf-8")

    assert writer.ensure_skeletons(system) == ()
    assert go_mod.read_text(encoding="utf-8") == "module example.com/manual\n\ngo 1.23\n"
    assert "manual" in main_go.read_text(encoding="utf-8")
    assert "manual implementation" in handlers.read_text(encoding="utf-8")


def test_gofmt_formats_generated_go_source(tmp_path: Path) -> None:
    writer = FileWriter(tmp_path)
    relative = Path("services/order-service/gen/events/order_created.go")
    writer.write_generated(
        relative,
        "package events\ntype OrderCreated struct{OrderID string}\n",
        template="event.go.j2",
        element="OrderCreated",
    )

    formatted = (tmp_path / relative).read_text(encoding="utf-8")
    assert formatted == format_go(formatted)
    assert "OrderID string" in formatted
    assert "struct{OrderID string}" not in formatted
