from pathlib import Path

from generator.prepare import prepare
from generator.render import generate_services, render_template
from generator.writer import GENERATOR_MARK
from test_ir import make_ecommerce_ir


def test_router_template_emits_http_interface_and_routes() -> None:
    system = prepare(make_ecommerce_ir())
    order_service = system.services[0]

    rendered = render_template("router.go.j2", system=system, service=order_service)

    assert "type OrderServiceHTTPHandler interface {" in rendered
    assert "CreateOrder(w http.ResponseWriter, r *http.Request)" in rendered
    assert "GetOrder(w http.ResponseWriter, r *http.Request)" in rendered
    assert 'server.Handle("GET", "/orders/{id}", handler.GetOrder)' in rendered
    assert 'server.Handle("POST", "/orders", handler.CreateOrder)' in rendered


def test_app_and_skeleton_templates_wire_handlers() -> None:
    system = prepare(make_ecommerce_ir())
    order_service = system.services[0]
    payment_service = system.services[1]

    app_go = render_template("app.go.j2", system=system, service=order_service)
    payment_app = render_template("app.go.j2", system=system, service=payment_service)
    main_go = render_template("main.go.j2", system=system, service=order_service)
    handlers = render_template("handlers.go.j2", system=system, service=order_service)
    go_mod = render_template("go.mod.j2", system=system)

    assert "type Handlers struct {" in app_go
    assert "PaymentProcessed messaging.PaymentProcessedHandler" in app_go
    assert "HTTP genhttp.OrderServiceHTTPHandler" in app_go
    assert "func Run(cfg mesh.Config, handlers Handlers) error {" in app_go
    assert "genhttp.RegisterRoutes(server, handlers.HTTP)" in app_go
    assert "NewPaymentProcessedConsumer" in app_go

    assert "HTTP genhttp.PaymentServiceHTTPHandler" not in payment_app
    assert "OrderCreated messaging.OrderCreatedHandler" in payment_app

    assert "app.Run(cfg, app.Handlers{" in main_go
    assert "HTTP: handlers.OrderServiceHTTPHandler{}" in main_go
    assert "module github.com/eventmesh/ecommerce" in go_mod
    assert "replace " not in go_mod

    assert "TODO: implement CreateOrder" in handlers
    assert "func (h PaymentProcessedHandler) Handle(event events.PaymentProcessed) error" in handlers


def test_generate_services_writes_http_app_and_skeletons(tmp_path: Path) -> None:
    generate_services(make_ecommerce_ir(), tmp_path)

    router = (tmp_path / "services/order-service/gen/http/router.go").read_text(
        encoding="utf-8"
    )
    app_go = (tmp_path / "services/order-service/gen/app/app.go").read_text(
        encoding="utf-8"
    )
    main_go = (tmp_path / "services/order-service/main.go").read_text(encoding="utf-8")
    handlers = (
        tmp_path / "services/order-service/internal/handlers/handlers.go"
    ).read_text(encoding="utf-8")

    assert GENERATOR_MARK in router
    assert "Template: router.go.j2" in router
    assert GENERATOR_MARK in app_go
    assert "Template: app.go.j2" in app_go
    assert GENERATOR_MARK not in main_go
    assert GENERATOR_MARK not in handlers
    assert (tmp_path / "go.mod").exists()
    assert not (tmp_path / "services/payment-service/gen/http/router.go").exists()
    assert (tmp_path / "services/payment-service/gen/app/app.go").exists()
    assert (tmp_path / "services/payment-service/main.go").exists()
