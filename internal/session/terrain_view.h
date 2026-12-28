#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  int32_t kind, terrain, water, lake, river_mask, north_river, west_river;
} x5_surface_plot;
typedef struct {
  int32_t slot, rotation;
} x5_surface_variant;
typedef struct {
  size_t first, count;
} x5_surface_list;
typedef struct {
  const char *type, *tag, *base_texture, *grid_texture, *detail;
  int32_t order, alpha;
  x5_surface_list blends[15];
} x5_surface_material;
typedef struct {
  void *owner;
  const x5_surface_plot *plots;
  const x5_surface_material *materials;
  const x5_surface_variant *variants;
  size_t plot_count, material_count, variant_count;
  int32_t nominal_vertices_x, nominal_vertices_y;
  int32_t render_water;
  const char *water_base, *water_coast;
  float water_scale, water_u, water_v, water_alpha;
} x5_surface_data;
int x5_surface_observe(void *, void *, int32_t, int32_t, x5_surface_data *,
                       x5_failure *);
void x5_surface_drop(void *);
typedef struct {
  size_t count;
  const char *texture;
  float z, alpha, close_alpha, scale_u, scale_v, rate_u, rate_v;
  int32_t visible, ground, fog;
} x5_terrain_plane_info;
int x5_terrain_plane_v1(void *, void *, int32_t, x5_terrain_plane_info *,
                        x5_failure *);
typedef struct {
  float u, v, scale, alpha;
} x5_water_plane_sample_v1;
int x5_water_plane_read_v1(void *, void *, size_t, int32_t,
                           x5_water_plane_sample_v1 *, x5_failure *);
#ifdef __cplusplus
}
#endif
