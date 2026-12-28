from pathlib import Path

import pytest
from textx import TextXSemanticError

from generator.cli import main
from generator.pipeline import generate_project


ROOT = Path(__file__).resolve().parents[1]
MODEL = ROOT / "examples" / "ecommerce.em"
MESH_SRC = ROOT / "runtime" / "pkg" / "mesh"


def test_generate_project_uses_dsl_model_and_copies_mesh(tmp_path: Path) -> None:
    generate_project(MODEL, tmp_path)

    assert (tmp_path / "go.mod").read_text(encoding="utf-8").startswith(
        "module github.com/eventmesh/ecommerce\n"
    )
    assert "github.com/rabbitmq/amqp091-go" in (tmp_path / "go.mod").read_text(
        encoding="utf-8"
    )
    assert (tmp_path / "go.sum").is_file()
    assert (tmp_path / "docker-compose.yml").is_file()
    assert (tmp_path / "services/order-service/gen/app/app.go").is_file()
    assert (tmp_path / "pkg/mesh/broker.go").read_text(encoding="utf-8") == (
        MESH_SRC / "broker.go"
    ).read_text(encoding="utf-8")
    assert not (tmp_path / "pkg/mesh/broker_test.go").exists()


def test_cli_generate_writes_output(tmp_path: Path, capsys: pytest.CaptureFixture[str]) -> None:
    exit_code = main(["generate", str(MODEL), "-o", str(tmp_path)])

    captured = capsys.readouterr()
    assert exit_code == 0
    assert "Generated" in captured.out
    assert (tmp_path / "pkg/mesh/config.go").is_file()
    assert (tmp_path / "services/payment-service/main.go").is_file()


def test_cli_generate_fails_for_missing_model(tmp_path: Path, capsys: pytest.CaptureFixture[str]) -> None:
    missing = tmp_path / "missing.em"
    exit_code = main(["generate", str(missing), "-o", str(tmp_path / "out")])

    captured = capsys.readouterr()
    assert exit_code == 1
    assert "model file not found" in captured.err


def test_cli_generate_fails_for_invalid_model(
    tmp_path: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    source = tmp_path / "dead.em"
    source.write_text(
        """system Demo {
  broker { host "rabbitmq" port 5672 }
  event Dead {}
  service Reader { port 8081 subscribes Dead }
}
""",
        encoding="utf-8",
    )

    exit_code = main(["generate", str(source), "-o", str(tmp_path / "out")])

    captured = capsys.readouterr()
    assert exit_code == 1
    assert "Dead event" in captured.err


def test_generate_project_propagates_validation_error(tmp_path: Path) -> None:
    source = tmp_path / "dead.em"
    source.write_text(
        """system Demo {
  broker { host "rabbitmq" port 5672 }
  event Dead {}
  service Reader { port 8081 subscribes Dead }
}
""",
        encoding="utf-8",
    )

    with pytest.raises(TextXSemanticError, match="Dead event"):
        generate_project(source, tmp_path / "out")
