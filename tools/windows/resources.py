# SPDX-License-Identifier: MIT

import argparse
import os
from pathlib import Path
import re
import shutil
import struct
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[2]


def check_version(exe, version, launcher=False):

    with Path(exe).open("rb") as f:
        f.seek(60)
        f.seek(struct.unpack("<I", f.read(4))[0])
        mark, machine, count, size = struct.unpack("<4sHH12xH2x", f.read(24))
        if (mark, machine) != (b"PE\0\0", 0x8664):
            raise ValueError(f"{exe} is not an x64 PE")
        f.seek(size, os.SEEK_CUR)
        for _ in range(count):
            name, length, offset = struct.unpack("<8s8xII16x", f.read(40))
            if name.rstrip(b"\0") == b".rsrc":
                f.seek(offset)
                data = f.read(length)
                break
        else:
            raise ValueError(f"missing resources in {exe}")
    for key, value in identity(version, launcher).items():
        name = (key + "\0").encode("utf-16-le")
        start = data.find(name)
        value_at = (start + len(name) + 3) & ~3
        if start < 0 or not data.startswith((value + "\0").encode("utf-16-le"), value_at):
            raise ValueError(f"{exe} has incorrect {key} metadata")
    if not launcher and b"PerMonitorV2" not in data:
        raise ValueError(f"{exe} missing DPI manifest")


def identity(version, launcher):
    return {
        "CompanyName": "Greywolf Forge",
        "FileDescription": "Bonasus Launcher" if launcher else "Bonasus",
        "FileVersion": version,
        "InternalName": "Bonasus",
        "OriginalFilename": "Bonasus.exe",
        "ProductName": "Bonasus",
        "ProductVersion": version,
    }


def resource(work, version, cross, launcher=False):
    match = re.fullmatch(r"(\d+)\.(\d+)\.(\d+)(?:[-+][A-Za-z0-9.+-]+)?", version, flags=re.ASCII)
    if not match or any(int(v) > 65535 for v in match.groups()):
        raise ValueError(f"Invalid PE product version {version}")
    numbers = ",".join([*match.groups(), "0"])
    role = "launcher" if launcher else "player"
    strings = "\n".join(f'            VALUE "{k}", "{v}\\0"' for k, v in identity(version, launcher).items())
    source = work / (role + ".rc")
    result = work / (role + ".syso")
    manifest = '' if launcher else '1 24 "tools/windows/player.manifest"\n'
    source.write_text(manifest + f'''1 VERSIONINFO
FILEVERSION {numbers}
PRODUCTVERSION {numbers}
FILEFLAGSMASK 0x3fL
FILEFLAGS {2 if "-" in version else 0}
FILEOS 0x40004L
FILETYPE 1
FILESUBTYPE 0
BEGIN
    BLOCK "StringFileInfo"
    BEGIN
        BLOCK "040904b0"
        BEGIN
{strings}
        END
    END
    BLOCK "VarFileInfo"
    BEGIN
        VALUE "Translation", 0x409, 1200
    END
END
''', encoding="ascii")
    subprocess.run([cross + "windres", "-I", ROOT, "--input-format=rc", "--output-format=coff", source, result],
                   cwd=ROOT, check=True)
    return result


def launcher(work, version, cross, image=None, label=None, jobs=None, vcs=False):


    exe = work / "Bonasus.exe"
    src = ROOT / "cmd/bonasusx5-start"
    env = dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0", GOWORK="off", GOTELEMETRY="off")
    with tempfile.TemporaryDirectory(dir=work) as tmp:
        base = Path(tmp).resolve()
        dest = base / src.relative_to(ROOT)
        dest.mkdir(parents=True)
        shutil.copyfile(ROOT / "go.mod", base / "go.mod")
        (base / "internal").symlink_to(ROOT / "internal", target_is_directory=True)
        for f in src.glob("*.go"):
            shutil.copyfile(f, dest / f.name)
        resource(dest, version, cross, launcher=True)
        command = ["go", "build", "-trimpath"]
        if jobs:
            command.extend(["-p", str(jobs)])
        if not vcs:
            command.append("-buildvcs=false")
        flags = "-H windowsgui -s -w"
        if image is not None:
            shutil.copyfile(image, dest / "runtime.zip")
            command.append("-tags=x5bundle")
            flags += " -X main.version=" + (label or version)
        command.extend(["-ldflags", flags, "-o", str(exe.resolve()), "./cmd/bonasusx5-start"])
        subprocess.run(command, cwd=base, env=env, check=True)
    check_version(exe, version, launcher=True)
    return exe


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description="Build Windows player or launcher resources")
    cli.add_argument("work", type=Path)
    cli.add_argument("--version", default=(ROOT / "VERSION").read_text().strip())
    cli.add_argument("--launcher", action="store_true")
    args = cli.parse_args()
    action = launcher if args.launcher else resource
    action(args.work.resolve(), args.version, "x86_64-w64-mingw32-")
