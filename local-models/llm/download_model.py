import hashlib
from pathlib import Path

from huggingface_hub import hf_hub_download

filename = "v4.7/RusMind-Vspyshka-4.7-Q4_K_M.gguf"
target = Path("/models") / filename
if not target.exists():
    hf_hub_download(
        repo_id="DICPlay/RusMind-Vspyshka",
        revision="e62d9ec361536bc308195ec8d8e9d1530bbfba53",
        filename=filename,
        local_dir="/models",
    )

with target.open("rb") as model:
    digest = hashlib.file_digest(model, "sha256").hexdigest()
if digest != "90c67a5a5e35d1c292bfb982680c9440abfe5b25f823c53fcd1a501173ed15e0":
    raise ValueError(f"Unexpected checksum for {target}. Check or move the file before retrying.")
print(f"Model is ready: {target}")
