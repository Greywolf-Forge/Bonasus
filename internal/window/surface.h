#pragma once
#include "texture.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct x5_canvas_world x5_canvas_world;
typedef struct {
  float x, y, u, v, light;
} x5_world_vertex;
x5_canvas_world *x5_canvas_begin(x5_window *, void *, x5_win_error *);
int x5_canvas_batch(x5_canvas_world *, x5_texture *, const x5_world_vertex *,
                    size_t, const int32_t *, size_t, x5_win_error *);
int x5_canvas_colored_batch(x5_canvas_world *, x5_texture *, const x5_world_vertex *,
                            const float *, size_t, const int32_t *, size_t, x5_win_error *);
typedef struct {
  int left, right, up, down, page_up, page_down;
  int window_mode, focused, inside;
  float mouse[2], relative[2];
  int captured;
  int letters;
} x5_map_input;
int x5_map_mouse_release(x5_window *, void *, x5_win_error *);
int x5_map_input_read(x5_window *, void *, int, int, x5_map_input *, x5_win_error *);
int x5_shader_prepare(x5_shader *, x5_win_error *);
x5_shader *x5_shader_new(x5_window *,const char *,x5_win_error *);
void x5_shader_drop(x5_shader *);
int x5_canvas_bind_shader(x5_canvas_world *,x5_shader *,x5_win_error *);
int x5_canvas_tint(x5_canvas_world *, float,float,float,float, x5_win_error *);
int x5_canvas_clear(x5_canvas_world *,x5_win_error *);
int x5_canvas_end(x5_canvas_world *, x5_win_error *);
#ifdef __cplusplus
}
#endif
