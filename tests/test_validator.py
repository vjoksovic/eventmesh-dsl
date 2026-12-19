from pathlib import Path

import pytest
from textx import TextXSemanticError, metamodel_from_file

from dsl import go_identifier, validate


ROOT = Path(__file__).resolve().parents[1]


@pytest.fixture(scope="module")
def metamodel():
    return metamodel_from_file(ROOT / "dsl" / "eventmesh.tx")


def test_reference_model_is_valid(metamodel) -> None:
    validate(metamodel.model_from_file(ROOT / "examples" / "ecommerce.em"))
    assert go_identifier("orderId") == "OrderID"
    assert go_identifier("orderID") == "OrderID"
    assert go_identifier("order_id") == "OrderID"
    assert go_identifier("createdAt") == "CreatedAt"


@pytest.mark.parametrize(
    ("declarations", "message", "line"),
    [
        (
            "event OrderCreated {}\nevent OrderCreated {}",
            "Duplicate Event name 'OrderCreated'",
            4,
        ),
        (
            "service OrderService { port 8080 }\nservice OrderService { port 8081 }",
            "Duplicate Service name 'OrderService'",
            4,
        ),
        (
            "service A {\n  port 8080\n}\nservice B {\n  port 8080\n}",
            "Duplicate service port 8080",
            7,
        ),
        (
            "event E {\n  orderId: uuid\n  orderId: string\n}",
            "Duplicate field name 'orderId' in Event 'E'",
            5,
        ),
        (
            "event E {\n  map: string\n}",
            "Field name 'map' in Event 'E' is a reserved Go keyword",
            4,
        ),
        (
            "event E {\n  orderId: uuid\n  orderID: string\n}",
            "Fields 'orderId' and 'orderID' in Event 'E' "
            "both map to Go identifier 'OrderID'",
            5,
        ),
        (
            "event OrderCreated {}\nevent order_created {}",
            "Event names 'OrderCreated' and 'order_created' "
            "both map to Go identifier 'OrderCreated'",
            4,
        ),
        (
            "service OrderService { port 8080 }\n"
            "service order_service { port 8081 }",
            "Service names 'OrderService' and 'order_service' "
            "both map to Go identifier 'OrderService'",
            4,
        ),
    ],
)
def test_invalid_declaration_reports_exact_location(
    metamodel, tmp_path, declarations, message, line
) -> None:
    source = tmp_path / "invalid.em"
    source.write_text(
        'system Demo {\n  broker { host "rabbitmq" port 5672 }\n'
        f"{declarations}\n}}\n"
    )

    with pytest.raises(TextXSemanticError) as raised:
        validate(metamodel.model_from_file(source))

    error = raised.value
    assert message in str(error)
    assert error.filename == str(source)
    assert error.line == line


def test_same_field_name_in_different_events_is_allowed(metamodel) -> None:
    model = metamodel.model_from_str('''
        system Demo {
          broker { host "rabbitmq" port 5672 }
          event A { id: uuid }
          event B { id: uuid }
          service S { port 8080 }
          service T { port 8081 }
        }
    ''')
    validate(model)
