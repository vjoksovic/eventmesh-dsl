from generator.ir import (
    BrokerIR,
    EndpointIR,
    EventIR,
    FieldIR,
    ServiceIR,
    SubscriptionIR,
    SystemIR,
)
from generator.prepare import prepare
from test_ir import make_ecommerce_ir


def test_prepare_maps_dsl_types_and_sorts_reference_fixture() -> None:
    prepared = prepare(make_ecommerce_ir())

    order_created, payment_processed = prepared.events
    assert [event.name for event in prepared.events] == [
        "OrderCreated",
        "PaymentProcessed",
    ]
    assert [field.name for field in order_created.fields] == [
        "createdAt",
        "customerId",
        "orderId",
        "totalAmount",
    ]
    assert [(field.dsl_type, field.go_type) for field in order_created.fields] == [
        ("timestamp", "time.Time"),
        ("uuid", "string"),
        ("uuid", "string"),
        ("float", "float64"),
    ]
    assert [(field.dsl_type, field.go_type) for field in payment_processed.fields] == [
        ("uuid", "string"),
        ("bool", "bool"),
    ]

    order_service, payment_service = prepared.services
    assert [service.name for service in prepared.services] == [
        "OrderService",
        "PaymentService",
    ]
    assert [(endpoint.method, endpoint.path) for endpoint in order_service.endpoints] == [
        ("GET", "/orders/{id}"),
        ("POST", "/orders"),
    ]
    assert order_service.publishes[0] is order_created
    assert order_service.subscribes[0].event is payment_processed
    assert payment_service.publishes[0] is payment_processed
    assert payment_service.subscribes[0].event is order_created


def test_prepare_sorts_unsorted_mock_ir_deterministically() -> None:
    zeta = EventIR(
        name="ZetaHappened",
        file_name="zeta_happened.go",
        routing_key="ZetaHappened",
        fields=(
            FieldIR("zetaId", "ZetaID", "uuid", "WRONG", "zetaId", True),
            FieldIR("amount", "Amount", "float", "WRONG", "amount", True),
        ),
    )
    alpha = EventIR(
        name="AlphaHappened",
        file_name="alpha_happened.go",
        routing_key="AlphaHappened",
        fields=(
            FieldIR("when", "When", "timestamp", "WRONG", "when", False),
            FieldIR("ok", "Ok", "bool", "WRONG", "ok", True),
        ),
    )
    writer = ServiceIR(
        name="WriterService",
        slug="writer-service",
        port=8082,
        publishes=(zeta, alpha),
        endpoints=(
            EndpointIR("POST", "/zeta", "CreateZeta"),
            EndpointIR("GET", "/zeta/{id}", "GetZeta"),
            EndpointIR("GET", "/alpha", "ListAlpha"),
        ),
    )
    reader = ServiceIR(
        name="ReaderService",
        slug="reader-service",
        port=8081,
        subscribes=(
            SubscriptionIR(zeta, "reader-service.ZetaHappened", "ZetaHappenedHandler", "ZetaHappened"),
            SubscriptionIR(alpha, "reader-service.AlphaHappened", "AlphaHappenedHandler", "AlphaHappened"),
        ),
    )
    unsorted = SystemIR(
        name="Demo",
        go_module="github.com/eventmesh/demo",
        broker=BrokerIR(host="rabbitmq", port=5672, exchange="demo.events"),
        events=(zeta, alpha),
        services=(writer, reader),
        source_file="demo.em",
    )

    prepared = prepare(unsorted)

    assert [event.name for event in prepared.events] == ["AlphaHappened", "ZetaHappened"]
    assert [field.name for field in prepared.events[0].fields] == ["ok", "when"]
    assert [field.go_type for field in prepared.events[0].fields] == ["bool", "time.Time"]
    assert [field.name for field in prepared.events[1].fields] == ["amount", "zetaId"]
    assert [field.go_type for field in prepared.events[1].fields] == ["float64", "string"]
    assert [service.name for service in prepared.services] == [
        "ReaderService",
        "WriterService",
    ]
    assert [event.name for event in prepared.services[1].publishes] == [
        "AlphaHappened",
        "ZetaHappened",
    ]
    assert [sub.event.name for sub in prepared.services[0].subscribes] == [
        "AlphaHappened",
        "ZetaHappened",
    ]
    assert [(endpoint.method, endpoint.path) for endpoint in prepared.services[1].endpoints] == [
        ("GET", "/alpha"),
        ("GET", "/zeta/{id}"),
        ("POST", "/zeta"),
    ]


def test_prepare_does_not_mutate_input_ir() -> None:
    original = make_ecommerce_ir()
    original_field_order = [field.name for field in original.events[0].fields]
    original_endpoint_order = [
        (endpoint.method, endpoint.path) for endpoint in original.services[0].endpoints
    ]

    prepared = prepare(original)

    assert prepared is not original
    assert [field.name for field in original.events[0].fields] == original_field_order
    assert [
        (endpoint.method, endpoint.path) for endpoint in original.services[0].endpoints
    ] == original_endpoint_order
    assert original.events[0].fields[0].go_type == "string"
