#pragma once
#include "window.h"
#ifdef __cplusplus
extern "C" {
#endif

typedef struct {
    int kind;
    int64_t number;
    float x, y, z, w;
    double real;
    const char *text;
    size_t length;
    void *node;
} x5_scene_arg;
typedef struct { void *material; int packed; } x5_normal_target;
int x5_scene_normal_rows(x5_window *,const x5_normal_target *,size_t,const float *,int,x5_win_error *);
enum { X5_SCENE_INT, X5_SCENE_BOOL, X5_SCENE_REAL, X5_SCENE_TEXT, X5_SCENE_VEC2, X5_SCENE_NODE, X5_SCENE_VEC3, X5_SCENE_COLOR, X5_SCENE_VEC4 };
int x5_scene_copy_property(x5_window*,void* source,const char* getter,void* dest,const char* setter,x5_win_error*);
int x5_scene_make(x5_window *, const char *class_name, void **out, x5_win_error *);
int x5_scene_parent(x5_window *, void **out, x5_win_error *);
int x5_scene_borrow_node(x5_window *, void *, const char *getter, void **out, x5_win_error *);
int x5_scene_borrow_nullable_node(x5_window *, void *, const char *getter, void **out, x5_win_error *);
int x5_scene_focus_owner(x5_window *, void *, void **out, x5_win_error *);
int x5_scene_object_by_id(x5_window *, uint64_t, void **, x5_win_error *);
int x5_scene_node_parent(x5_window *, void *, void **, x5_win_error *);


int x5_scene_check_edges(x5_window *, const uint64_t *edges, size_t count, int64_t *failed, x5_win_error *);
int x5_scene_borrow_child(x5_window *, void *, int64_t index, void **out, x5_win_error *);
int x5_scene_borrow_internal_child(x5_window *, void *, int64_t index, void **out, x5_win_error *);

int x5_scene_real(x5_window *, void *, const char *getter, double *out, x5_win_error *);
int x5_scene_vec2(x5_window *, void *, const char *getter, float out_xy[2], x5_win_error *);
int x5_scene_stylebox_margins(x5_window *, void *control, const char *style_name, float margins[4], x5_win_error *);
int x5_scene_clone_stylebox_margins(x5_window *, void *control, const char *style_name,
                                  unsigned side_mask, const float margins[4], x5_win_error *);
int x5_scene_text(x5_window *, void *, char **out, size_t *length, x5_win_error *);
int x5_scene_theme_color(x5_window *, void *, const char *name, float *rgba, x5_win_error *);
int x5_scene_call(x5_window *, void *node, const char *method, size_t buffer_size, const x5_scene_arg *, size_t count,
                  int64_t *integer, x5_win_error *);
int x5_rich_tooltip_at(x5_window*,void*,float,float,char**,size_t*,x5_win_error*);
int x5_scene_shader_vec3(x5_window *, void *material, const char *name, size_t length, float *xyz, x5_win_error *);
int x5_scene_shader_real(x5_window *, void *material, const char *name, size_t length, double *value, x5_win_error *);

int x5_scene_shader_object_id(x5_window *, void *material, const char *name, size_t length, uint64_t *object_id, x5_win_error *);
int x5_scene_active_material_id(x5_window *, void *instance, int64_t surface, uint64_t *object_id, x5_win_error *);
int x5_scene_camera_project(x5_window *, void *camera, const float *xyz, float *xy, x5_win_error *);
int x5_control_connect(x5_window *, void *, const char *, void *, const char *, x5_win_error *);
int x5_control_mouse(x5_window *, void *, float *, x5_win_error *);
int x5_control_rect(x5_window*, void*, float*, x5_win_error*);
void x5_scene_destroy(x5_window *, void *);
int x5_window_capture(x5_window *, unsigned char **rgba, int *w, int *h, x5_win_error *);
#ifdef __cplusplus
}
#endif
