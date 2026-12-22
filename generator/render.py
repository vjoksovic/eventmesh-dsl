"""Render generated services and one-time skeletons from a prepared SystemIR."""

from __future__ import annotations

from pathlib import Path

from jinja2 import Environment, FileSystemLoader, StrictUndefined

from generator.ir import SystemIR
from generator.prepare import prepare
from generator.writer import FileWriter

_TEMPLATES = Path(__file__).with_name("templates")
_ENV = Environment(
    loader=FileSystemLoader(_TEMPLATES),
    undefined=StrictUndefined,
    trim_blocks=True,
    lstrip_blocks=True,
    keep_trailing_newline=True,
)


def render_template(name: str, **context: object) -> str:
    """Render a Jinja2 template from generator/templates."""
    return _ENV.get_template(name).render(**context)


def generate_messaging(system: SystemIR, output_dir: str | Path) -> FileWriter:
    """Generate event structs, publishers, and consumers for every service."""
    prepared = prepare(system)
    writer = FileWriter(output_dir)

    for service in prepared.services:
        gen_root = Path("services") / service.slug / "gen"

        for event in service.events:
            writer.write_generated(
                gen_root / "events" / event.file_name,
                render_template("event.go.j2", event=event),
                template="event.go.j2",
                element=event.name,
            )

        if service.has_publishers:
            writer.write_generated(
                gen_root / "messaging" / "publisher.go",
                render_template("publisher.go.j2", system=prepared, service=service),
                template="publisher.go.j2",
                element=service.name,
            )

        if service.has_subscribers:
            writer.write_generated(
                gen_root / "messaging" / "consumer.go",
                render_template("consumer.go.j2", system=prepared, service=service),
                template="consumer.go.j2",
                element=service.name,
            )

    return writer


def generate_services(system: SystemIR, output_dir: str | Path) -> FileWriter:
    """Generate services, Docker infrastructure, and one-time skeletons."""
    writer = generate_messaging(system, output_dir)
    prepared = prepare(system)

    for service in prepared.services:
        gen_root = Path("services") / service.slug / "gen"
        if service.has_http:
            writer.write_generated(
                gen_root / "http" / "router.go",
                render_template("router.go.j2", system=prepared, service=service),
                template="router.go.j2",
                element=service.name,
            )
        writer.write_generated(
            gen_root / "app" / "app.go",
            render_template("app.go.j2", system=prepared, service=service),
            template="app.go.j2",
            element=service.name,
        )
        writer.write_generated(
            Path("services") / service.slug / "Dockerfile",
            render_template("Dockerfile.j2", service=service),
            template="Dockerfile.j2",
            element=service.name,
        )

    writer.write_generated(
        "docker-compose.yml",
        render_template("docker-compose.yml.j2", system=prepared),
        template="docker-compose.yml.j2",
        element=prepared.name,
    )

    writer.ensure_skeletons(prepared)
    writer.cleanup_stale_gen()
    return writer
