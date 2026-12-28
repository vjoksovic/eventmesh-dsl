from pathlib import Path

from generator.prepare import prepare
from generator.render import generate_services, render_template
from generator.writer import GENERATOR_MARK
from test_ir import make_ecommerce_ir


def test_dockerfile_template_uses_output_root_as_build_context() -> None:
    system = prepare(make_ecommerce_ir())
    order_service = system.services[0]

    rendered = render_template("Dockerfile.j2", service=order_service)

    assert "COPY go.mod go.sum ./" in rendered
    assert "COPY pkg ./pkg" in rendered
    assert "COPY services/order-service ./services/order-service" in rendered
    assert "go build -o /out/service ./services/order-service" in rendered
    assert "EXPOSE 8081" in rendered


def test_compose_template_includes_rabbitmq_and_service_ports() -> None:
    system = prepare(make_ecommerce_ir())

    rendered = render_template("docker-compose.yml.j2", system=system)

    assert "rabbitmq:" in rendered
    assert 'hostname: rabbitmq' in rendered
    assert '"5672:5672"' in rendered
    assert "order-service:" in rendered
    assert "payment-service:" in rendered
    assert "dockerfile: services/order-service/Dockerfile" in rendered
    assert "dockerfile: services/payment-service/Dockerfile" in rendered
    assert '"8081:8081"' in rendered
    assert '"8082:8082"' in rendered
    assert "BROKER_HOST: rabbitmq" in rendered
    assert "context: ." in rendered


def test_generate_services_writes_docker_files_with_headers(tmp_path: Path) -> None:
    generate_services(make_ecommerce_ir(), tmp_path)

    dockerfile = (tmp_path / "services/order-service/Dockerfile").read_text(
        encoding="utf-8"
    )
    compose = (tmp_path / "docker-compose.yml").read_text(encoding="utf-8")

    assert dockerfile.startswith("# " + GENERATOR_MARK)
    assert "Template: Dockerfile.j2" in dockerfile
    assert "Model: OrderService" in dockerfile
    assert compose.startswith("# " + GENERATOR_MARK)
    assert "Template: docker-compose.yml.j2" in compose
    assert "Model: ECommerce" in compose
    assert (tmp_path / "services/payment-service/Dockerfile").exists()
