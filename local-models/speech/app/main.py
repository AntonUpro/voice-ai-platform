import asyncio
import json
import io
import wave

from fastapi import FastAPI, UploadFile, File, WebSocket, WebSocketDisconnect
from fastapi.responses import Response, JSONResponse
from pydantic import BaseModel

from .stt import transcribe_pcm, has_speech
from .tts import synthesize, SAMPLE_RATE as TTS_SR

app = FastAPI(title="Speech Service (RU)")


# ---------- HTTP ----------

class TTSRequest(BaseModel):
    text: str
    format: str = "wav"  # "wav" или "raw" (PCM16 48kHz)


@app.get("/health")
def health():
    return {"status": "ok"}


@app.post("/stt")
async def stt_endpoint(file: UploadFile = File(...)):
    """
    Принимает WAV-файл (16kHz mono PCM16), возвращает текст.
    """
    data = await file.read()
    pcm = _wav_to_pcm16(data)
    text = transcribe_pcm(pcm)
    return JSONResponse({"text": text})


@app.post("/tts")
def tts_endpoint(req: TTSRequest):
    """
    Принимает текст, возвращает аудио.
    format=wav → WAV-файл; format=raw → сырой PCM16 48kHz mono.
    """
    pcm = synthesize(req.text)
    if req.format == "raw":
        return Response(content=pcm, media_type="application/octet-stream")
    wav_bytes = _pcm16_to_wav(pcm, TTS_SR)
    return Response(content=wav_bytes, media_type="audio/wav")


# ---------- WebSocket стриминговое распознавание ----------
#
# Протокол:
#   Клиент -> сервер: бинарные чанки PCM16 mono 16kHz.
#   Сервер -> клиент: JSON {"type": "partial"|"final", "text": "..."}
#
# Буферизуем аудио; при обнаружении паузы (silero-vad) отправляем
# накопленный буфер в Whisper и возвращаем финальный текст.

WS_CHUNK_SECONDS = 0.5          # размер накапливаемого окна для VAD
WS_SILENCE_PACKETS = 3          # кол-во "тихих" окон подряд = конец фразы
WS_MAX_BUFFER_SECONDS = 15.0    # принудительная обработка при переполнении


@app.websocket("/ws/stt")
async def ws_stt(ws: WebSocket):
    await ws.accept()
    sr = 16000
    bytes_per_window = int(sr * WS_CHUNK_SECONDS) * 2

    buffer = bytearray()
    window = bytearray()
    silent_count = 0
    loop = asyncio.get_event_loop()

    async def flush():
        nonlocal buffer, silent_count
        if not buffer:
            return
        pcm = bytes(buffer)
        buffer.clear()
        silent_count = 0
        text = await loop.run_in_executor(None, transcribe_pcm, pcm)
        if text:
            await ws.send_text(json.dumps({"type": "final", "text": text}, ensure_ascii=False))

    try:
        while True:
            chunk = await ws.receive_bytes()
            window.extend(chunk)

            if len(window) < bytes_per_window:
                continue

            speech = await loop.run_in_executor(None, has_speech, bytes(window))

            if speech:
                buffer.extend(window)
                silent_count = 0
            else:
                if buffer:
                    silent_count += 1
                    buffer.extend(window)
                    if silent_count >= WS_SILENCE_PACKETS:
                        await flush()
            window.clear()

            if len(buffer) > int(sr * WS_MAX_BUFFER_SECONDS) * 2:
                await flush()
    except WebSocketDisconnect:
        await flush()


# ---------- helpers ----------

def _wav_to_pcm16(wav_bytes: bytes) -> bytes:
    """Достаёт PCM16 из WAV (предполагаем 16kHz mono)."""
    with wave.open(io.BytesIO(wav_bytes), "rb") as w:
        if w.getframerate() != 16000 or w.getnchannels() != 1 or w.getsampwidth() != 2:
            raise ValueError("Ожидается WAV 16kHz mono PCM16")
        return w.readframes(w.getnframes())


def _pcm16_to_wav(pcm: bytes, sample_rate: int) -> bytes:
    buf = io.BytesIO()
    with wave.open(buf, "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(sample_rate)
        w.writeframes(pcm)
    return buf.getvalue()