# SPDX-License-Identifier: MIT

import hashlib
import json
import os
import re
import shlex
import shutil
import stat
import subprocess
import tempfile
import urllib.request
import zipfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path, PurePosixPath

BASE = Path(__file__).resolve().parent
ROOT = BASE.parent
PROFILES = json.loads((BASE / "profiles.json").read_text())
PACKAGES = ("gamecore", "script", "session")
DOWNLOADS = "https://github.com/Greywolf-Forge/Bonasus-Gamecores/releases/download"


def profiles_for(target):
    return [name for name, spec in PROFILES.items() if target in spec["features"]]


def digest(file):
    with file.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def sdk(profile, target, cache, work, fetch):
    spec = PROFILES[profile]
    path = cache / (profile + "-source.zip")
    if not path.exists() and fetch:
        cache.mkdir(exist_ok=True, parents=True)
        url = f"{DOWNLOADS}/{spec['tag']}/{path.name}"
        with tempfile.TemporaryDirectory(dir=cache) as tmp:
            new = Path(tmp) / path.name
            with urllib.request.urlopen(url, timeout=60) as response, new.open("xb") as f:
                if not response.url.startswith("https://"):
                    raise ValueError("unexpected SDK download protocol")
                shutil.copyfileobj(response, f)
            if digest(new) != spec["source"]:
                raise ValueError(f"{path.name} download checksum mismatch")
            new.replace(path)
    if not path.is_file() or digest(path) != spec["source"]:
        raise ValueError(f"Provide {path} with SHA-256 {spec['source']} or use --fetch")
    prefix = f"{profile}/{target}/"
    out = work / "sdk" / profile
    out.mkdir(exist_ok=True, parents=True)
    with zipfile.ZipFile(path) as archive:
        for item in archive.infolist():
            if item.is_dir() or not item.filename.startswith(prefix):
                continue
            name = PurePosixPath(item.filename[len(prefix):])
            if name.is_absolute() or ".." in name.parts or "\\" in str(name) or stat.S_ISLNK(item.external_attr >> 16):
                raise ValueError(f"unexpected SDK member {name}")
            dest = out / name
            dest.parent.mkdir(parents=True, exist_ok=True)
            with archive.open(item) as src, dest.open("xb") as f:
                shutil.copyfileobj(src, f)
    if not (out / "CvGameCoreDLL.h").is_file():
        raise ValueError(f"incomplete {profile} SDK for {target}")
    return out


def sources():
    for package in PACKAGES:
        for file in sorted((ROOT / "internal" / package).glob("*.cc")):
            with file.open() as f:
                constraint = f.readline().strip()
            if "x5modules" in constraint:
                continue
            tags = set(constraint.removeprefix("//go:build ").split(" && "))
            if tags - {"bts319", "linux", "cgo", "amd64", "and1091"}:
                raise ValueError(f"review native source {file}")
            yield file, "and1091" in tags


def adapter_name(profile, target):
    return f"x5_{profile}.dll" if target == "windows" else f"libx5_{profile}.so"


def export_table(objects, profile, build, windows, nm):
    symbols = subprocess.check_output([nm, "-g", *objects], text=True)
    entries = sorted(re.findall(r"^\w+ T (x5_\w+)$", symbols, re.M))
    table = "".join(f"X5_ENTRY({key})\n" for key in entries)
    if not entries or len(entries) != len(set(entries)) or "x5_v1_open" not in entries:
        raise ValueError(f"{profile} invalid C interface")
    actual = hashlib.sha256(table.encode()).hexdigest()
    if actual != PROFILES[profile]["entries"]:
        raise ValueError(f"{profile} C interface changed ({len(entries)} entries, {actual})")
    (build / "entries.inc").write_text(table)
    if windows:
        required = set(re.findall(r"^ +U (x5\w+)$", symbols, re.M)) - set(entries)
        callbacks = {"x5_crt_enter", "x5_crt_leave", "x5_host_fenv_slot"}
        for package in PACKAGES:
            for path in (ROOT / "internal" / package).glob("*.go"):
                callbacks.update(re.findall(r"^//export (x5\w+)$", path.read_text(), re.M))
        if not required or not required <= callbacks:
            raise ValueError(f"{profile} unsupported callbacks {sorted(required - callbacks)}")
        (build / "callbacks.inc").write_text("".join(
            f"X5_CALLBACK({key}, {i})\n" for i, key in enumerate(sorted(required))))
    return entries


def adapter_options(args, name, source):
    windows = args.target == "windows"
    abi = BASE / "abi" / name
    headers = args.work / "sdk" / name
    flags = ["-std=c++17", "-O1", "-g0", "-fmax-errors=6", "-Wno-template-body",
             "-Wno-deprecated-declarations", "-DX5_SHARED_SDK_SCOPE=1", "-DFINAL_RELEASE=1",
             "-D_USRDLL", "-DNDEBUG",
             f"-ffile-prefix-map={ROOT}=.", f"-ffile-prefix-map={args.work}=build",
             f"-ffile-prefix-map={args.pybind}=pybind11", f"-ffile-prefix-map={args.pyinclude}=python"]
    flags += ["-Wa,-mbig-obj"] if windows else ["-pthread", "-fPIC", "-fno-gnu-unique"]
    if source == ROOT / "internal/gamecore/image_windows.cpp":
        return flags
    flags += ["-isystem", headers, f"-I{abi / args.target}", f"-I{abi}", f"-I{args.pybind}", f"-I{args.pyinclude}"]
    if (headers / "CvInfo_All.h").is_file():
        flags.extend(["-include", "CvInfos.h"])
    flags += ["-D" + key for key in PROFILES[name]["features"][args.target]]
    if PROFILES[name].get("toolchain") == "fastbuild":
        flags.extend(["-Wno-cpp", "-Wno-attributes"])
        for prefix, label in ((args.xerces / "include", "xerces"), (args.boost, "boost"), (args.sparsehash, "sparsehash")):
            flags.extend(["-isystem", prefix, f"-ffile-prefix-map={prefix}={label}"])
        if windows:
            flags.extend(["-include", "range_adapter.hpp"])
    if source.name == "reader.cpp":
        flags.append(f"-I{ROOT}/internal/gamecore")
    if (abi / "save").is_dir() and source.name in ("saved_game.cc", "saved_map.cc", "saved_team.cc", "saved_player.cc"):
        flags.append("-DX5_SDK_SAVE_SCHEMA=1")
    return flags


def adapter(args, name):
    windows = args.target == "windows"
    build = args.work / "objects" / name
    build.mkdir(parents=True, exist_ok=True)
    compiler = shlex.split(os.environ.get("CXX", args.cross + "g++"))
    spec = PROFILES[name]
    inputs = [p for p, extra in sources() if not extra or spec["tagged"]]
    if windows:
        inputs.append(ROOT / "internal/gamecore/image_windows.cpp")
    if spec["tagged"]:
        inputs.append(ROOT / "tools/rom-init/reader.cpp")
    ranged = spec.get("toolchain") == "fastbuild"
    prefix = []
    if ranged and not windows:
        front = build / "front.hpp"
        front.write_text('#include "range_adapter.hpp"\n')
        flags = adapter_options(args, name, front)
        subprocess.run([*compiler, *flags, "-x", "c++-header", "-c", front, "-o", front.with_suffix(".hpp.gch")],
                       check=True)
        prefix = ["-include", front, "-Winvalid-pch"]

    def compile_one(source):
        obj = build / f"{source.parent.name}-{source.stem}.o"
        flags = adapter_options(args, name, source)
        subprocess.run([*compiler, *flags, *prefix, "-o", obj, "-c", source.name],
                       cwd=source.parent, check=True)
        return obj

    print(f"{args.target} {name} · {len(inputs)} translation units", flush=True)
    with ThreadPoolExecutor(args.jobs) as pool:
        futures = [pool.submit(compile_one, p) for p in inputs]
        try:
            objects = [f.result() for f in futures]
        except BaseException:
            for f in futures:
                f.cancel()
            raise
    entries = export_table(objects, name, build, windows, os.getenv("NM", args.cross + "nm"))
    output = args.work / "runtime" / "adapters" / adapter_name(name, args.target)
    output.parent.mkdir(exist_ok=True, parents=True)
    if windows:
        driver = ROOT / "tools/windows/sdk_adapter.cpp"
        link = ["-Wl,--no-insert-timestamp", args.pylib / "python314.lib"]
    else:
        driver = ROOT / "tools/sdk-adapter.cpp"
        exports = build / "exports.map"
        exports.write_text("{ global: x5_sdk_adapter_v1; local: *; };\n")
        link = ["-fPIC", "-Wl,--version-script=" + str(exports), "-Wl,-z,now", f"-L{args.pylib}", "-lpython3.14", "-ldl"]
    if ranged:
        link = ["-Wl,--gc-sections"] + ([args.xerces / "lib64/libxerces-c.a"] if windows else []) + link
    subprocess.run([*compiler, "-std=c++17", "-O1", "-g0", "-shared", f"-I{build}",
                    f'-DX5_PROFILE="{name}"', f"-ffile-prefix-map={ROOT}=.", driver,
                    *objects, *shlex.split(os.environ.get("LDFLAGS", "")), *link, "-o", output], check=True)
    print(f"{output.name} · {len(entries)} entries · {digest(output)}", flush=True)
    return entries


def prepare(args):
    with tempfile.TemporaryDirectory(dir=args.work) as tmp:
        temp = Path(tmp)
        for profile in profiles_for(args.target):
            sdk(profile, args.target, args.sdk, temp, args.fetch)
        dst = args.work / "sdk"
        (temp / "sdk").rename(dst)


def build_adapters(args):
    slots = {}
    pins = ["#ifdef X5_ADAPTER"]
    for i, name in enumerate(profiles_for(args.target)):
        for key in adapter(args, name):
            slots[key] = slots.get(key, 0) | 1 << i
        dll = args.work / "runtime/adapters" / adapter_name(name, args.target)
        pins.append(f'X5_ADAPTER({name}, {1 << i}, "{digest(dll)}")')
    pins.append("#else")
    for i, (key, mask) in enumerate(sorted(slots.items())):
        pins.append(f"X5_SLOT({key}, {i}, {mask})")
    pins.extend(["#endif", ""])
    (args.work / "x5_modules.inc").write_text("\n".join(pins))
