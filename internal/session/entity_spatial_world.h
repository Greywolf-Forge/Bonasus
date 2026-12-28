#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    uint32_t width, height;
    float plot_size;
} x5_entity_spatial_map;
int x5_entity_spatial_map_v1(void *, void *, x5_entity_spatial_map *, x5_failure *);
#ifdef __cplusplus
}
#endif
