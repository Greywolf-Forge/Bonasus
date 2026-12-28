// SPDX-License-Identifier: MIT
#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif

int x5_ambient_river(void *, void *, int, int, void **, int *, x5_failure *);
int x5_ambient_goody(void *, void *, uintptr_t, int *, x5_failure *);
int x5_ambient_city_visible(void *, void *, uintptr_t, int *, x5_failure *);
int x5_ambient_city_music(void *, void *, uintptr_t, int *, x5_failure *);
int x5_ambient_city_soundscape(void *, void *, uintptr_t, int *, x5_failure *);
int x5_ambient_plot_soundscape(void *, void *, float, float, int *, x5_failure *);

#ifdef __cplusplus
}
#endif
