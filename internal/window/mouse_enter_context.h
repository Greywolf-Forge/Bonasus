#pragma once
#include "window.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    uint64_t receiver_id;
    float viewport[2], local[2];
    int available, origin;
} x5_mouse_enter_context;
int x5_control_enter_context(x5_window*,void*,uint64_t,x5_mouse_enter_context*,x5_win_error*);
#ifdef __cplusplus
}
#endif
