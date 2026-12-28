#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
class CvWString;
CvWString x5_sdk_map_name(void *, void *);
extern "C" {
#endif
typedef struct {
  int32_t plots, plot_kinds, terrain_kinds, areas, land;
  uint32_t seed;
} x5_generation;
typedef struct {
  int32_t plot, terrain, area, feature, bonus, improvement, rivers;
} x5_tile;
int x5_generation_bounds_v1(void *, void *, x5_generation *, x5_failure *);
int x5_generator_open_v1(void *, void *, void **, x5_generation *,
                         x5_failure *);
int x5_generator_generate_v1(void *, void *, void *, int, x5_failure *);
int x5_generator_snapshot_v1(void *, void *, void *, x5_tile *, size_t,
                             x5_generation *, x5_failure *);
int x5_generator_close_v1(void *, void *, void *, x5_failure *);
#ifdef __cplusplus
}
#endif
