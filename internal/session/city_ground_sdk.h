#include "sdk_wide.h"
#pragma once
#include <stdint.h>
#include <stddef.h>
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
enum { X5_CITY_ATTRIBUTE_ERA = 0, X5_CITY_ATTRIBUTE_STYLE = 1 };
enum { X5_CITY_PLOT_X = 0, X5_CITY_PLOT_Y = 1 };
int x5_city_plot_axis_v1(void*, void*, uintptr_t, int32_t, float*, x5_failure*);
int x5_city_attribute_ordinal_v1(void*, void*, uintptr_t, int32_t, int32_t*, x5_failure*);
int x5_city_name_key_v1(void*, void*, uintptr_t, const x5_wide**, size_t*, x5_failure*);
int x5_city_plot_point_v1(void*, void*, uintptr_t, float*, float*, x5_failure*);
#ifdef __cplusplus
}
#endif
