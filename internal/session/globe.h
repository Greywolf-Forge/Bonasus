#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
int x5_map_grid(uintptr_t, int);
int x5_map_resources(uintptr_t, int);
int x5_map_unit_layer(uintptr_t);
int x5_toggle_globe(uintptr_t);
int x5_globe_up(uintptr_t);
int x5_globe_colors(uintptr_t, float *, size_t);
int x5_globe_indicators_v1(void *, void *, int, int, uintptr_t, float *,
                           x5_failure *);
int x5_globe_indicator(uintptr_t, float, float, float, float, float, int,
                       char *, x5_wide *, size_t);




typedef struct x5_globe_layer_owner x5_globe_layer_owner;
typedef struct {
  x5_globe_layer_owner *owner;
  const float *colors;
  size_t color_count;
  size_t indicator_count;
} x5_globe_layer_result;
int x5_globe_layer_result_v1(void *, void *, int, int, x5_globe_layer_result *,
                            x5_failure *);
int x5_globe_result_indicators_v1(void *,void *,x5_globe_layer_owner *,uintptr_t,float *,x5_failure *);
void x5_globe_layer_result_drop_v1(x5_globe_layer_owner *);
int x5_globe_num_plots_v1(void *, void *, int *, x5_failure *);
int x5_globe_plot_xy_v1(void *, void *, int, int *, int *, x5_failure *);
int x5_globe_layers_v1(void *, void *, uintptr_t, x5_failure *);
void x5_globe_layer(uintptr_t, int, int, char *, char *, char *, int, int);
#ifdef __cplusplus
}
#endif
