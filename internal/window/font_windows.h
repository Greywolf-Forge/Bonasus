// SPDX-License-Identifier: MIT
#pragma once
#include <stdint.h>

enum { X5_FONT_FAMILY = 32 };
typedef struct {
    uint16_t file[32768], family[X5_FONT_FAMILY];
    uint32_t index, bold, italic;
} x5_font_match;

#ifdef __cplusplus
extern "C"
#endif
int32_t x5_device_font(const uint16_t *family, int32_t size, int32_t weight,
                       int32_t italic, x5_font_match *out);
