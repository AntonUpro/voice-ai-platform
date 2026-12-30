import os
import io
import numpy as np
import torch
from faster_whisper import WhisperModel

# --- silero-vad ---
vad_model, vad_utils = torch.hub.load(
    repo_or_dir="snakers4/silero-vad:master",
    model="silero_vad",
    force_reload=False,
    onnx=False,
    trust_repo=True,
)
(get_speech_timestamps, _, read_audio, _, _) = vad_utils

# --- faster-whisper (русский) ---
# small — разумный баланс скорости и качества для CPU.
# Если есть GPU — поставьте device="cuda", compute_type="float16".
whisper_model = WhisperModel(
    "small",
    device="cpu",
    compute_type="int8",
    num_workers=int(os.getenv("WHISPER_WORKERS", "1")),
    cpu_threads=int(os.getenv("WHISPER_THREADS", "0")),
    download_root="/root/.cache/huggingface/whisper",
)

SAMPLE_RATE = 16000


def _pcm16_to_float32(pcm_bytes: bytes) -> np.ndarray:
    """Преобразует сырые PCM16 (mono, 16kHz) в float32 [-1, 1]."""
    if len(pcm_bytes) % 2 != 0:
        pcm_bytes = pcm_bytes[:-1]
    arr = np.frombuffer(pcm_bytes, dtype=np.int16).astype(np.float32)
    return arr / 32768.0


def _float32_to_tensor(audio: np.ndarray) -> torch.Tensor:
    return torch.from_numpy(audio)


def has_speech(pcm_bytes: bytes) -> bool:
    """Быстрая проверка через silero-vad: есть ли речь в чанке."""
    audio = _pcm16_to_float32(pcm_bytes)
    if len(audio) < SAMPLE_RATE // 10:  # меньше 100 мс — пропускаем
        return False
    tensor = _float32_to_tensor(audio)
    timestamps = get_speech_timestamps(
        tensor,
        vad_model,
        sampling_rate=SAMPLE_RATE,
        threshold=0.5,
        min_speech_duration_ms=250,
    )
    return len(timestamps) > 0


def transcribe_pcm(pcm_bytes: bytes) -> str:
    """Распознаёт PCM16 16kHz mono в текст (русский)."""
    audio = _pcm16_to_float32(pcm_bytes)
    if len(audio) < SAMPLE_RATE // 2:
        return ""
    segments, _info = whisper_model.transcribe(
        audio,
        language="ru",
        task="transcribe",
        beam_size=1,
        vad_filter=True,
    )
    return " ".join(seg.text.strip() for seg in segments).strip()