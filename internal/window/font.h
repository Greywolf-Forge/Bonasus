#pragma once
#include "window.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct x5_font x5_font;
int x5_font_file(x5_window *, const uint8_t *, size_t, const char *, const char *, int, x5_font **, int *,
                 x5_win_error *);
typedef struct {
    int32_t code, x, y, width, height, advance, page;
    float left, top;
} x5_font_cell;
typedef struct { const uint8_t *pixels; int width, height; } x5_bitmap_page;
typedef enum { X5_CAPTION_BITMAP, X5_GAME_SYMBOLS } x5_bitmap_role;
x5_font *x5_bitmap_font(x5_window *, x5_font *, x5_bitmap_role, int, int, int, const x5_bitmap_page *, size_t,
                        const x5_font_cell *, size_t, uint64_t *, x5_win_error *);
typedef struct {
    int advance, left, width, gray_left, gray_width, mapped, advance_integer;
    const uint8_t *gray;
} x5_outline_glyph;
typedef struct x5_outline_batch x5_outline_batch;
enum { X5_FONT_EMBOLDEN = 1, X5_FONT_MONO = 2, X5_FONT_OBLIQUE = 4 };
x5_outline_batch *x5_font_outlines(x5_window *, const uint8_t *, size_t, int, int, int, int, int,
                                   const uint32_t *, size_t, const x5_outline_glyph **, int *, x5_win_error *);
void x5_outlines_drop(x5_outline_batch *);
int x5_font_advances(x5_window *, const uint8_t *, size_t, int, int, const uint32_t *, size_t, int32_t *, x5_win_error *);
int x5_font_line_metrics(x5_window *, x5_font *, int, int, int, x5_win_error *);


typedef struct {
    uint64_t font_id;
    float width, height;
    int32_t present;
} x5_font_char_metric;
int x5_font_read_char_metric(x5_window *, x5_font *, uint32_t, int,
                            x5_font_char_metric *, x5_win_error *);
x5_font *x5_font_variation(x5_window *, x5_font *, int, x5_win_error *);
void *x5_font_ref(x5_window *, x5_font *);
void x5_font_drop(x5_font *);
#ifdef __cplusplus
}
#endif
