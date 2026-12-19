"""Load an EventMesh source file and adapt its textX model to generator IR."""

from __future__ import annotations

import re
from pathlib import Path

from textx import metamodel_from_file

from dsl.validator import go_identifier, validate
from generator.ir import (
    DSL_TO_GO_TYPE,
    BrokerIR,
    EndpointIR,
    EventIR,
    FieldIR,
    ServiceIR,
    SubscriptionIR,
    SystemIR,
)


_GRAMMAR = Path(__file__).with_name("eventmesh.tx")


def _words(name: str) -> list[str]:
    """Split a DSL identifier at underscores and camel-case boundaries."""
    name = re.sub(r"([A-Z])([A-Z][a-z])", r"\1_\2", name)
    name = re.sub(r"([a-z0-9])([A-Z])", r"\1_\2", name)
    return [word for word in name.lower().split("_") if word]


def _event_ir(event) -> EventIR:
    return EventIR(
        name=event.name,
        file_name=f"{'_'.join(_words(event.name))}.go",
        routing_key=event.name,
        fields=tuple(
            FieldIR(
                name=field.name,
                go_name=go_identifier(field.name),
                dsl_type=field.type,
                go_type=DSL_TO_GO_TYPE[field.type],
                json_name=field.name,
                required=field.required,
            )
            for field in event.fields
        ),
    )


def _service_ir(service, events: dict) -> ServiceIR:
    slug = "-".join(_words(service.name))
    return ServiceIR(
        name=service.name,
        slug=slug,
        port=service.port,
        publishes=tuple(events[event] for event in service.publishes),
        subscribes=tuple(
            SubscriptionIR(
                event=events[event],
                queue_name=f"{slug}.{event.name}",
                handler_interface=f"{go_identifier(event.name)}Handler",
                handler_field=go_identifier(event.name),
            )
            for event in service.subscribes
        ),
        endpoints=tuple(
            EndpointIR(
                method=endpoint.method,
                path=endpoint.path,
                handler_name=go_identifier(endpoint.handler),
            )
            for endpoint in service.endpoints
        ),
        http_handler_interface=f"{go_identifier(service.name)}HTTPHandler",
    )


def load_and_validate(path: str | Path) -> SystemIR:
    """Parse, validate, and convert a .em file to the agreed immutable IR.

    textX syntax and reference errors and validator semantic errors propagate to
    the caller. Nonblocking validator warnings also remain visible to the caller.
    """
    source = Path(path)
    model = metamodel_from_file(_GRAMMAR).model_from_file(source)
    validate(model)

    events_by_model = {event: _event_ir(event) for event in model.events}
    return SystemIR(
        name=model.name,
        go_module=f"github.com/eventmesh/{model.name.lower()}",
        broker=BrokerIR(
            host=model.broker.host,
            port=model.broker.port,
            exchange=f"{model.name.lower()}.events",
        ),
        events=tuple(events_by_model.values()),
        services=tuple(_service_ir(service, events_by_model) for service in model.services),
        source_file=str(source),
    )
