//go:build windows && cgo && bts319

// SPDX-License-Identifier: MIT


#include "../platform/pe_image.hpp"
#include "image_windows.hpp"

namespace x5abi {
void *image_base(void *address) { return x5pe::image_base(address); }
std::wstring module_path(void *address) { return x5pe::module_path(address); }
void *lookup(void *module, const char *name) {
    return reinterpret_cast<void *>(GetProcAddress(static_cast<HMODULE>(module), name));
}
bool close_image(void *module) { return FreeLibrary(static_cast<HMODULE>(module)) != FALSE; }
}

x5_mapping mapping_for(void *address, x5_file fd) {
    auto id = x5pe::mapping_for(address, fd);
    return {id.volume, 0, id.inode};
}
void *open_pinned_image(x5_file fd, const char *entry) { return x5pe::load(fd, entry); }
