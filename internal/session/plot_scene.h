#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
enum {X5_P_YIELD=1,X5_P_FEATURE,X5_P_ROUTE,X5_P_RIVER,X5_P_FLAG};
enum {X5_P_ID=1,X5_P_TYPE,X5_P_HIDE,X5_P_HIDDEN,X5_P_ALPHA,X5_P_SCALE,
      X5_P_YIELD_ROW,X5_P_POSITION,X5_P_ERA,X5_P_CONNECTIONS};
void *x5_plot_create(uintptr_t,int,int);
int x5_plot_entity_position(uintptr_t,void*);
void x5_plot_drop(uintptr_t,void*,int);
void x5_plot_init(uintptr_t,void*,int,int,int,int,int);
int x5_plot_value(uintptr_t,void*,int,int,int,float);
typedef struct {float x,y,query_x,query_y,offset_y;} x5_plot_point;
int x5_plot_position_source(void*,void*,int,int,int,int,x5_plot_point*,x5_failure*);
int x5_map_update_center_unit(void*,void*,x5_failure*);
int x5_map_update_flags(void*,void*,x5_failure*);
int x5_graphics_flag(void*,void*,int,x5_failure*);
#ifdef __cplusplus
}
#endif
