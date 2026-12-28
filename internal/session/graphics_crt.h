// SPDX-License-Identifier: MIT
#pragma once
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif

#define X5_CITY_EFFECT_GETTER "_ZN6CvCity17getVisibleEffectsE14ZoomLevelTypesRSt6vectorIPKcSaIS3_EE"


enum { X5_CRT_IDLE, X5_CRT_SEEDED, X5_CRT_DRAWN, X5_CRT_INVALID };
typedef struct {
	uintptr_t token, getter, end_pc;
	uint32_t seed;
	unsigned phase;
} x5_crt_scope;
int x5_crt_bound(void *module, void *base);
int x5_crt_enter(x5_crt_scope *scope, void *base, uintptr_t token);
int x5_crt_leave(x5_crt_scope *scope);
uint16_t x5_city_crt_seed_draw(uintptr_t token, uint32_t seed);
#ifdef __cplusplus
}
#endif
