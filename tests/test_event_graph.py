import warnings
from pathlib import Path

import pytest
from textx import TextXSemanticError, metamodel_from_file

from dsl import EventMeshWarning, validate


ROOT = Path(__file__).resolve().parents[1]


@pytest.fixture(scope="module")
def metamodel():
    return metamodel_from_file(ROOT / "dsl" / "eventmesh.tx")


def test_subscribed_event_without_publisher_blocks_validation(metamodel, tmp_path) -> None:
    source = tmp_path / "dead.em"
    source.write_text('''system Demo {
  broker { host "rabbitmq" port 5672 }
  event OrderCreated {}
  service PaymentService { port 8082 subscribes OrderCreated }
}
''')

    with pytest.raises(TextXSemanticError) as raised:
        validate(metamodel.model_from_file(source))

    error = raised.value
    assert "Dead event 'OrderCreated': subscribed by PaymentService but never published" in str(error)
    assert error.filename == str(source)
    assert error.line == 3


def test_published_event_without_subscriber_warns_and_does_not_block(
    metamodel, tmp_path
) -> None:
    source = tmp_path / "unconsumed.em"
    source.write_text('''system Demo {
  broker { host "rabbitmq" port 5672 }
  event OrderCreated {}
  service OrderService { port 8081 publishes OrderCreated }
}
''')

    with pytest.warns(EventMeshWarning) as captured:
        result = validate(metamodel.model_from_file(source))

    assert result is None
    assert len(captured) == 1
    assert str(captured[0].message) == (
        "Event 'OrderCreated' is published by OrderService but has no subscribers"
    )
    assert captured[0].filename == str(source)
    assert captured[0].lineno == 3


def test_dead_event_error_takes_precedence_over_unconsumed_warning(metamodel) -> None:
    model = metamodel.model_from_str('''system Demo {
  broker { host "rabbitmq" port 5672 }
  event Published {}
  event Dead {}
  service Writer { port 8081 publishes Published }
  service Reader { port 8082 subscribes Dead }
}
''')

    with warnings.catch_warnings(record=True) as captured:
        warnings.simplefilter("always")
        with pytest.raises(TextXSemanticError, match="Dead event 'Dead'"):
            validate(model)

    assert captured == []


def test_connected_and_unused_events_have_no_graph_diagnostic(metamodel) -> None:
    model = metamodel.model_from_str('''system Demo {
  broker { host "rabbitmq" port 5672 }
  event Connected {}
  event Unused {}
  service Writer { port 8081 publishes Connected }
  service Reader { port 8082 subscribes Connected }
}
''')

    with warnings.catch_warnings(record=True) as captured:
        warnings.simplefilter("always")
        validate(model)

    assert captured == []
