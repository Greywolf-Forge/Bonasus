#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif


typedef struct {
    const char *map, *model;
    int32_t climates, decals, gloss, sizes;
} x5_picker_info_v1;
typedef struct {
    const char *climate, *decal, *gloss;
    float scale;
} x5_picker_assets_v1;
int x5_picker_count_v1(void *, void *, int32_t *, x5_failure *);
int x5_picker_row_v1(void *, void *, int32_t, x5_picker_info_v1 *, x5_failure *);
int x5_picker_selection_v1(void *, void *, int32_t, int32_t, int32_t, int32_t,
                           x5_picker_assets_v1 *, x5_failure *);
#ifdef __cplusplus
}
#endif
