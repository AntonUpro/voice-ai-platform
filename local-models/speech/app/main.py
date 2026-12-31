import io
import wave
from typing import Literal

from fastapi import FastAPI, UploadFile, File, WebSocket, WebSocketDisconnect
from fastapi.responses import Response, JSONResponse
from pydantic import BaseModel, Field

from .stt import transcribe_pcm
from .stream import ProtocolError, recognize
from .tts import preview, synthesize, SAMPLE_RATE as TTS_SR

app = FastAPI(title="Speech Service (RU)")


# ---------- HTTP ----------

class TTSRequest(BaseModel):
    text: str
    format: str = "wav"  # "wav" или "raw" (PCM16 48kHz)


class PreviewRequest(BaseModel):
    model: Literal["silero-v5-6-ru"]
    voice: Literal["aidar", "eugene"]
    text: str = Field(min_length=1, max_length=200)
    speedPercent: int = Field(default=100, ge=75, le=125)
    pitchSemitones: int = Field(default=0, ge=-4, le=4)


@app.post("/voice-preview")
def voice_preview(req: PreviewRequest):
    pcm = preview(req.text, req.voice, req.speedPercent, req.pitchSemitones)
    return Response(content=_pcm16_to_wav(pcm, 24000), media_type="audio/wav")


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


@app.websocket("/ws/stt")
async def ws_stt(ws: WebSocket):
    await ws.accept()
    try:
        if await recognize(ws.receive, ws.send_json, transcribe_pcm):
            await ws.close()
    except ProtocolError:
        await ws.close(code=1002)
    except WebSocketDisconnect:
        return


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