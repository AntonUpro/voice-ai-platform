FROM python:3.11-slim

ENV PYTHONUNBUFFERED=1 \
    PIP_NO_CACHE_DIR=1

RUN pip install "huggingface_hub[hf_xet]==0.36.0"

WORKDIR /app
COPY download_model.py .

CMD ["python", "download_model.py"]
