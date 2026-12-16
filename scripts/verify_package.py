"""Verify the bundle for the current runner without installing it or using a browser."""
import hashlib
import json
from pathlib import Path
import platform
import subprocess
import sys
import tarfile
import tempfile
import zipfile


def verify(directory):
    system = platform.system().lower()
    arch = platform.machine().lower().replace("x86_64", "amd64")
    release = json.loads((directory / "release.json").read_bytes())
    items = release["artifacts"]
    targets = {("windows", "amd64"), ("darwin", "arm64"), ("darwin", "amd64")}
    if len(items) != 3 or {(item["os"], item["arch"]) for item in items} != targets:
        raise ValueError("Expected exactly three platform packages")
    item = next(i for i in items if (i["os"], i["arch"]) == (system, arch))
    version = release["version"]
    win = system == "windows"
    suffix = "windows-amd64.zip" if win else f"macos-{arch}.tar.gz"
    path = directory / f"nano-flow-{version}-{suffix}"
    sha = hashlib.sha256(path.read_bytes()).hexdigest()
    sums = (directory / "SHA256SUMS").read_text().splitlines()
    if item["file"] != path.name or item["sha256"] != sha or f"{sha}  {path.name}" not in sums:
        raise ValueError(f"Package checksum or filename mismatch: {path}")

    exe, launcher = ("flow.exe", "Setup.cmd") if win else ("flow", "Setup.command")
    if (item["executable"], item["launcher"], item["setupArgs"]) != (exe, launcher, ["setup", "--json"]):
        raise ValueError("Invalid setup instructions in release.json")
    uninstaller = "Uninstall.cmd" if win else "Uninstall.command"
    if item["uninstaller"] != uninstaller or item["uninstallArgs"] != ["uninstall", "--json"]:
        raise ValueError("Invalid uninstall instructions in release.json")
    console = "Console.cmd" if win else "Console.command"
    if item.get("console") != console:
        raise ValueError("Missing web console launcher")
    assets = Path(__file__).resolve().parents[1] / "cli" / "assets.txt"
    if "extension/pair.json" in assets.read_text().split() or "extension/manifest.json" not in assets.read_text().split():
        raise ValueError("Invalid extension assets")
    expected = set(assets.read_text().split()) | {
        exe, launcher, uninstaller, console, "README.md", "examples/nano_banana.py", "examples/nano-banana.mjs"}
    if win:
        with zipfile.ZipFile(path) as z:
            if sorted(z.namelist()) != sorted(expected) or z.testzip():
                raise ValueError("Invalid ZIP contents")
            data = z.read(exe)
    else:
        with tarfile.open(path) as tar:
            if sorted(tar.getnames()) != sorted(expected) or not all(m.isfile() for m in tar):
                raise ValueError("Invalid tar contents")
            if not all(tar.getmember(n).mode & 0o100 for n in (exe, launcher, uninstaller, console)):
                raise ValueError("Missing executable permission")
            data = tar.extractfile(exe).read()

    with tempfile.TemporaryDirectory() as temp:
        program = Path(temp) / exe
        program.write_bytes(data)
        program.chmod(0o755)
        output = subprocess.check_output([program, "capabilities", "--json"], timeout=20)
        caps = json.loads(output)
        if not {"web", "start", "stop", "uninstall"}.issubset(caps["commands"]) or not caps["browser"]["requiresExtension"] or "login" in caps["commands"] or not caps["browser"]["existingSession"]:
            raise ValueError("Expected extension bridge")
        if not caps["success"] or (caps["os"], caps["arch"], caps["version"]) != (system, arch, version):
            raise ValueError("CLI does not match the release or runner")
    print(f"Verified {path.name}")


if __name__ == "__main__":
    verify(Path(sys.argv[1]))
