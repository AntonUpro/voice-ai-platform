"""Run inside the speech image with the samples directory mounted at /samples."""
import wave
from pathlib import Path

from app.tts import SAMPLE_RATE, tts_model

directory = Path("/samples/silero-v5-6-ru")
directory.mkdir(exist_ok=True)
for voice in ("eugene", "aidar"):
    audio = tts_model.apply_tts(
        text="Здравствуйте! Я звоню, чтобы подтвердить ваш заказ. Вам удобно говорить?",
        speaker=voice,
        sample_rate=SAMPLE_RATE,
    )
    with wave.open(str(directory / f"{voice}.wav"), "wb") as sample:
        sample.setparams((1, 2, SAMPLE_RATE, 0, "NONE", ""))
        sample.writeframes((audio.clamp(-1, 1) * 32767).short().numpy().tobytes())
