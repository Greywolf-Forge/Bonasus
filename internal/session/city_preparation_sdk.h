#pragma once
#include <stddef.h>
#include <stdint.h>
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct { void* owner; const int32_t* ids; size_t count; int32_t generics; } x5_city_visible_buildings;
int x5_city_visible_buildings_v1(void*, void*, uintptr_t, x5_city_visible_buildings*, x5_failure*);
void x5_city_visible_buildings_drop(void*);
int x5_city_building_label_v1(void*, void*, uintptr_t, int32_t, const char**, x5_failure*);
int x5_city_coordinate_v1(void*, void*, uintptr_t, uint8_t, int32_t*, x5_failure*);
#ifdef __cplusplus
}
#endif
