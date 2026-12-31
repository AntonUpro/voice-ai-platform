import subprocess
import torch

# Русская модель Silero TTS
tts_model, _ = torch.hub.load(
    repo_or_dir="snakers4/silero-models:master",
    model="silero_tts",
    language="ru",
    speaker="v5_6_ru",
    trust_repo=True,
)
tts_model.to("cpu")

SAMPLE_RATE = 48000  # частота по умолчанию для v3_1_ru
SPEAKER_EUGEN = "eugene"


def synthesize(text: str, voice: str = SPEAKER_EUGEN) -> bytes:
    """Возвращает PCM16 mono 48kHz."""
    audio = tts_model.apply_tts(
        text=text,
        speaker=voice,
        sample_rate=SAMPLE_RATE,
    )
    # audio — torch.Tensor float32 в [-1, 1]
    pcm = (audio.clamp(-1.0, 1.0) * 32767.0).to(torch.int16).numpy().tobytes()
    return pcm


def preview(text: str, voice: str, speed: int, pitch: int) -> bytes:
    pcm = synthesize(text, voice)
    # Shift pitch by resampling, then compensate duration without changing pitch.
    ratio = 2 ** (pitch / 12)
    filters = f"asetrate={round(SAMPLE_RATE * ratio)},aresample=24000,atempo={speed / 100 / ratio}"
    return subprocess.run(
        ["ffmpeg", "-loglevel", "error", "-f", "s16le", "-ar", str(SAMPLE_RATE),
         "-ac", "1", "-i", "pipe:0", "-af", filters, "-f", "s16le", "pipe:1"],
        input=pcm, capture_output=True, check=True, timeout=10,
    ).stdout
