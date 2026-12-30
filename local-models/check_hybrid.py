"""Check two free-form answers against the local model via the text simulator."""

import json
from pathlib import Path

from check import gateway, post


def main():
    example = Path(__file__).resolve().parents[1] / "services/voice-gateway/example.json"
    request = json.loads(example.read_text(encoding="utf-8"))
    request["scenario"]["mode"] = "hybrid"
    request["answers"] = ["Всё верно, подтверждаю заказ.", "Завтра мне неудобно, давайте в другой день."]
    result = json.loads(post(gateway + "/simulate", request))
    print("Hybrid:", result)
    if (result.get("model_failed") or result.get("node") != "reschedule"
            or result.get("intent") != "no" or result.get("outcome") != "finish"
            or len(result["replies"]) != 3):
        raise ValueError("Expected order acceptance followed by a delivery date refusal")


if __name__ == "__main__":
    main()
