# Local Gemini-compatible text to image

With Nano Flow 0.7.1 or later, run `flow api models --json` for offline local IDs and `flow api info --json` for baseUrl, serverStatus, keySource, modelId, aspectRatio, count and ready. Pass `--port` for a custom port. A null modelId means the current webpage model is unknown. These checks do not authenticate, start the service or generate an image.

Check `doctor --json` and confirm a Nano Banana image model with x1. Only start `flow api` when requested. It starts a foreground service or reuses the existing one. With `api.sharedConsole`, `flow web` starts the same service and opens its dashboard. Default base URL is `http://127.0.0.1:8765`. Use `--port` to choose another port.

- Pass a dedicated local random secret through FLOW_API_KEY to the server and client. Otherwise the foreground process prints a temporary secret. For manual setup, the user can type c and press Enter in the service terminal to copy the key. Only use the startup flag --copy-key if the user requests clipboard access. Never log or echo credentials into the conversation. Set the SDK base URL and local key for this client only. Use a 250 second timeout and disable retries.
- Use x-goog-api-key for REST. Prefix paths with /v1beta or /v1. GET /models is a read-only check.
- POST /models/{model}:generateContent takes contents[0].parts[].text. Read candidates[0].content.parts[0].inlineData.data as Base64 and check inlineData.mimeType.
- POST /interactions accepts model and a text input. Read steps[0].content[0].data as Base64 and check mime_type.
- From 0.7.3, omit output MIME options to keep original JPEG or PNG bytes. Explicit generationConfig.imageConfig.mimeType or response_format.mime_type requests same-resolution conversion if needed. Missing originals cause an error. Recover from the project without regenerating.
- Model names such as gemini-3.1-flash-image are aliases. The page chooses the actual model. The browser client selects generationConfig.imageConfig.aspectRatio or response_format.aspect_ratio in Flow. For references, include inlineData with mimeType and Base64 data alongside a text part, or use type image with mime_type and data alongside a text input block in interactions. Pass only user-authorized files for upload to Flow, up to 4 PNG/JPEG/WebP images totaling 12 MiB. No paths, remote URLs, multi-turn or streaming. Avoid duplicate calls on errors.
- Only on an explicit switch to the official API use the SDK default endpoint and separate Google credentials. Keep Google keys away from the local endpoint.
