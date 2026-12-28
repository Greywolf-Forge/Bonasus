// SPDX-License-Identifier: MIT
#pragma once
#include "window.h"

#ifdef __cplusplus
extern "C" {
#endif


typedef struct {
    int64_t epoch;
    int64_t engine_frame;
    int64_t status;
    int64_t reason;
    int raw_scene_clear_submitted;
    int scene_path_completed;
} x5_private_scene_frame_v1;


int x5_private_scene_camera_create_v1(x5_window *, void *viewport,
    uint64_t *camera_rid, x5_win_error *);


int x5_private_scene_camera_set_v1(x5_window *, uint64_t camera_rid, int enabled,
    const float view[12], const float projection[16], int orthogonal,
    const int32_t pixel_viewport[4], int *accepted, x5_win_error *);

int x5_private_scene_camera_free_v1(x5_window *, void *viewport,
    uint64_t camera_rid, int *released, x5_win_error *);

int x5_private_scene_raw_clear_v1(x5_window *, void *viewport, int enabled,
    const float rgba[4], x5_win_error *);
int x5_private_scene_raw_clear_state_v1(x5_window *, void *viewport,
    int *enabled, float rgba[4], x5_win_error *);
int x5_private_scene_observe_v1(x5_window *, void *viewport,
    x5_private_scene_frame_v1 *, x5_win_error *);
int x5_private_scene_draw_v1(x5_window *, void *viewport,
    x5_private_scene_frame_v1 *, x5_win_error *);
int x5_private_scene_disable_2d_v1(x5_window *, void *viewport,
    int disabled, x5_win_error *);

int x5_private_scene_size_v1(x5_window *, void *viewport,
    int32_t width, int32_t height, x5_win_error *);

#ifdef __cplusplus
}
#endif
