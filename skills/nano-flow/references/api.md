# Local Gemini-compatible text to image

Check `doctor --json` and confirm a Nano Banana image model with x1. Only start `flow api` when requested. It runs in the foreground until stopped. Default base URL is `http://127.0.0.1:8765`. Use `--port` to choose another port.

- Pass a dedicated local random secret through FLOW_API_KEY to the server and client. Otherwise the foreground process prints a temporary secret. Never log or echo credentials into the conversation. Set the SDK base URL and local key for this client only. Use a 250 second timeout and disable retries.
- Use x-goog-api-key for REST. Prefix paths with /v1beta or /v1. GET /models is a read-only check.
- POST /models/{model}:generateContent takes contents[0].parts[].text. Read candidates[0].content.parts[0].inlineData.data as Base64 PNG.
- POST /interactions accepts model and a text input. Read steps[0].content[0].data as Base64 PNG.
- Model names such as gemini-3.1-flash-image are aliases. The page chooses the actual model. An aspect ratio only checks the existing setting. No reference images, edits, multi-turn or streaming. Avoid duplicate calls on errors.
- Only on an explicit switch to the official API use the SDK default endpoint and separate Google credentials. Keep Google keys away from the local endpoint.
