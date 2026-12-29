"""One WebSocket carries one utterance. The gateway owns its boundaries."""
import asyncio
import json

BYTES_PER_SECOND = 16000 * 2
PARTIAL_INTERVAL = BYTES_PER_SECOND * 3 // 2
MAX_AUDIO = BYTES_PER_SECOND * 8


class ProtocolError(Exception):
    pass


async def recognize(receive, send, transcribe):
    audio = bytearray()
    next_partial = PARTIAL_INTERVAL
    while True:
        message = await receive()
        if message["type"] == "websocket.disconnect":
            return False
        chunk = message.get("bytes")
        if chunk is None:
            try:
                command = json.loads(message.get("text", ""))
            except ValueError as exc:
                raise ProtocolError from exc
            if command != {"type": "end"} or not audio:
                raise ProtocolError
            text = await asyncio.to_thread(transcribe, bytes(audio))
            await send({"type": "final", "text": text})
            return True

        if not chunk or len(chunk) % 2 or len(audio) + len(chunk) > MAX_AUDIO:
            raise ProtocolError
        audio.extend(chunk)
        if len(audio) >= next_partial:
            # One inference at a time. Never enqueue work for each incoming frame.
            next_partial = len(audio) + PARTIAL_INTERVAL
            text = await asyncio.to_thread(transcribe, bytes(audio))
            if text.strip():
                await send({"type": "partial", "text": text})
