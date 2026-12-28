#pragma once
#include "texture.h"
#ifdef __cplusplus
extern "C" {
#endif

typedef struct x5_edit_caret_snapshot {
    int64_t serial, skin_revision, current_skin_revision, scalar_index;
    uint64_t skin_id, current_skin_id;
    uint8_t available, eligible, has_rect, skin_draw_called;
    uint8_t phase_on, caret_allowed, drag_force, using_placeholder;
    float native_rect[4], skin_rect[4];
    char reason[64];
} x5_edit_caret_snapshot;


int x5_edit_caret_bind(x5_window *, void *, x5_texture *, const int32_t region[4],
    const int32_t margins[4], const float rgba[4], const int32_t size[2],
    const int32_t offset[2], const int32_t extent[4], uint64_t *, x5_win_error *);
int x5_edit_caret_read(x5_window *, void *, x5_edit_caret_snapshot *, x5_win_error *);
#ifdef __cplusplus
}
#endif
