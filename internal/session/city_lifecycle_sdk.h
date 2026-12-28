#pragma once
#include <stdint.h>
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
int x5_city_map_plot_v1(void*, void*, int32_t, int32_t, uintptr_t*, x5_failure*);
int x5_city_active_team_v1(void*, void*, int32_t*, x5_failure*);
int x5_city_plot_bonus_v1(void*, void*, uintptr_t, int32_t, int32_t*, x5_failure*);
int x5_city_found_time_v1(void*, void*, int32_t*, x5_failure*);
int x5_city_set_layout_dirty_v1(void*, void*, uintptr_t, uint8_t, x5_failure*);
#ifdef __cplusplus
}
#endif
