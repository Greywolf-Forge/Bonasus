#pragma once
#include "font.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    uint64_t font_id, rid;
    int64_t count, glyph;
    float advance_x, advance_y;
    int32_t present;
} x5_bound_font_glyph_row;
int x5_font_read_bound_glyph_row(x5_window *, x5_font *, uint32_t, int,
                               int64_t, x5_bound_font_glyph_row *, x5_win_error *);
#ifdef __cplusplus
}
#endif
