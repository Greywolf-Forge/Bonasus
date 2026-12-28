#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
enum { X5_FOG_PUSH = 1, X5_FOG_POP = 2, X5_FOG_APPLY = 3 };
int x5_fog_geometry(void *, void *, int *, int *, int *, int *, float *,
                    float *, x5_failure *);
int x5_fog_map_update(void *, void *, x5_failure *);
int x5_fog_source(uintptr_t, uint32_t, int);
int x5_fog_stack(uintptr_t, int, int, int *);
#ifdef __cplusplus
}
#endif
