#pragma once
#include "scene.h"
#ifdef __cplusplus
extern "C" {
#endif


enum {
    X5_MOUSE_MOVE=2, X5_LEFT_UP=3, X5_INPUT_BOUNDARY=6,
    X5_RIGHT_UP=8, X5_RIGHT_DOWN=9, X5_LEFT_DOWN=10,
    X5_MIDDLE_DOWN=11, X5_MIDDLE_UP=12, X5_WHEEL_UP=13, X5_WHEEL_DOWN=14
};
int x5_control_pointer_listen(x5_window*,void*,int,uintptr_t,x5_win_error*);
int x5_slider_empty_icons(x5_window*,void*,x5_win_error*);
int x5_tab_pointer_listen(x5_window*,void*,uintptr_t,x5_win_error*);
int x5_go_control_pointer(uintptr_t,void*,int,float,float,int,int,int,int,int);
int x5_go_control_key(uintptr_t,int,int,int,int,int);
#ifdef __cplusplus
}
#endif
