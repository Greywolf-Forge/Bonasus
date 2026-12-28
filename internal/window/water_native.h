// SPDX-License-Identifier: MIT
#pragma once
#include "unit_mesh.h"

#ifdef __cplusplus
extern "C" {
#endif
typedef struct x5_water_target x5_water_target;
x5_unit_mesh *x5_water_region_mesh_v1(x5_unit_program *, void *instance, x5_unit_mesh *peer,
        const float *xyz, const float *uv, const float *mouth, size_t vertices,
        const int32_t *indices, size_t count, x5_win_error *);
typedef struct {
    uint32_t max_texture_size;
    int cubemap, srgb_sampler_read, explicit_gamma_output;
    int scene_color_pair, clip_planes;
} x5_water_capabilities_v1;
typedef struct {
    uint64_t window, image, group, camera;
    uint32_t width, height;
    int ready, selected;
} x5_water_target_state_v1;


typedef struct {
    uint64_t instance, mesh, material, active, material_rid, shader;
    uint64_t sampled[2], expected[2];
} x5_water_consumer_v1;
int x5_water_read_consumer_v1(x5_window *, void *instance, void *material,
        x5_water_target *, x5_water_target *, x5_water_consumer_v1 *, x5_win_error *);
int x5_water_capabilities(x5_window *, x5_water_capabilities_v1 *, x5_win_error *);

int x5_water_target_create(x5_window *, uint32_t, x5_water_target **, x5_win_error *);
int x5_water_target_observe(x5_window *, x5_water_target *,
                           x5_water_target_state_v1 *, x5_win_error *);

x5_texture *x5_water_target_texture(x5_water_target *);
int x5_water_target_drop(x5_window *, x5_water_target *, int *freed, x5_win_error *);
#ifdef __cplusplus
}
#endif
