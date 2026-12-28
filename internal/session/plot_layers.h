#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
enum x5_plot_mark_op { X5_MARK_ADD,X5_MARK_CLEAR,X5_BORDER_FILL,X5_BORDER_CLEAR };
int x5_update_founding(uintptr_t);
int x5_plot_manager_live(void*,void*);
int x5_misc_path_v1(void*, void*, const char*, const char**, x5_failure*);
int x5_plot_mark(uintptr_t,int,int,int,int,int,float,float,float,float);
#ifdef __cplusplus
}
#endif
