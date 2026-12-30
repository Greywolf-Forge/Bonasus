# SPDX-License-Identifier: MIT

import hashlib
import io
import json
import os
from pathlib import Path
import runpy
import stat
import subprocess
import zipfile

BASE = Path(__file__).resolve().parent
ROOT = BASE.parent


def payload(path):
    raw = path.read_bytes()
    marker = raw.rfind(b"PK\x05\x06")
    if marker < 0 or raw[marker + 20:marker + 22] != b"\0\0":
        raise ValueError(f"{path.name} has no compatible runtime")
    return zipfile.ZipFile(io.BytesIO(raw[:marker + 22]))


def archive(path, files):
    with zipfile.ZipFile(path, "x", compression=zipfile.ZIP_DEFLATED) as out:
        for name, value in sorted(files.items()):
            if (not name or "\\" in name or ":" in name or any(k in ("", ".", "..") for k in name.split("/"))
                    or Path(name).name.lower() in ("x5gamecore.dll", "libcvgamecoredll.so", "cvgamecoredll.dll")):
                raise ValueError(f"invalid runtime entry {name}")
            info = zipfile.ZipInfo(name)
            info.create_system = 3
            info.external_attr = 0o100400 << 16
            out.writestr(info, value if isinstance(value, bytes) else value.read_bytes(),
                         compress_type=zipfile.ZIP_DEFLATED, compresslevel=4)


def dependencies(path, target):
    expected = json.loads((BASE / "runtime" / (target + ".json")).read_text())
    files = {}
    with payload(path) as source:
        for entry in source.infolist():
            name = entry.filename
            if name not in expected:
                continue
            if (name in files or entry.file_size != expected[name]["bytes"] or
                    not stat.S_ISREG(entry.external_attr >> 16)):
                raise ValueError(f"invalid component {name}")
            data = source.read(entry)
            if hashlib.sha256(data).hexdigest() != expected[name]["sha256"]:
                raise ValueError(f"component checksum mismatch for {name}")
            files[name] = data
    missing = expected.keys() - files.keys()
    if missing:
        raise ValueError("missing runtime components " + ", ".join(sorted(missing)[:4]))
    return files


def package(a, modules):
    if not a.runtime:
        raise ValueError("provide a matching runtime with --runtime")
    windows = a.target == "windows"
    app = "Bonasus.exe" if windows else "Bonasus"
    package = "bonasusx5-start" if windows else "bonasus"
    version = (ROOT / "VERSION").read_text().strip()
    files = dependencies(a.runtime, a.target)
    host = "Bonasus.exe" if windows else "bonasus"
    engine = {host: a.work / "runtime" / host,
              "defaults/gamecore-mods.json": BASE / "abi" / a.target / "gamecore-mods.json"}
    for profile in modules["profiles_for"](a.target):
        name = "adapters/" + modules["adapter_name"](profile, a.target)
        engine[name] = a.work / "runtime" / name
    docs = {
        "Bonasus-LICENSE.txt": ROOT / "LICENSE",
        "THIRD-PARTY.txt": ROOT / "THIRD-PARTY.txt",
        "Greywolf-Forge-Intro-LICENSE.txt": ROOT / "media/greywolf-forge/LICENSE.txt",
        "etcpak-LICENSE.txt": ROOT / "internal/codec/bc1/upstream/LICENSE.txt",
        "etcpak-AUTHORS.txt": ROOT / "internal/codec/bc1/upstream/AUTHORS.txt",
        "Python-2.4.1-LICENSE.txt": ROOT / "internal/script/stdlib/LICENSE.Python-2.4.1",
    }
    for f in (ROOT / "licenses").glob("*"):
        if f.is_file():
            docs[f.name] = f
    for lang in ("EN", "PL"):
        f = ROOT / "docs" / ("README-" + lang + ".txt")
        docs[f.name] = f
    engine.update({"notices/Bonasus/" + name: p for name, p in docs.items()})
    if files.keys() & engine.keys():
        raise ValueError("a runtime dependency conflicts with an application file")
    pack = a.work / "runtime.zip"
    archive(pack, {**files, **engine})
    if windows:
        resources = runpy.run_path(str(ROOT / "tools/windows/resources.py"))
        resources["check_version"](engine[host], version)
        player = resources["launcher"](a.work, version, a.cross, pack, jobs=a.jobs)
    else:
        overlay = a.work / "launcher.json"
        overlay.write_text(json.dumps({"Replace": {str(ROOT / "cmd" / package / "runtime.zip"): str(pack)}}))
        player = a.work / app
        flags = "-s -w -X main.version=" + version
        env = dict(os.environ, GOOS=a.target, GOARCH="amd64", CGO_ENABLED="0", GOWORK="off", GOTELEMETRY="off")
        subprocess.run(["go", "build", "-p", str(a.jobs), "-tags=x5bundle", "-buildvcs=false", "-trimpath",
                        "-overlay", overlay, "-ldflags", flags, "-o", player, "./cmd/" + package], env=env, check=True)
    with payload(player) as embedded:
        if embedded.namelist() != sorted([*files, *engine]) or embedded.testzip():
            raise ValueError("incorrect embedded runtime")
    print(player, modules["digest"](player), flush=True)
