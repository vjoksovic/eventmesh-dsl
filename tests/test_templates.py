from pathlib import Path

from generator.prepare import prepare
from generator.render import generate_messaging, render_template
from generator.writer import GENERATOR_MARK
from test_ir import make_ecommerce_ir


def test_event_template_emits_struct_json_tags_and_required_validation() -> None:
    system = prepare(make_ecommerce_ir())
    order_created = system.events[0]

    rendered = render_template("event.go.j2", event=order_created)

    assert "type OrderCreated struct {" in rendered
    assert 'CreatedAt time.Time `json:"createdAt,omitempty"`' in rendered
    assert 'CustomerID string `json:"customerId"`' in rendered
    assert 'OrderID string `json:"orderId"`' in rendered
    assert 'TotalAmount float64 `json:"totalAmount"`' in rendered
    assert "func (e OrderCreated) Validate() error {" in rendered
    assert 'customerId is required' in rendered
    assert 'orderId is required' in rendered
    assert "createdAt is required" not in rendered
    assert '"time"' in rendered


def test_publisher_and_consumer_templates_cover_typed_messaging() -> None:
    system = prepare(make_ecommerce_ir())
    order_service = system.services[0]
    payment_service = system.services[1]

    publisher = render_template(
        "publisher.go.j2", system=system, service=order_service
    )
    consumer = render_template(
        "consumer.go.j2", system=system, service=order_service
    )
    payment_consumer = render_template(
        "consumer.go.j2", system=system, service=payment_service
    )

    assert "type OrderCreatedPublisher struct {" in publisher
    assert 'p.client.Publish(ctx, p.exchange, "OrderCreated", event)' in publisher
    assert "event.Validate()" in publisher

    assert "type PaymentProcessedHandler interface {" in consumer
    assert "Handle(events.PaymentProcessed) error" in consumer
    assert "mesh.UnmarshalEvent(body, &event)" in consumer
    assert "event.Validate()" in consumer
    assert "c.handler.Handle(event)" in consumer
    assert 'order-service.PaymentProcessed' in consumer

    assert "type OrderCreatedHandler interface {" in payment_consumer
    assert "Handle(events.OrderCreated) error" in payment_consumer


def test_generate_messaging_writes_service_gen_files(tmp_path: Path) -> None:
    generate_messaging(make_ecommerce_ir(), tmp_path)

    order_event = (
        tmp_path / "services/order-service/gen/events/order_created.go"
    ).read_text(encoding="utf-8")
    order_publisher = (
        tmp_path / "services/order-service/gen/messaging/publisher.go"
    ).read_text(encoding="utf-8")
    order_consumer = (
        tmp_path / "services/order-service/gen/messaging/consumer.go"
    ).read_text(encoding="utf-8")
    payment_event = (
        tmp_path / "services/payment-service/gen/events/payment_processed.go"
    ).read_text(encoding="utf-8")

    assert GENERATOR_MARK in order_event
    assert "Template: event.go.j2" in order_event
    assert "Model: OrderCreated" in order_event
    assert "package events" in order_event
    assert "type OrderCreatedPublisher struct" in order_publisher
    assert "type PaymentProcessedConsumer struct" in order_consumer
    assert "type PaymentProcessed struct" in payment_event
    assert (tmp_path / "services/order-service/gen/events/payment_processed.go").exists()
    assert (tmp_path / "services/payment-service/gen/events/order_created.go").exists()
    assert (tmp_path / "services/payment-service/gen/messaging/publisher.go").exists()
    assert (tmp_path / "services/payment-service/gen/messaging/consumer.go").exists()
