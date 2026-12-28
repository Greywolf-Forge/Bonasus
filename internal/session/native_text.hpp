// SPDX-License-Identifier: MIT
#pragma once
#include "text.h"
#include "../gamecore/environment.hpp"
#include <cstdlib>
#include <cwchar>
#include <memory>

namespace x5text {
inline constexpr size_t maxUnits = 1u << 20;

inline x5_text_arg wide(const wchar_t *value) {
    return {2, value ? 0u : 1u, 0, value, value ? std::wcslen(value) : 0};
}

inline CvWString format(uintptr_t owner, const CvWString &key, x5_text_arg *args, size_t count) {
    x5_wide *result{};
    size_t length{};
    {
        x5abi::HostCallback host;
        auto *name = reinterpret_cast<x5_wide *>(const_cast<wchar_t *>(key.c_str()));
        if (!x5_text_format(owner, name, key.size(), args, count, 0, maxUnits, &result, &length))
            return {};
    }
    std::unique_ptr<x5_wide, decltype(&std::free)> owned(result, std::free);
    CvWString text;
    if (length) text.assign(reinterpret_cast<wchar_t *>(result), length);
    return text;
}



inline CvWString notice(uintptr_t owner, const CvWString &key, const wchar_t *name) {
    auto arg = wide(name);
    return format(owner, key, &arg, 1);
}
}
