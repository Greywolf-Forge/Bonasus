//go:build bts319 && windows && cgo

// SPDX-License-Identifier: MIT
#include "graphics_crt.h"
#include "../gamecore/image.hpp"

namespace {
using Attach = int(*)(uintptr_t, uint16_t (*)(uintptr_t, uint32_t));
thread_local x5_crt_scope *owner;
thread_local Attach detach;

Attach stream(void *base) {
    auto entry=x5abi::lookup(base,"x5_city_stream_v1");
    return x5abi::address_in_image(entry,base) ? reinterpret_cast<Attach>(entry) : nullptr;
}
uint16_t draw(uintptr_t token, uint32_t seed) {
    auto *s=owner;
    if (!s || token!=s->token || s->phase!=X5_CRT_IDLE) {
        if (s) s->phase=X5_CRT_INVALID;
        return 0;
    }
    s->seed=seed;
    s->phase=X5_CRT_DRAWN;
    return x5_city_crt_seed_draw(token,seed);
}
}
extern "C" int x5_crt_bound(void *module, void *base) {
    return module && base==module && stream(base) &&
        x5abi::address_in_image(x5abi::lookup(base,X5_CITY_EFFECT_GETTER),base);
}
extern "C" __declspec(dllexport) int x5_crt_enter(x5_crt_scope *s, void *base, uintptr_t token) {
    if (!s || !token || owner || !x5_crt_bound(base,base) ||
        s->getter!=reinterpret_cast<uintptr_t>(x5abi::lookup(base,X5_CITY_EFFECT_GETTER))) return 0;
    auto bind=stream(base);
    if (!bind(token,draw)) return 0;
    s->token=token;
    s->phase=X5_CRT_IDLE;
    owner=s;
    detach=bind;
    return 1;
}
extern "C" __declspec(dllexport) int x5_crt_leave(x5_crt_scope *s) {
    if (!s || s!=owner) return 0;
    int ok=detach(s->token,nullptr);
    owner=nullptr;
    detach=nullptr;
    return ok && (s->phase==X5_CRT_IDLE || s->phase==X5_CRT_DRAWN);
}
