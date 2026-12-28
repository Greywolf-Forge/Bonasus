// SPDX-License-Identifier: MIT
#pragma once
#include <cstdint>

namespace x5abi {
inline std::uint16_t cw() noexcept {
    std::uint16_t value;
    asm volatile("fnstcw %0" : "=m"(value));
    return value;
}
inline std::uint32_t mxcsr() noexcept {
    std::uint32_t value;
    asm volatile("stmxcsr %0" : "=m"(value));
    return value;
}
inline void enter_device_precision() noexcept {
    const std::uint16_t requested = 0x007f;
    asm volatile("fldcw %0" : : "m"(requested) : "memory");
}
}
