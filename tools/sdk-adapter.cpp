// SPDX-License-Identifier: MIT
#include "../internal/gamecore/adapter.h"




#define X5_ENTRY(name) extern "C" void slot_##name() asm(#name);
#include "entries.inc"
#undef X5_ENTRY

static const x5_entry_v1 entries[] = {
#define X5_ENTRY(name) {#name, slot_##name},
#include "entries.inc"
#undef X5_ENTRY
};
extern "C" const x5_adapter_v1 *x5_sdk_adapter_v1() noexcept {
    static const x5_adapter_v1 result{
        1, sizeof(x5_adapter_v1), X5_PROFILE,
        sizeof(entries)/sizeof(*entries), sizeof(*entries), entries,
    };
    return &result;
}
