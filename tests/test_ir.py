from dataclasses import FrozenInstanceError

import pytest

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


def make_ecommerce_ir() -> SystemIR:
    """Reference mock IR fixture corresponding to examples/ecommerce.em."""
    order_created = EventIR(
        name="OrderCreated",
        file_name="order_created.go",
        routing_key="OrderCreated",
        fields=(
            FieldIR(
                name="orderId",
                go_name="OrderID",
                dsl_type="uuid",
                go_type=DSL_TO_GO_TYPE["uuid"],
                json_name="orderId",
                required=True,
            ),
            FieldIR(
                name="customerId",
                go_name="CustomerID",
                dsl_type="uuid",
                go_type=DSL_TO_GO_TYPE["uuid"],
                json_name="customerId",
                required=True,
            ),
            FieldIR(
                name="totalAmount",
                go_name="TotalAmount",
                dsl_type="float",
                go_type=DSL_TO_GO_TYPE["float"],
                json_name="totalAmount",
                required=True,
            ),
            FieldIR(
                name="createdAt",
                go_name="CreatedAt",
                dsl_type="timestamp",
                go_type=DSL_TO_GO_TYPE["timestamp"],
                json_name="createdAt",
                required=False,
            ),
        ),
    )

    payment_processed = EventIR(
        name="PaymentProcessed",
        file_name="payment_processed.go",
        routing_key="PaymentProcessed",
        fields=(
            FieldIR(
                name="orderId",
                go_name="OrderID",
                dsl_type="uuid",
                go_type=DSL_TO_GO_TYPE["uuid"],
                json_name="orderId",
                required=True,
            ),
            FieldIR(
                name="success",
                go_name="Success",
                dsl_type="bool",
                go_type=DSL_TO_GO_TYPE["bool"],
                json_name="success",
                required=True,
            ),
        ),
    )

    order_service = ServiceIR(
        name="OrderService",
        slug="order-service",
        port=8081,
        publishes=(order_created,),
        subscribes=(
            SubscriptionIR(
                event=payment_processed,
                queue_name="order-service.PaymentProcessed",
                handler_interface="PaymentProcessedHandler",
                handler_field="PaymentProcessed",
            ),
        ),
        endpoints=(
            EndpointIR(method="POST", path="/orders", handler_name="CreateOrder"),
            EndpointIR(method="GET", path="/orders/{id}", handler_name="GetOrder"),
        ),
    )

    payment_service = ServiceIR(
        name="PaymentService",
        slug="payment-service",
        port=8082,
        publishes=(payment_processed,),
        subscribes=(
            SubscriptionIR(
                event=order_created,
                queue_name="payment-service.OrderCreated",
                handler_interface="OrderCreatedHandler",
                handler_field="OrderCreated",
            ),
        ),
    )

    return SystemIR(
        name="ECommerce",
        go_module="github.com/eventmesh/ecommerce",
        broker=BrokerIR(host="rabbitmq", port=5672, exchange="ecommerce.events"),
        events=(order_created, payment_processed),
        services=(order_service, payment_service),
        source_file="examples/ecommerce.em",
    )


def test_ecommerce_ir_fixture_properties() -> None:
    system = make_ecommerce_ir()

    assert system.broker.amqp_url == "amqp://guest:guest@rabbitmq:5672/"

    order_created, payment_processed = system.events
    assert order_created.needs_time_import is True
    assert order_created.imports == ("time",)
    assert len(order_created.required_fields) == 3
    assert order_created.fields[0].json_tag == "orderId"
    assert order_created.fields[3].json_tag == "createdAt,omitempty"

    assert payment_processed.needs_time_import is False
    assert payment_processed.imports == ()

    order_svc, payment_svc = system.services
    assert order_svc.http_handler_interface == "OrderServiceHTTPHandler"
    assert order_svc.has_http is True
    assert order_svc.has_publishers is True
    assert order_svc.has_subscribers is True
    assert [e.name for e in order_svc.events] == ["OrderCreated", "PaymentProcessed"]

    assert payment_svc.has_http is False
    assert [e.name for e in payment_svc.events] == ["OrderCreated", "PaymentProcessed"]


def test_ir_dataclasses_are_immutable() -> None:
    system = make_ecommerce_ir()
    with pytest.raises(FrozenInstanceError):
        system.name = "Other"  # type: ignore[misc]
