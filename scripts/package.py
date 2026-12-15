"""Build the three standalone Nano Flow bundles from a fixed file list."""
import base64
import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import re
import subprocess
import tarfile
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
CLI = ROOT / "cli"
TARGETS = (("windows", "amd64"), ("darwin", "arm64"), ("darwin", "amd64"))
WINDOWS = r"""@echo off
chcp 65001 >nul
"%~dp0flow.exe" setup
if errorlevel 1 (
  pause
  exit /b 1
)
start "" explorer.exe "%LOCALAPPDATA%\NanoFlow\extension"
pause
"""
MAC = """#!/bin/sh
cd "$(dirname "$0")" || exit 1
./flow setup || exit 1
open "$HOME/Library/Application Support/NanoFlow/extension"
"""


def digest(data):
    return hashlib.sha256(data).hexdigest()


def archive(path, files):
    if path.suffix == ".zip":
        with zipfile.ZipFile(path, "w") as z:
            for name, data in files.items():
                info = zipfile.ZipInfo(name)
                info.create_system = 3
                info.external_attr = 0o100644 << 16
                z.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED)
    else:
        with path.open("wb") as f, gzip.GzipFile(filename="", fileobj=f, mode="wb", mtime=0) as gz:
            with tarfile.open(fileobj=gz, mode="w|") as tar:
                for name, data in files.items():
                    info = tarfile.TarInfo(name)
                    info.size = len(data)
                    info.mode = 0o755 if name in ("flow", "Setup.command", "Uninstall.command") else 0o644
                    tar.addfile(info, io.BytesIO(data))


def main():
    assets = {name: (ROOT / name).read_bytes() for name in (CLI / "assets.txt").read_text().split()}
    manifest = json.loads(assets["extension/manifest.json"])
    version = manifest["version"]
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", version):
        raise ValueError("Invalid version")
    if f'const version = "{version}"' not in (CLI / "agent.go").read_text(encoding="utf8"):
        raise ValueError("CLI and extension versions differ")
    key = base64.b64decode(manifest["key"], validate=True)
    extension_id = "".join(chr(97 + int(n, 16)) for n in digest(key)[:32])
    if f"chrome-extension://{extension_id}/" not in (CLI / "host.go").read_text(encoding="utf8"):
        raise ValueError("Native host and extension IDs differ")
    pin = digest("".join(f"{digest(data)}  {name}\n" for name, data in assets.items()).encode())
    docs = {name: (ROOT / name).read_bytes() for name in (
        "README.md", "examples/nano_banana.py", "examples/nano-banana.mjs")}
    out = ROOT / "dist" / f"v{version}"
    out.mkdir(parents=True, exist_ok=True)
    items = []
    with tempfile.TemporaryDirectory() as temp:
        for system, arch in TARGETS:
            win = system == "windows"
            exe = "flow.exe" if win else "flow"
            entry = "Setup.cmd" if win else "Setup.command"
            uninstaller = "Uninstall.cmd" if win else "Uninstall.command"
            uninstall_script = (CLI / uninstaller).read_text(encoding="utf8")
            if win:
                uninstall_script = uninstall_script.replace("\n", "\r\n")
            program = Path(temp) / exe
            subprocess.run(
                ["go", "build", "-buildvcs=false", "-trimpath", "-ldflags",
                 f"-s -w -X main.assetHash={pin}", "-o", program, "."],
                cwd=CLI, check=True, env=dict(os.environ, GOOS=system, GOARCH=arch, CGO_ENABLED="0"))
            launcher = WINDOWS.replace("\n", "\r\n") if win else MAC
            suffix = "windows-amd64.zip" if win else f"macos-{arch}.tar.gz"
            filename = f"nano-flow-{version}-{suffix}"
            file = out / filename
            archive(file, {exe: program.read_bytes(), entry: launcher.encode(),
                           uninstaller: uninstall_script.encode(), **assets, **docs})
            items.append(dict(os=system, arch=arch, file=filename, sha256=digest(file.read_bytes()),
                              executable=exe, launcher=entry, setupArgs=["setup", "--json"],
                              uninstaller=uninstaller, uninstallArgs=["uninstall", "--json"]))
            if win:
                (ROOT / "flow.exe").write_bytes(program.read_bytes())
            print(filename, flush=True)
    archive(ROOT / "flow-browser.zip", {
        name.removeprefix("extension/"): val for name, val in assets.items() if name.startswith("extension/")})
    release = dict(schemaVersion=1, version=version, artifacts=items)
    (out / "release.json").write_bytes((json.dumps(release, indent=2) + "\n").encode())
    (out / "SHA256SUMS").write_bytes("".join(f"{i['sha256']}  {i['file']}\n" for i in items).encode())


if __name__ == "__main__":
    main()
