// SPDX-License-Identifier: MIT
#pragma once
#include "native_text.hpp"
#include <algorithm>
#include <cstdarg>
#include <cstdio>
#include <cstring>
#include <iterator>
#include <string_view>
#include <vector>

namespace x5text {
struct Site {
    uintptr_t pc;
    std::string_view types;
};



inline constexpr Site sites[] = {
#include <x5_legacy_text.inc>
};

inline CvWString legacy(uintptr_t owner, void *base, void *site,
                        const CvWString &key, va_list args) noexcept {
    const auto pc = reinterpret_cast<uintptr_t>(site) - reinterpret_cast<uintptr_t>(base);
    auto reject = [owner, pc](const char *why) {
        char reason[160];
        std::snprintf(reason, sizeof(reason), "getText at GameCore+%#zx: %s", size_t(pc), why);
        x5abi::HostCallback host;
        x5_text_reject(owner, reason);
        return CvWString{};
    };
    try {
        auto it = std::lower_bound(std::begin(sites), std::end(sites), pc,
                                   [](const Site &entry, uintptr_t offset) { return entry.pc < offset; });
        if (it == std::end(sites) || it->pc != pc) return reject("unknown call site");
        if (key.size() > maxUnits) return reject("oversized key");
        std::vector<x5_text_arg> values;
        values.reserve(it->types.size());
        size_t remaining = maxUnits;
        for (char kind : it->types) {
            x5_text_arg value{};
            switch (kind) {
            case 'i':
                value = {1, 0, va_arg(args, int), nullptr, 0};
                break;
            case 'l': {
                long n = va_arg(args, long);
                if (n < INT32_MIN || n > INT32_MAX) return reject("integer outside text range");
                value = {1, 0, int32_t(n), nullptr, 0};
                break;
            }
            case 'w':
                value = wide(va_arg(args, const wchar_t *));
                break;
            case 's': {
                auto *p = va_arg(args, const char *);
                value = {3, p ? 0u : 1u, 0, p, p ? std::strlen(p) : 0};
                break;
            }
            case 'W': {


                auto *p = va_arg(args, const CvWString *);
                if (!p) return reject("missing string object");
                value = {2, 0, 0, p->data(), p->size()};
                break;
            }
            default:
                return reject("unknown argument type");
            }
            if (value.length > remaining) return reject("oversized arguments");
            remaining -= value.length;
            values.push_back(value);
        }
        return format(owner, key, values.data(), values.size());
    } catch (...) {
        return reject("argument conversion failed");
    }
}
}
