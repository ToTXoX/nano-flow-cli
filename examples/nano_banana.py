# python -m pip install google-genai
import os
import sys
from pathlib import Path
from time import time_ns

from google import genai

google = os.getenv("IMAGE_PROVIDER") == "google"
options = {"timeout": 250000, "retry_options": {"attempts": 1}}
if not google:
    options["base_url"] = "http://127.0.0.1:8765"

with genai.Client(
    api_key=os.environ["GEMINI_API_KEY" if google else "FLOW_API_KEY"],
    http_options=options,
) as client:
    result = client.models.generate_content(
        model="gemini-3.1-flash-image",
        contents=sys.argv[1] if len(sys.argv) > 1 else "一只纸船漂在湖面上",
        config={"response_modalities": ["IMAGE"]},
    )
    image = next((part.inline_data for part in result.parts or [] if part.inline_data), None)
    if not image or not image.data:
        raise RuntimeError("No image returned")
    suffix = {"image/png": ".png", "image/jpeg": ".jpg", "image/webp": ".webp"}[image.mime_type]
    file = Path(f"boat-{time_ns()}{suffix}")
    with file.open("xb") as out:
        out.write(image.data)
    print(file)
