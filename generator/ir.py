"""Intermediate Representation (IR) dataclasses for the EventMesh code generator.

The DSL parser/validator transforms a parsed textX model into these immutable,
pre-normalized dataclasses before Jinja2 rendering. Templates consume this IR
directly without performing type mapping, sorting, or identifier conversion.
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import Literal

DSLType = Literal["string", "int", "float", "bool", "uuid", "timestamp"]
HTTPMethod = Literal["GET", "POST", "PUT", "DELETE"]

DSL_TO_GO_TYPE: dict[DSLType, str] = {
    "string": "string",
    "int": "int",
    "float": "float64",
    "bool": "bool",
    "uuid": "string",
    "timestamp": "time.Time",
}


@dataclass(frozen=True)
class BrokerIR:
    """RabbitMQ broker configuration shared across the system."""

    host: str
    port: int
    exchange: str

    @property
    def amqp_url(self) -> str:
        return f"amqp://guest:guest@{self.host}:{self.port}/"


@dataclass(frozen=True)
class FieldIR:
    """A single field on a domain event, including its derived Go representation."""

    name: str
    go_name: str
    dsl_type: DSLType
    go_type: str
    json_name: str
    required: bool = False

    @property
    def json_tag(self) -> str:
        if self.required:
            return self.json_name
        return f"{self.json_name},omitempty"


@dataclass(frozen=True)
class EventIR:
    """A domain event shared between publisher and subscriber services."""

    name: str
    file_name: str
    routing_key: str
    fields: tuple[FieldIR, ...] = ()

    @property
    def needs_time_import(self) -> bool:
        return any(field.go_type == "time.Time" for field in self.fields)

    @property
    def imports(self) -> tuple[str, ...]:
        if self.needs_time_import:
            return ("time",)
        return ()

    @property
    def required_fields(self) -> tuple[FieldIR, ...]:
        return tuple(field for field in self.fields if field.required)


@dataclass(frozen=True)
class EndpointIR:
    """An HTTP endpoint exposed by a microservice."""

    method: HTTPMethod
    path: str
    handler_name: str


@dataclass(frozen=True)
class SubscriptionIR:
    """A service's subscription to a specific event with its dedicated queue."""

    event: EventIR
    queue_name: str
    handler_interface: str
    handler_field: str


@dataclass(frozen=True)
class ServiceIR:
    """A microservice to be generated under services/<slug>/."""

    name: str
    slug: str
    port: int
    publishes: tuple[EventIR, ...] = ()
    subscribes: tuple[SubscriptionIR, ...] = ()
    endpoints: tuple[EndpointIR, ...] = ()
    http_handler_interface: str = ""

    def __post_init__(self) -> None:
        if not self.http_handler_interface:
            object.__setattr__(self, "http_handler_interface", f"{self.name}HTTPHandler")

    @property
    def events(self) -> tuple[EventIR, ...]:
        """Deduplicated, deterministically sorted events used by this service."""
        by_name: dict[str, EventIR] = {ev.name: ev for ev in self.publishes}
        for sub in self.subscribes:
            by_name.setdefault(sub.event.name, sub.event)
        return tuple(by_name[name] for name in sorted(by_name))

    @property
    def has_publishers(self) -> bool:
        return bool(self.publishes)

    @property
    def has_subscribers(self) -> bool:
        return bool(self.subscribes)

    @property
    def has_http(self) -> bool:
        return bool(self.endpoints)


@dataclass(frozen=True)
class SystemIR:
    """Top-level IR representing an entire EventMesh system."""

    name: str
    go_module: str
    broker: BrokerIR
    events: tuple[EventIR, ...]
    services: tuple[ServiceIR, ...]
    source_file: str = ""
