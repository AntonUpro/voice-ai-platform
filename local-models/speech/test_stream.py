import json
import unittest
from unittest.mock import patch

from app.stream import MAX_AUDIO, ProtocolError, recognize


class StreamTest(unittest.IsolatedAsyncioTestCase):
    def setUp(self):
        # The test recognizer is a pure lookup. Run it on the event loop.
        self.enterContext(patch("app.stream.asyncio.to_thread",
                                side_effect=lambda fn, audio: fn(audio)))

    async def test_partial_before_rest(self):
        prefix = b"\x01\x00" * 24000
        tail = b"\x02\x00" * 3200
        events = []

        async def receive():
            if not events:
                return {"type": "websocket.receive", "bytes": prefix}
            self.assertEqual(events, [{"type": "partial", "text": "да"}])
            if not messages:
                self.fail("read past end")
            return messages.pop(0)

        messages = [
            {"type": "websocket.receive", "bytes": tail},
            {"type": "websocket.receive", "text": json.dumps({"type": "end"})},
        ]

        async def send(event):
            events.append(event)

        await recognize(receive, send, {prefix: "да", prefix + tail: "нет"}.__getitem__)
        self.assertEqual(events[-1], {"type": "final", "text": "нет"})
        self.assertEqual(len(events), 2)

    async def test_invalid_audio_or_command(self):
        for message in ({"bytes": b""}, {"bytes": b"x"},
                        {"bytes": bytes(MAX_AUDIO + 2)}, {"text": "{"},
                        {"text": '{"type":"end"}'}, {"text": '{"type":"other"}'}):
            async def receive():
                return {"type": "websocket.receive", **message}

            with self.subTest(message=list(message)), self.assertRaises(ProtocolError):
                await recognize(receive, self.fail, self.fail)

    async def test_disconnect_does_not_finalize(self):
        messages = iter([
            {"type": "websocket.receive", "bytes": bytes(48000)},
            {"type": "websocket.disconnect"},
        ])

        async def receive():
            return next(messages)

        completed = await recognize(receive, self.fail, lambda audio: "")
        self.assertFalse(completed)
