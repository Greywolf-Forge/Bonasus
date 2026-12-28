#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
int x5_minimap_revealed_owners(void*,void*,int32_t*,size_t,x5_failure*);
int x5_minimap_clear_color(void*,void*,int32_t*,x5_failure*);
int x5_minimap_center(void *, void *, int *, x5_failure *);
int x5_minimap_geometry(void *, void *, int *, int *, float *, float *,
                        uint8_t *, size_t, x5_failure *);
int x5_minimap_extents_v1(void *, void *, int *, int *, int *, int *,
                          x5_failure *);
int x5_minimap_refresh_v1(void *, void *, x5_failure *);
void x5_minimap_color(uintptr_t, int, int, int, float, float, float, float,
                      float);
#ifdef __cplusplus
}
#endif
