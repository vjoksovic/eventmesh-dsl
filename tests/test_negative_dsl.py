"""File-based diagnostics for all static rules and representative syntax errors."""

from pathlib import Path

import pytest
from textx import TextXSemanticError, TextXSyntaxError

from dsl import EventMeshWarning, load_and_validate


FIXTURES = Path(__file__).with_name("fixtures")


INVALID_CASES = [
        # Rule 1: unique Event and Service names.
        ("duplicate_event.em", TextXSemanticError,
         "Duplicate Event name 'OrderCreated' (first declared on line 3)", 4),
        ("duplicate_service.em", TextXSemanticError,
         "Duplicate Service name 'OrderService' (first declared on line 3)", 4),
        # Rule 2: unique service ports.
        ("duplicate_port.em", TextXSemanticError,
         "Duplicate service port 8080 (first used by 'First' on line 3)", 4),
        # Rule 3: references must resolve to declared events.
        ("unknown_event.em", TextXSemanticError,
         'Unknown object "Missing" of class "Event"', 4),
        # Rule 4: an event with subscribers requires a publisher.
        ("dead_event.em", TextXSemanticError,
         "Dead event 'OrderCreated': subscribed by Reader but never published", 3),
        # Rule 5: fields are unique within an event and cannot be Go keywords.
        ("duplicate_field.em", TextXSemanticError,
         "Duplicate field name 'orderId' in Event 'OrderCreated' "
         "(first declared on line 4)", 5),
        ("go_keyword_field.em", TextXSemanticError,
         "Field name 'map' in Event 'OrderCreated' is a reserved Go keyword", 4),
        # Rule 6: derived Go identifiers cannot collide.
        ("go_field_collision.em", TextXSemanticError,
         "Fields 'orderId' and 'orderID' in Event 'OrderCreated' "
         "both map to Go identifier 'OrderID'", 5),
        ("go_event_collision.em", TextXSemanticError,
         "Event names 'OrderCreated' and 'order_created' "
         "both map to Go identifier 'OrderCreated'", 4),
        ("go_service_collision.em", TextXSemanticError,
         "Service names 'OrderService' and 'order_service' "
         "both map to Go identifier 'OrderService'", 4),
        # Syntax errors fail during parsing, before semantic validation.
        ("bad_field_type.em", TextXSyntaxError,
         "Expected 'string' or 'int' or 'float' or 'bool' or 'uuid' "
         "or 'timestamp'", 4),
        ("bad_http_method.em", TextXSyntaxError,
         "Expected 'GET' or 'POST' or 'PUT' or 'DELETE'", 4),
        ("missing_closing_brace.em", TextXSyntaxError,
         "Expected 'event' or 'service' or '}'", 4),
]


@pytest.mark.parametrize(
    ("fixture", "error_type", "message", "line"),
    INVALID_CASES,
    ids=[case[0] for case in INVALID_CASES],
)
def test_invalid_model_reports_exact_message_and_line(
    fixture: str, error_type: type[Exception], message: str, line: int
) -> None:
    source = FIXTURES / "invalid" / fixture

    with pytest.raises(error_type) as raised:
        load_and_validate(source)

    error = raised.value
    assert error.message == message
    assert error.filename == str(source)
    assert error.line == line


def test_every_invalid_fixture_has_a_case() -> None:
    assert {path.name for path in (FIXTURES / "invalid").glob("*.em")} == {
        fixture for fixture, *_ in INVALID_CASES
    }


def test_unconsumed_event_warning_is_exact_and_nonblocking() -> None:
    source = FIXTURES / "diagnostics" / "unconsumed_event.em"

    with pytest.warns(EventMeshWarning) as captured:
        system = load_and_validate(source)

    assert len(captured) == 1
    assert str(captured[0].message) == (
        "Event 'OrderCreated' is published by Writer but has no subscribers"
    )
    assert captured[0].filename == str(source)
    assert captured[0].lineno == 3
    assert system.services[0].publishes[0] is system.events[0]
