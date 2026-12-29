import io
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
SPEAKER = "aidar"
SPEAKER_EUGEN = "eugene"


def synthesize(text: str) -> bytes:
    """Возвращает PCM16 mono 48kHz."""
    audio = tts_model.apply_tts(
        text=text,
        speaker=SPEAKER_EUGEN,
        sample_rate=SAMPLE_RATE,
    )
    # audio — torch.Tensor float32 в [-1, 1]
    pcm = (audio.clamp(-1.0, 1.0) * 32767.0).to(torch.int16).numpy().tobytes()
    return pcm