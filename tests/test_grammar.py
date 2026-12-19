from pathlib import Path

import pytest
from textx import TextXSemanticError, metamodel_from_file


ROOT = Path(__file__).resolve().parents[1]
GRAMMAR = ROOT / "dsl" / "eventmesh.tx"


@pytest.fixture(scope="module")
def metamodel():
    return metamodel_from_file(GRAMMAR)


def test_reference_model_parses_and_resolves_event_references(metamodel) -> None:
    model = metamodel.model_from_file(ROOT / "examples" / "ecommerce.em")

    assert model.name == "ECommerce"
    assert (model.broker.host, model.broker.port) == ("rabbitmq", 5672)
    order_created, payment_processed = model.events
    assert [field.type for field in order_created.fields] == [
        "uuid", "uuid", "float", "timestamp"
    ]
    assert [field.required for field in order_created.fields] == [
        True, True, True, False
    ]
    order_service, payment_service = model.services
    assert order_service.publishes == [order_created]
    assert order_service.subscribes == [payment_processed]
    assert payment_service.publishes == [payment_processed]
    assert payment_service.subscribes == [order_created]
    assert [(endpoint.method, endpoint.path, endpoint.handler)
            for endpoint in order_service.endpoints] == [
        ("POST", "/orders", "CreateOrder"),
        ("GET", "/orders/{id}", "GetOrder"),
    ]


def test_all_types_methods_and_multiple_references_parse(metamodel) -> None:
    model = metamodel.model_from_str("""
        system Demo {
          broker { host "rabbitmq" port 5672 }
          event A {
            a: string b: int c: float d: bool e: uuid f: timestamp
          }
          event B {}
          service S {
            port 8080
            publishes A, B
            subscribes B
            endpoint GET "/a" handler GetA
            endpoint POST "/a" handler PostA
            endpoint PUT "/a" handler PutA
            endpoint DELETE "/a" handler DeleteA
          }
        }
    """)

    assert [field.type for field in model.events[0].fields] == [
        "string", "int", "float", "bool", "uuid", "timestamp"
    ]
    service = model.services[0]
    assert service.publishes == model.events
    assert service.subscribes == [model.events[1]]
    assert [endpoint.method for endpoint in service.endpoints] == [
        "GET", "POST", "PUT", "DELETE"
    ]


def test_unknown_event_reference_is_rejected(metamodel) -> None:
    with pytest.raises(TextXSemanticError, match='Unknown object "Missing" of class "Event"'):
        metamodel.model_from_str('''
            system Demo {
              broker { host "rabbitmq" port 5672 }
              service S { port 8080 publishes Missing }
            }
        ''')
