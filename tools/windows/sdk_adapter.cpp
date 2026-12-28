// SPDX-License-Identifier: MIT



#include "../../internal/gamecore/trampoline_amd64.hpp"
#include "../../internal/platform/pe_image.hpp"
#include <array>
#include <cstdio>

#define x5_sdk_adapter_v1 local_adapter
#include "../sdk-adapter.cpp"
#undef x5_sdk_adapter_v1

namespace {
constexpr const char *names[] = {
#define X5_CALLBACK(name, index) #name,
#include "callbacks.inc"
#undef X5_CALLBACK
};
}
extern "C" {
void *x5_callbacks[std::size(names)] = {};
#define X5_CALLBACK(name, index) X5_TRAMPOLINE(x5_callbacks, name, index)
#include "callbacks.inc"
#undef X5_CALLBACK

__declspec(dllexport) const x5_adapter_v1 *x5_sdk_adapter_v1() noexcept {
    HMODULE host = GetModuleHandleW(nullptr);
    std::array<void *, std::size(names)> table;
    for (size_t i = 0; i < table.size(); ++i) {
        auto address = reinterpret_cast<void *>(GetProcAddress(host, names[i]));
        if (!address || x5pe::image_base(address) != host) {
            std::fprintf(stderr, "missing or foreign host callback %s\n", names[i]);
            return nullptr;
        }
        table[i] = address;
    }
    std::copy(table.begin(), table.end(), x5_callbacks);
    return local_adapter();
}
}
