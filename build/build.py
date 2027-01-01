# SPDX-License-Identifier: MIT

import argparse
import os
from pathlib import Path
import runpy
import sys

HERE = Path(__file__).resolve().parent
MODULES = runpy.run_path(str(HERE / "adapters.py"))


def options():
    p = argparse.ArgumentParser(description="Build Bonasus for x64 from an isolated source tree.")
    p.add_argument("target", choices=("linux", "windows"))
    p.add_argument("--work", type=Path, required=True, help="new directory for this build")
    p.add_argument("--sdk", type=Path, required=True, help="GameCore source ZIP directory")
    p.add_argument("--fetch", action="store_true", help="download missing SDK archives")
    p.add_argument("--python", type=Path, help="target CPython 3.14 prefix")
    p.add_argument("--pybind", type=Path, help="directory with pybind11 headers")
    p.add_argument("--boost", type=Path, help="Boost include directory")
    p.add_argument("--sparsehash", type=Path, help="sparsehash include directory")
    p.add_argument("--xerces", type=Path, help="target Xerces-C++ prefix")
    p.add_argument("--runtime", type=Path, help="runtime components for the portable player")
    p.add_argument("--jobs", "-j", type=int, default=4)
    p.add_argument("--until", choices=("sdk", "adapters", "host", "player"), default="player")
    a = p.parse_args()
    a.work, a.sdk = a.work.resolve(), a.sdk.resolve()
    if a.jobs < 1:
        p.error("pick at least one compile job")
    if a.until != "sdk":
        if not a.pybind or not a.python and a.target == "windows":
            p.error("set --pybind and the target --python prefix")
        a.pybind = a.pybind.resolve()
        py = (a.python or Path(sys.prefix)).resolve()
        a.pyinclude = py / ("include" if a.target == "windows" else "include/python3.14")
        a.pylib = py / ("libs" if a.target == "windows" else "lib")
        if not (a.boost and a.sparsehash and a.xerces):
            p.error("set --boost, --sparsehash and --xerces for the FASTBuild headers")
        a.boost, a.sparsehash, a.xerces = a.boost.resolve(), a.sparsehash.resolve(), a.xerces.resolve()
        required = [a.pyinclude / "Python.h", a.pybind / "pybind11/pybind11.h",
                    a.boost / "boost/version.hpp", a.sparsehash / "google/sparse_hash_map",
                    a.xerces / "include/xercesc/util/XercesVersion.hpp"]
        if a.target == "windows":
            required.append(a.xerces / "lib64/libxerces-c.a")
        for path in required:
            if not path.is_file():
                p.error("missing " + str(path))
    a.cross = "x86_64-w64-mingw32-" if a.target == "windows" else ""
    if a.runtime:
        a.runtime = a.runtime.resolve()
    a.work.mkdir(exist_ok=False, parents=True)
    return a


def main():
    a = options()
    os.chdir(HERE.parent)
    MODULES["prepare"](a)
    if a.until == "sdk":
        return
    MODULES["build_adapters"](a)
    if a.until == "adapters":
        return
    runpy.run_path(str(HERE / "host.py"))["build"](a, MODULES)
    if a.until == "player":
        runpy.run_path(str(HERE / "player.py"))["package"](a, MODULES)


if __name__ == "__main__":
    main()
