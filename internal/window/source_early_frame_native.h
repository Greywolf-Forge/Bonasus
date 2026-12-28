// SPDX-License-Identifier: MIT
#pragma once
#include <stddef.h>
#include <stdint.h>


typedef struct {
    uint64_t viewport, parent, render_target, texture;
    uint64_t rd_linear, rd_srgb, rd_color, rd_msaa, gl_texture;
    int64_t window_id;
    int32_t width, height;
} x5_source_early_view_v2;
typedef struct {
    int called, known, completed, context_matches, acquired, released, release_called;
    int callback_v2, command_admission_attempted;
    uint64_t window, consumer;
    int64_t frame_id, nonce, release_error, acquire_recording_serial, command_token;
    int64_t window_id, render_thread, gl_context, rd_device, rd_driver, error;
    int32_t native_width, native_height;
    size_t chain_count;
    x5_source_early_view_v2 *chain;
} x5_source_early_frame_v2;
