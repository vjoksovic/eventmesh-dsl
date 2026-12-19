"""Static semantic checks for a parsed EventMesh textX model."""

from __future__ import annotations

import re
import warnings

from textx import TextXSemanticError, get_location
from textx.model import get_model


GO_KEYWORDS = frozenset(
    "break case chan const continue default defer else fallthrough for func go "
    "goto if import interface map package range return select struct switch type var".split()
)
GO_INITIALISMS = frozenset(
    "API ASCII CPU CSS DNS EOF GUID HTML HTTP HTTPS ID IP JSON QPS RAM RPC "
    "SMTP SQL SSH TCP TLS TTL UDP UI UID UUID URI URL UTF8 VM XML".split()
)


class EventMeshWarning(UserWarning):
    """A nonblocking static semantic warning from an EventMesh model."""


def go_identifier(name: str) -> str:
    """Convert a DSL name to the exported Go spelling used by the generator."""
    words = re.sub(r"([A-Z])([A-Z][a-z])", r"\1 \2", name)
    words = re.sub(r"([a-z0-9])([A-Z])", r"\1 \2", words)
    words = words.replace("_", " ").split()
    return "".join(
        word.upper() if word.upper() in GO_INITIALISMS else word.capitalize()
        for word in words
    )


def _error(message: str, obj, location: dict | None = None) -> None:
    raise TextXSemanticError(message, **(location or get_location(obj)))


def _port_location(service) -> dict:
    """Locate the port declaration rather than the service header."""
    model = get_model(service)
    start = service._tx_position
    source = model._tx_parser.input
    match = re.search(rf"\bport\s+{service.port}\b", source[start:service._tx_position_end])
    if match is None:
        return get_location(service)
    line, col = model._tx_parser.pos_to_linecol(start + match.start())
    return {**get_location(service), "line": line, "col": col, "nchar": len(match.group())}


def _check_names(items, kind: str) -> None:
    seen_names = {}
    seen_go_names = {}
    for item in items:
        previous = seen_names.get(item.name)
        if previous is not None:
            _error(
                f"Duplicate {kind} name '{item.name}' "
                f"(first declared on line {get_location(previous)['line']})",
                item,
            )
        seen_names[item.name] = item

        converted = go_identifier(item.name)
        if not converted:
            _error(f"{kind} name '{item.name}' has no Go identifier", item)
        previous = seen_go_names.get(converted)
        if previous is not None:
            _error(
                f"{kind} names '{previous.name}' and '{item.name}' "
                f"both map to Go identifier '{converted}'",
                item,
            )
        seen_go_names[converted] = item


def validate(model) -> None:
    """Raise for invalid models and warn about published, unconsumed events."""
    _check_names(model.events, "Event")
    _check_names(model.services, "Service")

    seen_ports = {}
    for service in model.services:
        previous = seen_ports.get(service.port)
        if previous is not None:
            _error(
                f"Duplicate service port {service.port} "
                f"(first used by '{previous.name}' on line {_port_location(previous)['line']})",
                service,
                _port_location(service),
            )
        seen_ports[service.port] = service

    for event in model.events:
        seen_fields = {}
        seen_go_fields = {}
        for field in event.fields:
            previous = seen_fields.get(field.name)
            if previous is not None:
                _error(
                    f"Duplicate field name '{field.name}' in Event '{event.name}' "
                    f"(first declared on line {get_location(previous)['line']})",
                    field,
                )
            seen_fields[field.name] = field

            if field.name in GO_KEYWORDS:
                _error(
                    f"Field name '{field.name}' in Event '{event.name}' "
                    "is a reserved Go keyword",
                    field,
                )

            converted = go_identifier(field.name)
            if not converted:
                _error(
                    f"Field name '{field.name}' in Event '{event.name}' "
                    "has no Go identifier",
                    field,
                )
            previous = seen_go_fields.get(converted)
            if previous is not None:
                _error(
                    f"Fields '{previous.name}' and '{field.name}' in Event "
                    f"'{event.name}' both map to Go identifier '{converted}'",
                    field,
                )
            seen_go_fields[converted] = field

    publishers = {event: set() for event in model.events}
    subscribers = {event: set() for event in model.events}
    for service in model.services:
        for event in service.publishes:
            publishers[event].add(service.name)
        for event in service.subscribes:
            subscribers[event].add(service.name)

    # Report errors before warnings so invalid models never proceed as warning-only.
    for event in model.events:
        if subscribers[event] and not publishers[event]:
            services = ", ".join(sorted(subscribers[event]))
            _error(
                f"Dead event '{event.name}': subscribed by {services} "
                "but never published",
                event,
            )

    for event in model.events:
        if publishers[event] and not subscribers[event]:
            services = ", ".join(sorted(publishers[event]))
            location = get_location(event)
            warnings.warn_explicit(
                f"Event '{event.name}' is published by {services} "
                "but has no subscribers",
                EventMeshWarning,
                filename=location["filename"] or "<string>",
                lineno=location["line"],
            )
