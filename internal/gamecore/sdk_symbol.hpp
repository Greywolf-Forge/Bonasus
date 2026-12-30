// SPDX-License-Identifier: MIT
#pragma once
#include "image.hpp"
#include <cstring>
#include <stdexcept>
#include <string>
#if __has_include("x5_sdk_bindings.inc")
#include <algorithm>
#include <string_view>
#endif

namespace x5abi {
inline void *image_export(void *module, void *base, const char *name) {
#if __has_include("x5_sdk_bindings.inc")
    struct Binding { std::string_view operation; const char *entry; };
    static constexpr Binding bindings[] = {
#include "x5_sdk_bindings.inc"
    };
    auto it = std::lower_bound(std::begin(bindings), std::end(bindings), std::string_view(name),
        [](const Binding& b, std::string_view key) { return b.operation < key; });
    if (it != std::end(bindings) && it->operation == name) name = it->entry;
#endif
    auto *address = lookup(module, name);
    if (!address_in_image(address, base)) throw std::runtime_error(name);
    return address;
}




template<class T> T sdk_symbol(void *module, void *base, const char *name) {
#ifdef X5_AND1091
    if (std::strcmp(name, "gGlobals") == 0) {
        auto *slot = image_export(module, base, name);
        void *live{};
        std::memcpy(&live, slot, sizeof(live));
        if (!live) throw std::runtime_error("SDK globals are detached");
        return reinterpret_cast<T>(live);
    }
    const auto offset = std::strncmp(name, "_ZNK", 4) == 0 ? 4u : 3u;
    if (std::strncmp(name, "_ZN", 3) == 0 &&
        std::strncmp(name + offset, "9CvGlobals", 10) == 0 &&
        std::strcmp(name, "_ZN9CvGlobals11setDLLIFaceEP21CvDLLUtilityIFaceBase") != 0) {
        std::string member(name);
        member.replace(offset, 10, "17cvInternalGlobals");
        return reinterpret_cast<T>(image_export(module, base, member.c_str()));
    }
#endif
    return reinterpret_cast<T>(image_export(module, base, name));
}
}
