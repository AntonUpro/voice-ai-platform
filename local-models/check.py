"""Exercise the local speech → gateway → speech path with a synthetic caller."""

import io
import json
import os
import struct
import subprocess
import wave
from pathlib import Path
from urllib.request import Request, urlopen

speech = "http://127.0.0.1:18089"
gateway = "http://127.0.0.1:" + os.getenv("VOICE_PORT", "18090")


def post(url, payload):
    req = Request(url, json.dumps(payload).encode(), {"Content-Type": "application/json"})
    with urlopen(req, timeout=60) as response:
        return response.read()


def as_whisper_input(audio):
    # The test fixture uses Silero's mono 48 kHz output. Average each
    # group of three samples for the 16 kHz Whisper upload.
    result = io.BytesIO()
    with wave.open(io.BytesIO(audio)) as src, wave.open(result, "wb") as dst:
        if src.getparams()[:3] != (1, 2, 48000):
            raise ValueError("Expected 48 kHz mono PCM16")
        samples = src.readframes(src.getnframes() // 3 * 3)
        dst.setparams((1, 2, 16000, 0, "NONE", "NONE"))
        dst.writeframes(b"".join(
            struct.pack("<h", (a + b + c) // 3)
            for a, b, c in struct.iter_unpack("<hhh", samples)
        ))
    return result.getvalue()


def main():
    caller = post(speech + "/tts", {"text": "Да, конечно, я подтверждаю заказ."})
    response = subprocess.run(
        ["curl", "-fsS", "--max-time", "60", "-F", "file=@-;filename=caller.wav",
         speech + "/stt"],
        input=as_whisper_input(caller), stdout=subprocess.PIPE, check=True,
    )
    text = json.loads(response.stdout)["text"]
    print("Whisper:", text, flush=True)
    if not text or text.lower().strip(" .!?") in ("да", "нет"):
        raise ValueError("Expected a complete phrase for the model")
    result = json.loads(post(gateway + "/simulate", {"answers": [text]}))
    print("Gateway:", result)
    if result.get("intent") != "yes" or result.get("model_failed"):
        raise ValueError("Expected an affirmative model response")
    audio = post(speech + "/tts", {"text": result["replies"][-1]})
    with wave.open(io.BytesIO(audio)) as wav:
        if not wav.getnframes():
            raise ValueError("Empty audio")
    path = Path(__file__).parent / ".cache" / "reply.wav"
    path.write_bytes(audio)
    print(path)


if __name__ == "__main__":
    main()
