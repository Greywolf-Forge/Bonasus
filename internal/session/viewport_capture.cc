//go:build bts319 && x5modules && (linux || windows) && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "../gamecore/environment.hpp"
#include <cstddef>

extern "C" int x5_write_viewport_jpeg(char *, size_t);




extern "C" int x5_capture_in_host_scope(char *path, size_t length) {
    if (!*x5abi::x5_host_fenv_slot()) return 0;
    x5abi::HostCallback host;
    return x5_write_viewport_jpeg(path, length);
}
