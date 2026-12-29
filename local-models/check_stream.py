"""Run inside the speech container with the local models loaded."""
import asyncio
import json
from urllib.request import Request, urlopen

import websockets


async def main():
    data = json.dumps({
        "text": "Добрый день, я хочу подтвердить заказ и уточнить время доставки на завтра.",
        "format": "raw",
    }).encode()
    with urlopen(Request("http://127.0.0.1:8000/tts", data,
                         {"Content-Type": "application/json"}), timeout=60) as response:
        raw = response.read()
    pcm = b"".join(raw[i:i + 2] for i in range(0, len(raw), 6))
    if len(pcm) <= 48000:
        raise ValueError("Synthetic phrase too short")

    async with websockets.connect("ws://127.0.0.1:8000/ws/stt") as ws:
        async def event():
            message = json.loads(await asyncio.wait_for(ws.recv(), 15))
            print(message, flush=True)
            if not message["text"].strip():
                raise ValueError("Empty transcript")
            return message["type"]

        await ws.send(pcm[:48000])
        if await event() != "partial":
            raise ValueError("Expected partial before remaining audio")
        for i in range(48000, len(pcm), 3200):
            await ws.send(pcm[i:i + 3200])
        await ws.send(json.dumps({"type": "end"}))
        kind = await event()
        while kind == "partial":
            kind = await event()
        if kind != "final":
            raise ValueError("Expected final")


if __name__ == "__main__":
    asyncio.run(main())
