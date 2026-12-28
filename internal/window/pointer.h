#pragma once
#include "window.h"
#ifdef __cplusplus
extern "C" {
#endif
int x5_held_buttons(x5_window*,int*,x5_win_error*);
int x5_held_modifiers(x5_window*,int*,int*,int*,x5_win_error*);
int x5_refresh_cursor(x5_window*,x5_win_error*);
int x5_hover_control(x5_window*,void*,void**,x5_win_error*);
int x5_ground_hover(x5_window *,void*,int*,float*,x5_win_error*);
int x5_control_pointer(x5_window *, void *, uintptr_t, const char *, int motion, x5_win_error *);
int x5_control_local_pointer(x5_window*,void*,uintptr_t,x5_win_error*);
int x5_edit_keys_listen(x5_window*, void*, uintptr_t, int, x5_win_error*);
int x5_go_edit_key(uintptr_t, int);
int x5_minimap_pointer(x5_window*,void*,uintptr_t,uint64_t,x5_win_error*);
void x5_go_minimap_pointer(uintptr_t,uint64_t,float,float,int);
void x5_go_key_event(uintptr_t, int, int, float, float, int, int, int, int);
void x5_go_pointer_motion(uintptr_t, float, float, int, int, uint32_t);
void x5_go_pointer_event(uintptr_t, int, float, float, int, int, int, int, int);
#ifdef __cplusplus
}
#endif
