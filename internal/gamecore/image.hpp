// SPDX-License-Identifier: MIT
#pragma once
#ifdef _WIN32
#include "image_windows.hpp"
#else
#include "elf_image.hpp"
namespace x5abi {
inline void *image_base(void *address) {
    Dl_info info{};
    return address && dladdr(address, &info) ? info.dli_fbase : nullptr;
}
inline void *lookup(void *module, const char *name) { return dlsym(module, name); }
inline bool close_image(void *module) { return dlclose(module) == 0; }
}
#endif
