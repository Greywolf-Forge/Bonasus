#pragma once
#include <stddef.h>
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct x5_window x5_window;
#ifdef _WIN32
typedef uintptr_t x5_library_file;
#else
typedef int x5_library_file;
#endif
typedef struct {
    char text[512];
} x5_win_error;
typedef struct {
    int x, y, w, h;
} x5_box;
typedef struct {
    int w, h;
} x5_mode;
typedef struct {
    char *name;
    x5_box box;
    x5_box work_area;
    int cloned, primary;
    x5_mode *modes;
    size_t count;
} x5_output;
typedef struct {
    x5_box client;
    x5_output *outputs;
    size_t count;
} x5_inventory;
enum { X5_RENDERER_COMPATIBILITY = 0, X5_RENDERER_FORWARD_PLUS = 1 };
typedef struct {
    int backend;
    char method[32], driver[32], adapter[256];
} x5_renderer_identity;
x5_window *x5_window_open_v3(x5_library_file fd, const char *project, int width, int height, int fullscreen, int backend, x5_win_error *);
void x5_window_keep_spatial_shaders(x5_window *);
int x5_window_renderer_identity_v1(x5_window *, x5_renderer_identity *, x5_win_error *);
int x5_window_user_data_dir(x5_window *, char *, size_t, x5_win_error *);
x5_window *x5_window_open_v2(x5_library_file fd, const char *project, int width, int height, int fullscreen, x5_win_error *);
typedef struct {
    int64_t drawn, vsync;
    uint64_t variant_calls, variant_ns;
    double cpu_ms, gpu_ms;
    uint64_t last_render_objects, last_render_primitives, last_render_draw_calls;
    uint64_t tracked_texture_incl_renderbuffer_bytes, tracked_buffer_bytes, tracked_total_bytes;
    uint64_t pipeline_canvas, pipeline_mesh, pipeline_surface, pipeline_draw, pipeline_specialization;
} x5_frame_sample;
int x5_frame_timing(x5_window *, int mode, x5_frame_sample *out, x5_win_error *);
int x5_window_set_vsync_mode_v1(x5_window *, int64_t window_id, int64_t mode,
                              int64_t *before, int64_t *after, x5_win_error *);
int x5_window_poll_input_v1(x5_window *, x5_win_error *);
int x5_window_step_v1(x5_window *, int *stop, x5_win_error *);
int x5_window_draw_progress_v1(x5_window *, uint64_t *begun, uint64_t *completed, x5_win_error *);
int x5_window_before_draw_v1(x5_window *, uintptr_t listener, x5_win_error *);
int x5_window_on_render_thread_v1(x5_window *, int *on_render_thread, x5_win_error *);
void x5_go_window_before_draw(uintptr_t listener, uint64_t begun, uint64_t completed);
int x5_window_color_v1(x5_window *, float red, float green, float blue, x5_win_error *);
int x5_window_inventory_v1(x5_window *, x5_inventory *, x5_win_error *);
void x5_window_inventory_free_v1(x5_inventory *);
typedef struct {
    int max;
    int *color, *depth;
    size_t colors, depths;
} x5_samples;
int x5_window_shader_caps(x5_window*,int*,int*,x5_win_error*);
int x5_window_samples_v1(x5_window *, x5_samples *, x5_win_error *);
void x5_window_samples_free_v1(x5_samples *);
int x5_window_renderer_v1(x5_window *, char **, x5_win_error *);
int x5_window_pixel_v1(x5_window *, uint32_t *, x5_win_error *);
int x5_window_close_v1(x5_window *, x5_win_error *);
#ifdef __cplusplus
}
#endif
