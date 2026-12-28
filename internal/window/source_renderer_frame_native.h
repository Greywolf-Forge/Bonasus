// SPDX-License-Identifier: MIT
#pragma once
#include "private_image_native.h"
#include "source_early_frame_native.h"



enum {
    X5_DISPLAY_UNKNOWN = 0, X5_DISPLAY_GLX = 1, X5_DISPLAY_EGL = 2,
    X5_DISPLAY_VULKAN = 3, X5_DISPLAY_WGL = 4,
#ifdef _WIN32
    X5_DISPLAY_GL_SWAP = X5_DISPLAY_WGL
#else
    X5_DISPLAY_GL_SWAP = X5_DISPLAY_EGL
#endif
};
static inline int x5_source_display_backend_valid(int64_t backend) {
    return backend == X5_DISPLAY_UNKNOWN || backend == X5_DISPLAY_VULKAN ||
#ifndef _WIN32
           backend == X5_DISPLAY_GLX ||
#endif
           backend == X5_DISPLAY_GL_SWAP;
}

#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    uint64_t window, render_target, texture;
    int64_t window_id, render_thread, gl_context;
    uint32_t width, height;
    int backend;
} x5_source_render_identity_v1;
typedef struct {
    int matches, recording_open, draw_list, compute_list, raytracing_list, color_permit;
    int geometry_permit, frame_submission_failed, rejected_frame_drained;
    int64_t device, driver, active_token, recording_serial, frame_slot, frames_drawn, command_buffer, pinned_resources;
    int frame_hold_known, frame_hold_matches;
    int64_t frame_hold_token, frame_hold_pins, command_frame_hold;
} x5_source_render_rd_v1;
typedef struct {
    int called, known, completed;
    x5_source_render_identity_v1 identity;
    int64_t token, nonce, pinned_resources, frame_id;
    uint64_t consumer;
    int active, closed, begin_completed, end_called, end_completed;
    int context_matches, command_permit_active;
    uint64_t selected_group, selected_image, selected_render_target;
    x5_source_render_rd_v1 rd;
} x5_source_render_scope_v1;

typedef struct {
    int64_t token, window_id, backend, failure;
    uint64_t window, target;
    int blit, submitted, fence_submitted, swap_called, present_accepted, previous_present, suboptimal;
} x5_source_normal_display_v1;
typedef struct {
    int available, known, registered, active, callback_called, callback_returned, callback_error_known, physical_released, ordinary_entered, ordinary_returned, end_called, end_returned, end_error_known, frame_end_called, frame_end_returned, cleanup_pending, cleanup_called, cleanup_returned, display_known;
    int64_t phase, error, callback_error, token, nonce, window_id, render_thread, gl_context, recording_serial, end_error, cleanup_error;
    int terminal_called, terminal_returned, terminal_drained;
    int64_t terminal_error;
    uint64_t window, render_target, texture;
    x5_source_render_rd_v1 recording_before, recording_after;
    x5_source_normal_display_v1 display;
    int64_t version, begin_error;
    int begin_called, begin_returned, begin_error_known;
    int cleanup_after_frame_end, cleanup_gl_called, cleanup_gl_returned;
    x5_source_early_frame_v2 early;
} x5_source_normal_frame_v1;

typedef struct {
    int available, known, backend_ready, physical_scope_active;
    x5_source_render_identity_v1 identity;
    int64_t token, nonce;
    uint64_t selected_group, selected_image, selected_render_target;
    x5_source_render_rd_v1 rd;
    x5_source_render_scope_v1 last_closed;
    x5_source_normal_frame_v1 normal;
} x5_source_render_window_v1;
typedef struct {
    int called, known, completed;
    x5_private_image_color_prefix_v1 prefix;
    int64_t token, nonce;
    int scope_matches, command_finished;
} x5_source_render_color_v1;
typedef struct {
    int called, known, completed;
    int64_t token, nonce;
    int end_called, end_completed, scope_matches;
} x5_source_render_group_end_v1;
int x5_source_render_window_v1_read(x5_window*,x5_source_render_window_v1*,x5_win_error*);
int x5_source_render_scope_v1_call(x5_window*,int,int64_t,x5_source_render_scope_v1*,x5_win_error*);
int x5_source_render_color_v1_begin(x5_window*,int64_t,uint64_t,uint64_t,uint32_t,x5_source_render_color_v1*,x5_win_error*);
int x5_source_render_group_v1_end(x5_window*,int64_t,uint64_t,x5_source_render_group_end_v1*,x5_win_error*);
int x5_source_normal_callback_v1_set(x5_window*,uintptr_t,int*,x5_win_error*);
int x5_source_normal_cleanup_v1(x5_window*,x5_win_error*);
int x5_source_normal_callback_v2_set(x5_window*,uintptr_t,int*,x5_win_error*);
int x5_source_early_frame_v2_acquire(x5_window*,uint64_t,int64_t,x5_source_early_frame_v2*,x5_win_error*);
void x5_source_early_frame_v2_release(x5_source_early_frame_v2*);
void x5_source_render_window_v1_release(x5_source_render_window_v1*);
int64_t x5_go_window_source_normal(uintptr_t,int64_t);
#ifdef __cplusplus
}
#endif
