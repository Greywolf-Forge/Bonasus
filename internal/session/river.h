#pragma once
#include "relief.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  int present, river_art;
  x5_relief_plot height;
  const char *flood_texture;
} x5_river_corner;
typedef struct {
  x5_river_corner corners[4];
  void *holder;
  float plot_x, plot_y, plot_size, z_bias;
} x5_river_view;
int x5_river_source(void *, void *, int, int, x5_river_view *, x5_failure *);
typedef struct {
  const char *base, *normal, *normal_medium, *flood, *mask;
} x5_river_material;
int x5_river_art(void *, void *, x5_river_material *, x5_failure *);
int x5_river_flood(uintptr_t, void *);
int x5_river_position(uintptr_t, void *);
int x5_river_rebuild(uintptr_t, int, int, int, int);
int x5_force_trees(uintptr_t, int, int);
#ifdef __cplusplus
}
#endif
