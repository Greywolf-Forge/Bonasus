// SPDX-License-Identifier: MIT
#pragma once
#include <stdint.h>
#include <stddef.h>


#if __SIZEOF_WCHAR_T__ == 2
typedef uint16_t x5_wide;
#elif __SIZEOF_WCHAR_T__ == 4
typedef uint32_t x5_wide;
#else
#error "Unsupported SDK wchar_t ABI"
#endif
#ifdef __cplusplus
static_assert(sizeof(x5_wide)==sizeof(wchar_t) && alignof(x5_wide)==alignof(wchar_t));
#endif
