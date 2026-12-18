---
name: nano-flow
description: Install, diagnose or use Nano Flow (flow CLI) to generate images in an authorized local Google Flow project through Chrome or Edge. Use for Google Flow browser automation, Nano Flow setup and local Nano Banana API integration. Keep the official Google API separate.
---

# Nano Flow

Run commands on the browser user's computer. Use argument arrays and a working directory chosen for the task. Never interpolate a prompt into a shell command. The CLI uses a local WebSocket bridge. MCP and the optional HTTP API are not required.

## Discover and connect

For help or command discovery, use only `flow --help`, `flow --version` and `flow capabilities --json`. Never probe an unknown build with `generate`. Older builds can submit `--help` as a prompt. For a help-only request, stop after these offline checks.

1. Prefer the confirmed executablePath from setup or the managed path below. Check `flow --version` and `flow capabilities --json` for Nano Flow. If an unrelated tool owns the name, leave it alone and use the absolute path.
   - Windows x64 uses `%LOCALAPPDATA%\NanoFlow\bin\flow.exe`.
   - macOS uses `~/Library/Application Support/NanoFlow/bin/flow`.
2. For an authorized first install, use the user's complete trusted package or [GitHub Releases](https://github.com/ToTXoX/nano-flow-cli/releases/latest). Read release.json, match os and arch (windows/amd64, darwin/arm64 or darwin/amd64), verify the archive SHA-256 against its entry before extracting to a new directory. Stop on a missing release, mismatch or unsupported platform. Run the extracted executable with `setup --json`. Keep executablePath even when PATH has not refreshed. Do not change other agents' configurations.
3. Run `doctor --json` before generation. Exit 0 means the check ran. On MODE_SWITCH_REQUIRED with a generation request, run `prepare --json` once and repeat the check. This switches to direct image mode without submitting. Require success and ready before generating. For setup-only requests report the project, settings, count and any remaining action. Never generate a test picture as part of setup.
4. Require Nano Flow 0.8.2+ with browser.requiresExtension in capabilities. Have the user load the **installed** extensionPath from setup in Chrome or Edge through the extensions page. Do not load the source or extracted package directory. Only the installed copy has its local pairing key. Never copy or print extension/pair.json. Refresh Flow once after installing or upgrading the extension. No browser remote debugging setting is needed.
5. For FLOW_NOT_CONNECTED or BIND_REQUIRED, open a single authorized project in the signed-in browser and use `flow start`. Use `--browser edge` or `--browser chrome` for CHOOSE_BROWSER. Local applications under the same OS account can submit requests while connected. Recheck doctor. For EXTENSION_OFFLINE verify the extension and client versions.
6. For RECONNECTING, PAGE_NOT_READY or BUSY wait and check again. For PROJECT_DETAIL return to the project home. For PROJECT_CHANGED or MULTIPLE_PROJECTS confirm the intended project. Preserve drafts. Use `flow stop` to clear the binding before an upgrade or changing projects. It leaves the browser open. Never replay an interrupted generation.

## Local control panel

For the dashboard, launch `flow web` or use consolePath from setup. When `api.sharedConsole` is true, the dashboard and API share one per-user service at `http://127.0.0.1:8765/` by default. Discover the active address with `flow api info --json`. Reopening the console preserves the current key and API pause state. `flow api` resumes a paused API. Keep the first process running. Exiting the service stops both interfaces. Older builds may use a separate dashboard on port 8766. Never include secrets in a URL.

## Generate once

- Require an explicit generation request. The prompt and images go to Google Flow and may consume credits. Check the project and settings against the request. Use the webpage's model and count. With 0.7.2 or later, pass the requested aspect ratio as `--ratio 9:16` and repeat `--reference path` for each image authorized for upload to Google Flow. Up to four PNG, JPEG or WebP files totaling 12 MiB are supported. Omit the ratio to keep the current page setting. Require x1 unless more were requested. Check model and count before submission. Do not silently accept a larger batch.
- If `generate.flags` includes `--prompt`, run `[executablePath, "generate", "--prompt=" + prompt]` once. On older builds use `[executablePath, "generate", prompt]` only for an ordinary nonempty prompt. Stop if the text resembles an option or a help query.
- With 0.7.3 or later omit `-o` to keep the original JPEG or PNG bytes. Only add `-o` with an unused .png, .jpg or .jpeg path when a specific format is needed. A format change re-encodes at full resolution. Allow at least 230 seconds.
- On success return all local images from paths and report count. On failure report the message and any saved paths. Never automatically repeat a generation. For SUBMISSION_UNKNOWN, a timeout, or a disconnect, check the project before any further action. For SAVE_FAILED recover the existing images from the project.

Read [the API reference](references/api.md) only for applications that need Gemini-compatible HTTP calls. Never switch to a paid cloud API as a fallback.
