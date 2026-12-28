// SPDX-License-Identifier: MIT
#pragma once
#include "abi.h"
#include <memory>
#include <stdexcept>
#include <string>

namespace x5abi {
std::wstring module_path(void *address);
void *image_base(void *address);
void *lookup(void *module, const char *name);
bool close_image(void *module);
inline bool address_in_image(void *address, void *base) {
    return base && image_base(address) == base;
}
}
struct CloseImage {
    void operator()(void *image) const noexcept { x5abi::close_image(image); }
};
using HeldImage = std::unique_ptr<void, CloseImage>;
void *open_pinned_image(x5_file fd, const char *entry);
x5_mapping mapping_for(void *address, x5_file fd);
