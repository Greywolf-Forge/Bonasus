// SPDX-License-Identifier: MIT
#pragma once
#include <cstdio>
#include <cstdlib>
#include <cstdint>
#include <malloc.h>
#ifdef _WIN32
#include <fcntl.h>
#include <io.h>
#else
#include <unistd.h>
#endif

namespace x5crt {
inline size_t allocation_size(void *ptr) {
#ifdef _WIN32
    return _msize(ptr);
#else
    return malloc_usable_size(ptr);
#endif
}

inline FILE *open_read(intptr_t value, const char *mode) {
    if (value == -1) return nullptr;
#ifdef _WIN32
    int fd = _open_osfhandle(value, _O_RDONLY | _O_NOINHERIT |
                            (mode[1]=='b' ? _O_BINARY : _O_TEXT));
    if (fd < 0) {
        x5_close_game_handle(value);
        return nullptr;
    }
#else
    int fd = static_cast<int>(value);
#endif
    FILE *file = fdopen(fd, mode);
    if (!file) close(fd);
    return file;
}
}
