#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
enum { X5_PLOT_VERIFY=1,X5_PLOT_READ,X5_PLOT_CHANGE,X5_PLOT_OFFSET };
typedef struct {int32_t buttons,rows; size_t count; uint8_t *selected;} x5_plot_list;
typedef struct {int32_t owner,id;} x5_plot_unit_id;
typedef struct {int32_t buttons,rows,visible;} x5_plot_metrics;
int x5_selected_plot_xy_v1(void*, void*, int32_t*, int32_t*, x5_failure*);
int x5_cycle_selected_plot(void*,void*,int,int*,int*,x5_failure*);
int x5_plot_list_metrics(void*,void*,int,x5_plot_metrics*,x5_failure*);
int x5_plot_list_cache(void*,void*,int,int,x5_plot_unit_id**,size_t*,x5_failure*);
int x5_plot_list_read(void*,void*,int,x5_plot_list*,x5_failure*);
int x5_plot_column(uintptr_t,int,int);
int x5_plot_dirty_bit(void);
typedef struct {int32_t x,y;} x5_founding_cell;
typedef struct {x5_founding_cell cells[9]; int count; float rgba[4];} x5_founding_cells;
int x5_founding_area(void*,void*,x5_founding_cells*,x5_failure*);
int x5_founding_layer(void);
#ifdef __cplusplus
}
#endif
