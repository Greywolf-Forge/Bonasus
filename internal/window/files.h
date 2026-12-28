#pragma once
#include "window.h"
#ifdef __cplusplus
extern "C" {
#endif
int x5_file_connect(x5_window *,void *,const char *,uintptr_t,int,x5_win_error *);
void x5_go_file_signal(uintptr_t,char *,size_t);
#ifdef __cplusplus
}
#endif
