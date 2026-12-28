#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  int32_t kind, direction_we, direction_ns, water, north, west;
} x5_relief_plot;
typedef struct {
  const char *file, *connect, *rotate, *delta, *border;
  int32_t texture;
} x5_relief_model;
typedef struct {
  void *owner;
  const x5_relief_plot *plots;
  const x5_relief_model *models;
  size_t nplots, nmodels;
  int32_t width, height, wrap_x, wrap_y, random, water, hires_option, cell_x,
      cell_y;
  float plot_size, z_scale, water_z_scale, hill_scale, peak_scale;
  const char *height_file, *sun_file;
} x5_relief_map;
int x5_relief_observe(void *, void *, x5_relief_map *, x5_failure *);
void x5_relief_drop(void *);
#ifdef __cplusplus
}
#endif
