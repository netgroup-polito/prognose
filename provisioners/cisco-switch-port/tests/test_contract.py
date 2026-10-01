import json
from pathlib import Path

from provisioner.payload import Delivery

CONTRACT = Path(__file__).resolve().parents[3] / "contracts" / "provisioner-payload.schema.json"


def test_the_model_accepts_exactly_what_the_contract_describes():
    contract = json.loads(CONTRACT.read_text())
    model = Delivery.model_json_schema(by_alias=True)

    assert set(model["properties"]) == set(contract["properties"])
    assert set(model["required"]) == set(contract["required"])
