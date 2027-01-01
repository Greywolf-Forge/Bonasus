# Building Bonasus 0.1.5-alpha

Build on x86-64 Linux. The Windows target uses a MinGW-w64 cross-compiler.
You can build either target without installing Civilization IV. Running the
game requires your own Beyond the Sword 3.19 installation.

## Inputs

* Go 1.27.3 or later in the 1.27 series, Python 3.11 or later to run the
  build scripts, Git for working on the source, GNU binutils and pkg-config.
* GCC and G++ with C++20 support. The release toolchains use GCC 15.3.
  For Windows install the `x86_64-w64-mingw32-` compiler, nm and windres.
* CPython 3.14.8 headers and libraries **for the target**, and pybind11
  3.0.4 headers. Use release builds with the standard GIL. The Linux prefix
  must contain `include/python3.14/Python.h` and `lib/libpython3.14.so`.
  The Windows prefix must contain `include/Python.h` and `libs/python314.lib`.
* Vulkan and FreeType headers. Linux also needs GL, X11, Xrandr, Xcursor,
  Xrender, Xfixes and PulseAudio development packages. Point pkg-config at
  the target FFmpeg 9.0.2 development files for avformat, avcodec, avutil,
  swresample and swscale. On Windows supply MinGW import libraries and the
  matching headers. See [FFmpeg builds](../licenses/FFmpeg-builds.txt).
* For the Caveman2Cosmos adapter, set `BOOST` and `SPARSEHASH` to the include
  directories for Boost 1.89 and sparsehash 2.0.4. Set `XERCES_LINUX` and
  `XERCES_WINDOWS` to the target Xerces-C++ 3.3.0 prefixes. Use the headers
  in `include` and, on Windows, the static MinGW library in `lib64/libxerces-c.a`.
  See the [GameCore build instructions](https://github.com/Greywolf-Forge/Bonasus-Gamecores/blob/main/SDK/Build.md#english).
* Get the source archives from [Bonasus-Gamecores](https://github.com/Greywolf-Forge/Bonasus-Gamecores/releases).
  Both targets use the same 19 SDKs. See [profiles.json](../build/profiles.json)
  for each archive's exact version and SHA-256. Release `gc-8` adds
  Caveman2Cosmos SVN r11687. The 18 and 48 civilization SDKs for Advanced
  Civ and Better BTS AI remain separate.
  The build compiles the adapters for your target from the SDK headers, checks
  their C entry points and binds their digests into the host. A GameCore
  library is a separate download for players.
* For the portable player, use the matching Bonasus 0.1.5-alpha executable
  from the release for the target system, or a ZIP of its runtime
  dependencies. The executable is read as data. The build reuses only
  the files listed in [the runtime manifests](../build/runtime), checking
  their sizes and SHA-256 digests. This includes the Godot shared library,
  interpreter and codecs. The launcher, host, adapter libraries, interface
  tables and player notices are built from this tree. The runtime does
  not supply any engine object files. Use `--until host` to compile the
  host without a packaged runtime.

## Get SDK headers

Run the examples from the root of the source tree. Use a new work
directory for every invocation and avoid spaces in build paths.

```sh
python3 -IB build/build.py linux --sdk var/sdk --fetch \
    --work var/headers --until sdk
```

This downloads the archives into `var/sdk`. The two targets share that
cache. For an offline build, put each `<profile>-source.zip` there
yourself. [profiles.json](../build/profiles.json) lists release tags and
digests. The build stops on a checksum or interface mismatch.

## Linux x64

Set `PY_LINUX` to the CPython installation prefix and `PYBIND` to the
directory containing `pybind11/pybind11.h`. Set `PLAYER_LINUX` to the
Bonasus executable or dependency ZIP. Use a C++ compiler, headers and
libraries compatible with the runtime's glibc and libstdc++.

```sh
export CGO_CXXFLAGS="$(pkg-config --cflags freetype2)"
python3 -IB build/build.py linux --sdk var/sdk --work var/linux \
    --boost "$BOOST" --sparsehash "$SPARSEHASH" --xerces "$XERCES_LINUX" \
    --python "$PY_LINUX" --pybind "$PYBIND" --runtime "$PLAYER_LINUX" -j 4
./var/linux/Bonasus --version
```

## Windows x64

Set `PY_WINDOWS` to the Windows CPython prefix, `PYBIND` as above and
`PLAYER_WINDOWS` to the Windows executable or dependency ZIP. Point
`AV_WINDOWS` to the prefix containing FFmpeg headers and import libraries.
Set `FREETYPE_INCLUDE` to the directory containing ft2build.h and
`VULKAN_INCLUDE` to the directory containing the vulkan headers.

```sh
unset CC CXX
export CGO_CXXFLAGS="-I$AV_WINDOWS/include -I$FREETYPE_INCLUDE -I$VULKAN_INCLUDE"
export CGO_LDFLAGS="-L$AV_WINDOWS/lib"
python3 -IB build/build.py windows --sdk var/sdk --work var/windows \
    --boost "$BOOST" --sparsehash "$SPARSEHASH" --xerces "$XERCES_WINDOWS" \
    --python "$PY_WINDOWS" --pybind "$PYBIND" --runtime "$PLAYER_WINDOWS" -j 4
```

The output is `var/windows/Bonasus.exe`. If the cross-compiler needs
additional library directories, add the corresponding `-L` flags to both
`LDFLAGS` and `CGO_LDFLAGS`. Use a fresh shell when changing targets.

## Check the result

Run `go test ./...` on Linux for the self-contained tests. Use
`--until adapters` to check just the SDK interfaces. The intermediate
host is launched by the player and is not a standalone distribution.
Set `SOURCE_DATE_EPOCH` to a Unix timestamp to control the build date
shown in the game.

Copy the final program next to Civ4BeyondSword.exe. Install the matching
GameCore, run the program with `--check`, start a game, play a turn,
save, quit completely and reload. Repeat with an installed mod.
The [player guide](README-EN.txt) covers launcher options and troubleshooting.

## Components

* `cmd/bonasus` and `cmd/bonasusx5-start` launch Linux and Windows.
* `cmd/bonasusx5` is the game host. The module name and data directories
  retain the development name for compatibility.
* `internal/assets`, `internal/script` and `internal/save` handle game and
  mod data, Python scripts and campaign files.
* `internal/session` and `internal/gamecore` connect the host to the
  selected GameCore. `internal/corepackage` manages local packages.
* `build/abi` contains the interface definitions for the SDK revisions
  listed in `build/profiles.json`. Changes to a profile must keep the SDK,
  interface definitions and compatible library version together.
* `internal/presentation`, `internal/nap`, `internal/window` and
  `internal/audio` present the world, interface and sound.
