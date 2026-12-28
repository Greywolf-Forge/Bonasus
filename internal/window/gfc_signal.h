#pragma once
#include "window.h"
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
int x5_scene_listen(x5_window*, void*, const char*, uintptr_t, uint64_t, int64_t, x5_win_error*);
int x5_scene_notice(x5_window*, void*, const char*, uintptr_t, x5_win_error*);
void x5_go_window_signal(uintptr_t,uint64_t,int64_t,int64_t);
#ifdef __cplusplus
}
#endif
