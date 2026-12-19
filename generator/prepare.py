"""Prepare a SystemIR for deterministic Jinja2 rendering.

The prep layer consumes the immutable IR produced by the DSL adapter (or by
mock fixtures during development), maps DSL field types to Go types, and sorts
events, services, fields, subscriptions, and endpoints so generated output is
stable across runs.
"""

from __future__ import annotations

from dataclasses import replace

from generator.ir import (
    DSL_TO_GO_TYPE,
    EventIR,
    FieldIR,
    ServiceIR,
    SubscriptionIR,
    SystemIR,
)


def prepare(system: SystemIR) -> SystemIR:
    """Return a prepared copy of *system* without mutating the input IR."""
    events = tuple(
        sorted(
            (_prepare_event(event) for event in system.events),
            key=lambda event: event.name,
        )
    )
    events_by_name = {event.name: event for event in events}
    services = tuple(
        sorted(
            (
                _prepare_service(service, events_by_name)
                for service in system.services
            ),
            key=lambda service: service.name,
        )
    )
    return replace(system, events=events, services=services)


def _prepare_field(field: FieldIR) -> FieldIR:
    return replace(field, go_type=DSL_TO_GO_TYPE[field.dsl_type])


def _prepare_event(event: EventIR) -> EventIR:
    fields = tuple(
        sorted(
            (_prepare_field(field) for field in event.fields),
            key=lambda field: field.name,
        )
    )
    return replace(event, fields=fields)


def _prepare_subscription(
    subscription: SubscriptionIR,
    events_by_name: dict[str, EventIR],
) -> SubscriptionIR:
    return replace(subscription, event=events_by_name[subscription.event.name])


def _prepare_service(
    service: ServiceIR,
    events_by_name: dict[str, EventIR],
) -> ServiceIR:
    publishes = tuple(
        sorted(
            (events_by_name[event.name] for event in service.publishes),
            key=lambda event: event.name,
        )
    )
    subscribes = tuple(
        sorted(
            (
                _prepare_subscription(subscription, events_by_name)
                for subscription in service.subscribes
            ),
            key=lambda subscription: subscription.event.name,
        )
    )
    endpoints = tuple(
        sorted(
            service.endpoints,
            key=lambda endpoint: (endpoint.method, endpoint.path, endpoint.handler_name),
        )
    )
    return replace(
        service,
        publishes=publishes,
        subscribes=subscribes,
        endpoints=endpoints,
    )
