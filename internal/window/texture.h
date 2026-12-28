#pragma once
#include "window.h"
#ifdef __cplusplus
extern "C" {
#endif

typedef struct x5_texture x5_texture;
typedef struct x5_shader x5_shader;
x5_texture *x5_texture_dds(x5_window *, const uint8_t *, size_t, uint32_t, uint32_t, int32_t, int32_t,
                           x5_win_error *);


x5_texture *x5_texture_cube_v1(x5_window *, uint32_t size, int32_t format, int32_t mipmaps,
                               size_t face_bytes, const uint8_t *, const uint8_t *,
                               const uint8_t *, const uint8_t *, const uint8_t *,
                               const uint8_t *, x5_win_error *);
int x5_theme_icon(x5_window*,void*,const char*,x5_texture*,x5_win_error*);
int x5_texture_bind(x5_window *, void *control, x5_texture *, x5_win_error *);
typedef struct x5_rgba_surface x5_rgba_surface;
x5_rgba_surface *x5_rgba_begin(x5_window *, uint32_t, uint32_t, const uint8_t *, size_t, x5_win_error *);
int x5_rgba_update(x5_window *, x5_rgba_surface *, const uint8_t *, size_t, x5_win_error *);
int x5_rgba_bind(x5_window *, void *, x5_rgba_surface *, x5_win_error *);
void x5_rgba_end(x5_rgba_surface *);
int x5_texture_region(x5_window*,void*,x5_texture*,int,int,int,int,x5_win_error*);
int x5_panel_patch(x5_window*,void*,x5_texture*,int,int,int,int,x5_shader*,x5_win_error*);
int x5_panel_factor(x5_window*,void*,const float rgba[4],x5_win_error*);
int x5_canvas_blend(x5_window*,void*,int,x5_win_error*);
int x5_button_new_group(x5_window*,void*,x5_win_error*);
int x5_blank_button(x5_window*,void*,x5_win_error*);
int x5_popup_stylebox(x5_window*,void*,const char*,x5_texture*,const int32_t region[4],
    const int32_t content[4],const int32_t texture_margins[4],const float rgba[4],void**,x5_win_error*);
int x5_popup_stylebox_is(x5_window*,void*,const char*,void*,int*,x5_win_error*);
int x5_popup_item_has_icon(x5_window*,void*,int64_t,int*,x5_win_error*);

int x5_edit_content_box(x5_window*,void*,const int32_t margins[4],x5_win_error*);
int x5_button_content_box(x5_window*,void*,const int32_t margins[4],x5_win_error*);
int x5_button_window_focus(x5_window*,void*,int*,x5_win_error*);
int x5_polygon_triangle(x5_window*,void*,x5_texture*,const float*,const float*,x5_win_error*);
int x5_texture_info(x5_window*,x5_texture*,uint32_t*,uint32_t*,int32_t*,x5_win_error*);
int x5_texture_object_id(x5_window*,x5_texture*,uint64_t*,x5_win_error*);
int x5_texture_update(x5_window*,x5_texture*,const uint8_t*,size_t,uint32_t,uint32_t,int32_t,int32_t,x5_win_error*);

int x5_texture_create_empty(x5_window*,uint32_t,uint32_t,int32_t,int,x5_texture**,x5_win_error*);
void x5_texture_drop(x5_texture *);

int x5_rich_image(x5_window*, void* label, void* texture_rect, int size,x5_win_error*);
#ifdef __cplusplus
}
#endif
