// SPDX-License-Identifier: MIT
#pragma once
#include "texture.h"
#include "private_scene_native.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    uint64_t image, render_target, camera, scenario, window_viewport;
    uint32_t width, height;
    int ready, unorm8, selected;
    int64_t normal_mode;
    x5_private_scene_frame_v1 frame;
} x5_private_image_group_state_v1;

typedef struct {
    int begin_called, binding_known, binding_acquired;
    int color_known, color_clear_called, color_clear_result;
} x5_private_image_color_prefix_v1;
int x5_private_image_group_begin_color_v1(x5_window*,void*,uint64_t,x5_texture*,uint32_t,
        x5_private_image_color_prefix_v1*,x5_win_error*);
int x5_private_image_pixels_v1(x5_window*,x5_texture*,uint32_t,uint32_t,uint8_t*,size_t,int32_t*,x5_win_error*);
int x5_private_image_npot_limit_v1(x5_window*,uint32_t*,x5_win_error*);
int x5_private_image_format_v1(x5_window*,int32_t*,x5_win_error*);
int x5_private_image_group_create_v1(x5_window*,x5_texture*,uint64_t*,x5_win_error*);
int x5_private_image_group_observe_v1(x5_window*,uint64_t,x5_private_image_group_state_v1*,x5_win_error*);
int x5_private_image_group_draw_v1(x5_window*,uint64_t,const float[4],x5_private_scene_frame_v1*,x5_win_error*);
int x5_private_image_group_scope_v1(x5_window*,uint64_t,int,const float[4],int*,x5_win_error*);
int x5_private_image_group_free_v1(x5_window*,uint64_t,int*,x5_win_error*);
int x5_private_image_group_target_v1(x5_window*,uint64_t,void*,x5_win_error*);
int x5_private_image_group_commit_v1(x5_window*,void*,void*,x5_win_error*);
int x5_private_image_group_target_validate_v1(x5_window*,uint64_t,void*,x5_win_error*);

#ifdef __cplusplus
}
#endif
