#pragma once
#include <stddef.h>
#include <stdint.h>
#include "city_info.h"
#ifdef __cplusplus
extern "C" {
#endif
enum { X5_CITY_METER_FOOD = 0, X5_CITY_METER_PRODUCTION = 1 };
int x5_city_meter_count_v1(void*, void*, int32_t*, x5_failure*);
void* x5_city_meter_colors_new_v1(void);
void x5_city_meter_colors_drop_v1(void*);
int x5_city_meter_colors_fill_v1(void*, void*, uintptr_t, int32_t, void*, x5_failure*);
int x5_city_meter_color_at_v1(void*, size_t, int32_t*, x5_bar_color*);
#ifdef __cplusplus
}
#endif
