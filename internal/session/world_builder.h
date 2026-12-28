#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
enum x5_builder_action { X5_WB_SET_ADVANCED,X5_WB_TOGGLE };
enum x5_builder_sdk {X5_WB_COLOR_PLOTS,X5_WB_DEBUG_CACHE,X5_WB_CAN_OPEN,X5_WB_DEBUG_GET,X5_WB_DEBUG_TOGGLE,X5_WB_EXIT_MESSAGE,X5_WB_BLOCKADED_PLOTS};
int x5_builder(uintptr_t,int,int);
int x5_builder_sdk_v1(void*,void*,int,int*,x5_failure*);
int x5_highlight_plot_v1(void*,void*,void**,int*,float*,x5_failure*);
#ifdef __cplusplus
}
#endif
