#pragma once
#include "texture.h"
#ifdef __cplusplus
extern "C" {
#endif
int x5_file_tree_item(x5_window *,void *,void *,void **,x5_win_error *);
int x5_file_tree_bind(x5_window *,void *,const char *,uintptr_t,int,x5_win_error *);
int x5_file_tree_icon(x5_window *,void *,x5_texture *,x5_win_error *);
int x5_file_tree_row(x5_window *,void *,void *,float *,int *,x5_win_error *);
int x5_file_tree_empty_panel(x5_window *,void *,x5_win_error *);
void x5_go_tree_signal(uintptr_t,int,void *,int);
#ifdef __cplusplus
}
#endif
