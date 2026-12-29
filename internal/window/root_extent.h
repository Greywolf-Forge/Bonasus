#pragma once
#include "window.h"
#ifdef __cplusplus
extern "C" {
#endif

typedef struct {
    int32_t mapped, visible_root;
    int64_t world_texture[2];
    int32_t x11[2], display[2], root[2], content[2];
    int64_t texture[2], window_id, texture_id, window_mode;
    int64_t content_scale_mode, content_scale_aspect, content_scale_stretch;
    float content_scale_factor;
    float visible[4], transform[6];
} x5_root_extent;


int x5_window_viewable(x5_window *, int *mapped, x5_win_error *);
int x5_window_fit_area(x5_window *, int32_t width, int32_t height, x5_box *usable, int32_t frame_extents[4], int32_t client_pos[2], x5_win_error *);
int x5_root_input_enabled(x5_window *, int enabled, x5_win_error *);
int x5_root_request_extent(x5_window *, int32_t width, int32_t height, x5_win_error *);
int x5_root_request_viewport_extent(x5_window *, int32_t content_w, int32_t content_h,
                                    int resize_window, int32_t win_w, int32_t win_h,
                                    int move_window, int32_t win_x, int32_t win_y,
                                    int32_t min_w, int32_t min_h, x5_win_error *);
int x5_root_observe_extent(x5_window *, void *world_viewport, x5_root_extent *, x5_win_error *);

#ifdef __cplusplus
}
#endif
