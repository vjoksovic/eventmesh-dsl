from pathlib import Path

import pytest
from textx import TextXSemanticError

from dsl import EventMeshWarning, load_and_validate
from generator.ir import SystemIR


ROOT = Path(__file__).resolve().parents[1]


def test_reference_model_matches_generator_contract() -> None:
    source = ROOT / "examples" / "ecommerce.em"
    system = load_and_validate(source)

    assert isinstance(system, SystemIR)
    assert (system.name, system.go_module, system.source_file) == (
        "ECommerce", "github.com/eventmesh/ecommerce", str(source)
    )
    assert (system.broker.host, system.broker.port, system.broker.exchange) == (
        "rabbitmq", 5672, "ecommerce.events"
    )
    assert [(event.name, event.file_name, event.routing_key)
            for event in system.events] == [
        ("OrderCreated", "order_created.go", "OrderCreated"),
        ("PaymentProcessed", "payment_processed.go", "PaymentProcessed"),
    ]

    order_created, payment_processed = system.events
    assert [(field.name, field.go_name, field.dsl_type, field.go_type,
             field.json_name, field.required) for field in order_created.fields] == [
        ("orderId", "OrderID", "uuid", "string", "orderId", True),
        ("customerId", "CustomerID", "uuid", "string", "customerId", True),
        ("totalAmount", "TotalAmount", "float", "float64", "totalAmount", True),
        ("createdAt", "CreatedAt", "timestamp", "time.Time", "createdAt", False),
    ]
    assert [(field.name, field.go_type) for field in payment_processed.fields] == [
        ("orderId", "string"), ("success", "bool")
    ]

    order_service, payment_service = system.services
    assert (order_service.name, order_service.slug, order_service.port,
            order_service.http_handler_interface) == (
        "OrderService", "order-service", 8081, "OrderServiceHTTPHandler"
    )
    assert order_service.publishes[0] is order_created
    assert order_service.subscribes[0].event is payment_processed
    assert (order_service.subscribes[0].queue_name,
            order_service.subscribes[0].handler_interface,
            order_service.subscribes[0].handler_field) == (
        "order-service.PaymentProcessed", "PaymentProcessedHandler", "PaymentProcessed"
    )
    assert [(endpoint.method, endpoint.path, endpoint.handler_name)
            for endpoint in order_service.endpoints] == [
        ("POST", "/orders", "CreateOrder"),
        ("GET", "/orders/{id}", "GetOrder"),
    ]
    assert payment_service.publishes[0] is payment_processed
    assert payment_service.subscribes[0].event is order_created
    assert payment_service.subscribes[0].queue_name == "payment-service.OrderCreated"


def test_adapter_preserves_declaration_order_and_maps_all_types(tmp_path) -> None:
    source = tmp_path / "types.em"
    source.write_text('''system Demo {
  broker { host "rabbitmq" port 5672 }
  event Last { a: string b: int c: float d: bool e: uuid f: timestamp }
  event First {}
  service Second { port 8081 publishes Last, First }
  service FirstService { port 8082 subscribes First, Last }
}
''')

    system = load_and_validate(source)

    assert [event.name for event in system.events] == ["Last", "First"]
    assert [service.name for service in system.services] == ["Second", "FirstService"]
    assert [field.go_type for field in system.events[0].fields] == [
        "string", "int", "float64", "bool", "string", "time.Time"
    ]
    assert [event.name for event in system.services[0].publishes] == ["Last", "First"]
    assert [sub.event.name for sub in system.services[1].subscribes] == ["First", "Last"]


def test_adapter_propagates_validation_error_with_source_location(tmp_path) -> None:
    source = tmp_path / "dead.em"
    source.write_text('''system Demo {
  broker { host "rabbitmq" port 5672 }
  event Dead {}
  service Reader { port 8081 subscribes Dead }
}
''')

    with pytest.raises(TextXSemanticError) as raised:
        load_and_validate(source)

    assert "Dead event 'Dead'" in str(raised.value)
    assert raised.value.filename == str(source)
    assert raised.value.line == 3


def test_adapter_returns_ir_after_nonblocking_warning(tmp_path) -> None:
    source = tmp_path / "unconsumed.em"
    source.write_text('''system Demo {
  broker { host "rabbitmq" port 5672 }
  event Published {}
  service Writer { port 8081 publishes Published }
}
''')

    with pytest.warns(EventMeshWarning, match="has no subscribers"):
        system = load_and_validate(source)

    assert system.services[0].publishes[0] is system.events[0]
