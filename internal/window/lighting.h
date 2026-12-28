#pragma once
#include "surface.h"
#ifdef __cplusplus
extern "C" {
#endif
int x5_canvas_draw_index(x5_canvas_world *, int32_t, x5_win_error *);
int x5_canvas_trilinear(x5_canvas_world *, x5_win_error *);
typedef struct x5_canvas_material x5_canvas_material;
int x5_canvas_number_uniform(x5_canvas_world *, const char *, double,
                             x5_win_error *);
int x5_canvas_texture_uniform(x5_canvas_world *, const char *, x5_texture *,
                              x5_win_error *);
x5_canvas_material *x5_canvas_retain_material(x5_canvas_world *,
                                              x5_win_error *);
int x5_canvas_use_material(x5_canvas_world *, x5_canvas_material *,
                           x5_win_error *);
void x5_canvas_material_drop(x5_canvas_material *);
#ifdef __cplusplus
}
#endif
