# SPDX-License-Identifier: MIT

import hashlib
import json
import os
from pathlib import Path
import re
import shlex
import subprocess
import time

BASE = Path(__file__).resolve().parent
ROOT = BASE.parent
WINDOWS_GODOT = "f43cbde199b01380c39a7875d664a2f66c2c830f4f1ae68f4833a35173c27002"


def windows_sources(work, files):
    packages = ("internal/session", "internal/app", "internal/window", "internal/script",
                "internal/codec/bc1", "cmd/bonasusx5")
    for package in packages:
        for path in sorted((ROOT / package).rglob("*")):
            if path.suffix not in (".go", ".c", ".cc", ".cpp") or "_linux" in path.stem:
                continue
            if path.name == "graphics_crt.c" or path == ROOT / "internal/window/native.go" or str(path) in files:
                continue
            raw = path.read_bytes()
            line = next((v for v in raw[:2048].splitlines(keepends=True) if v.startswith(b"//go:build ")), b"")
            if b"linux" not in line or b"windows" in line:
                continue
            target = work / "overlay" / path.relative_to(ROOT)
            target.parent.mkdir(parents=True, exist_ok=True)
            constraint = line.replace(b"linux", b"windows")
            if path.suffix == ".go":
                target.write_bytes(raw.replace(line, constraint, 1))
            else:
                target.write_bytes(constraint + b'\n#include "' + bytes(path) + b'"\n')
            files[str(path)] = str(target)


def host_overlay(a, modules):
    files = {str(path): "" for path, _ in modules["sources"]()}
    files[str(ROOT / "internal/gamecore/mod_profiles.go")] = str(BASE / "abi" / a.target / "mod_profiles.go.in")
    if a.target == "windows":
        windows_sources(a.work, files)
    path = a.work / "overlay.json"
    path.write_text(json.dumps({"Replace": files}, sort_keys=True))
    return path


def dependencies(a):
    key = hashlib.sha256((a.work / "x5_modules.inc").read_bytes())
    for directory in ("internal", "native"):
        for p in sorted((ROOT / directory).rglob("*")):
            if p.suffix in (".cc", ".cpp", ".hpp", ".c", ".h", ".inc"):
                key.update(bytes(p.relative_to(ROOT)))
                key.update(p.read_bytes())
    return "-DX5_MODULES_" + key.hexdigest() + "=1"


def resource(a):
    rc = a.work / "player.rc"
    res = a.work / "player.syso"
    rc.write_text('1 24 "tools/windows/player.manifest"\n')
    subprocess.run([a.cross + "windres", "-I", ROOT, "--input-format=rc", "--output-format=coff", rc, res], check=True)
    return res


def build(a, modules):
    version = (ROOT / "VERSION").read_text().strip()
    if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9.+-]*", version):
        raise ValueError("invalid version")
    epoch = int(os.getenv("SOURCE_DATE_EPOCH", str(int(time.time()))))
    overlay = host_overlay(a, modules)
    env = dict(os.environ, GOOS=a.target, GOARCH="amd64", CGO_ENABLED="1", GOWORK="off", GOTELEMETRY="off")
    env.setdefault("CC", a.cross + "gcc")
    env.setdefault("CXX", a.cross + "g++")
    cpp = [dependencies(a), "-DX5_SHARED_SDK_SCOPE=1", "-I" + str(a.work), "-I" + str(ROOT / "native"),
           f"-ffile-prefix-map={ROOT}=.", f"-ffile-prefix-map={a.work}=build"]
    ld = [f"-L{a.pylib}"]
    flags = ["-s", "-w", "-X", "main.developmentVersion=" + version, "-X", f"main.buildEpoch={epoch}"]
    tags = ["bts319", "x5modules", "libgodot", "milesaudio", "bink", "x5portable"]
    go = ["go", "build", "-trimpath", "-buildvcs=false", "-p", str(a.jobs), "-overlay", overlay]
    if a.target == "windows":
        target = "X5Host.exe"
        sdk = modules["PROFILES"]
        tags.append("and1091")
        cpp.extend([f"-I{a.work}/sdk/bts319", f"-I{BASE}/abi/bts319", f"-I{a.pyinclude}", f"-I{a.pybind}",
                    "-DFINAL_RELEASE=1", "-D_USRDLL", "-DNDEBUG", "-Wno-template-body",
                    "-Wno-deprecated-declarations", "-Wa,-mbig-obj", "-g0", "-O1"])
        ld.append("-lpython314")
        flags.extend(["-H", "windowsgui", "-linkmode", "external",
                      "-extldflags=" + str(resource(a)) + " -Wl,--no-insert-timestamp",
                      "-X", "bonasusx5/internal/window.ProviderSHA=" + WINDOWS_GODOT,
                      "-X", "bonasusx5/internal/gamecore.windowsStock=" + sdk["bts319"]["windows"],
                      "-X", "bonasusx5/internal/gamecore.windowsTagged=" + sdk["and1091"]["windows"]])
    else:
        target = "bonasusx5"
        tags.append("pulse")
        go.append("-buildmode=pie")
        ld.extend(["-Wl,--push-state,--no-as-needed", "-lpython3.14", "-Wl,--pop-state", "-lGL", "-lX11",
                   "-lXrandr", "-lXcursor", "-lXrender", "-lXfixes", "-lpulse", "-lavformat", "-lavcodec",
                   "-lavutil", "-lswresample", "-lswscale", "-lstdc++", "-ldl"])
        env["CGO_LDFLAGS_ALLOW"] = (r"-Wl,--(export-dynamic-symbol=(srand|rand|x5_crt_enter|x5_crt_leave|x5_host_fenv_slot)"
                                   r"|version-script=[^,]*/internal/session/graphics_crt[.]map)")
        loader = "/" + "bonasus-runtime-" * 5 + "/ld-linux-x86-64.so.2"
        flags.extend(["-linkmode", "external", "-extldflags=-Wl,--dynamic-linker=" + loader])
    env["CGO_CXXFLAGS"] = shlex.join(cpp + shlex.split(env.get("CGO_CXXFLAGS", "")))
    env["CGO_LDFLAGS"] = shlex.join(shlex.split(env.get("CGO_LDFLAGS", "")) + ld)
    host = a.work / "runtime" / target
    subprocess.run([*go, "-tags", ",".join(tags), "-ldflags", shlex.join(flags),
                    "-o", host, "./cmd/bonasusx5"], env=env, check=True)
    print(host.name, modules["digest"](host), flush=True)
