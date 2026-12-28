//go:build bts319 && x5modules && (linux || windows) && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "adapter.h"
#include "trampoline_amd64.hpp"
#include <cstdio>
#include "image_mapping.hpp"
#include <array>
#include <cfenv>
#include <cstdlib>
#include <cstring>



extern "C"
#ifdef _WIN32
__declspec(dllexport)
#endif
const fenv_t **x5_host_fenv_slot() {
    static thread_local const fenv_t *active;
    return &active;
}

namespace {
struct Adapter { const char *name; unsigned id; const char *digest; };
constexpr Adapter adapters[] = {
#define X5_ADAPTER(name, id, digest) {#name, id, digest},
#include "x5_modules.inc"
#undef X5_ADAPTER
};
struct Entry { const char *name; unsigned profiles; };
constexpr Entry entries[] = {
#define X5_SLOT(name, index, mask) {#name, mask},
#include "x5_modules.inc"
#undef X5_SLOT
};
[[noreturn]] void unbound() {
    std::fputs("X5 internal error: SDK call outside the selected adapter contract\n", stderr);
    std::abort();
}
}



extern "C" {
#ifndef _WIN32
__attribute__((visibility("hidden")))
#endif
void *x5_slots[std::size(entries)] = {
#define X5_SLOT(name, index, mask) reinterpret_cast<void *>(&unbound),
#include "x5_modules.inc"
#undef X5_SLOT
};
#define X5_SLOT(name, index, mask) X5_TRAMPOLINE(x5_slots, name, index)
#include "x5_modules.inc"
#undef X5_SLOT

const char *x5_adapter_pin_v1(const char *name, unsigned *id) {
    for (const auto &adapter : adapters) {
        if (std::strcmp(adapter.name, name)) continue;
        *id = adapter.id;
        return adapter.digest;
    }
    return nullptr;
}



int x5_adapter_load_v1(unsigned profile, x5_file fd, char *error, size_t size) try {
    const char *name = nullptr;
    for (const auto &adapter : adapters) if (adapter.id == profile) name = adapter.name;
    if (!name) throw std::runtime_error("unknown SDK adapter ABI");
    HeldImage module(open_pinned_image(fd, "x5_sdk_adapter_v1"));
    void *entry = x5abi::lookup(module.get(), "x5_sdk_adapter_v1");
    void *origin = x5abi::image_base(entry);
    if (!origin)
        throw std::runtime_error("missing SDK adapter v1");
    mapping_for(entry, fd);
    const auto *api = reinterpret_cast<x5_query_v1>(entry)();
    if (!api || api->version != 1 || api->size != sizeof(*api) ||
        !api->profile || std::strcmp(api->profile, name) ||
        !api->entries || api->stride != sizeof(*api->entries))
        throw std::runtime_error("incompatible SDK adapter contract");
    std::array<void *, std::size(entries)> table;
    unsigned next = 0;
    for (size_t i = 0; i < table.size(); ++i) {
        table[i] = reinterpret_cast<void *>(&unbound);
        if (!(entries[i].profiles & profile)) continue;
        if (next >= api->count || !api->entries[next].name ||
            std::strcmp(api->entries[next].name, entries[i].name))
            throw std::runtime_error(std::string("missing adapter entry ") + entries[i].name);
        void *address = reinterpret_cast<void *>(api->entries[next++].address);
        if (x5abi::image_base(address) != origin)
            throw std::runtime_error(std::string("missing or foreign adapter entry ") + entries[i].name);
        table[i] = address;
    }
    if (next != api->count) throw std::runtime_error("unexpected SDK adapter entries");
    std::memcpy(x5_slots, table.data(), sizeof(x5_slots));
    module.release();
    return 1;
} catch (const std::exception &e) {
    std::snprintf(error, size, "%s", e.what());
    return 0;
} catch (...) {
    std::snprintf(error, size, "unknown adapter exception");
    return 0;
}
}
