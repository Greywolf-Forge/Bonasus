#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
	int32_t world_width,world_height,cell_width,cell_height;
	int32_t grid_width,grid_height,latitude_top,latitude_bottom;
	int32_t wrap_x,wrap_y,plots,areas,land,assigned,stale;
} x5_layout;
int x5_layout_source_v1(void *,void *,x5_layout *,x5_failure *);
int x5_layout_observe_v1(void *,void *,x5_layout *,x5_failure *);
int x5_layout_start_v1(void *,void *,int,x5_layout *,x5_failure *);
#ifdef __cplusplus
}
#endif
