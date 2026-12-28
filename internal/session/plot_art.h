#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  const char *nif, *shader_nif, *kfm;
  float art_scale, global_scale;
  int goody, riverside;
} x5_plot_asset;
int x5_plot_light_v1(void*,void*,const char**,x5_failure*);
enum { X5_PLOT_CROSSING, X5_PLOT_NEIGHBOR_IMPROVEMENT, X5_PLOT_CLOCKWISE };
int x5_plot_river_size_v1(void *, void *, float *, x5_failure *);
int x5_plot_river_fact_v1(void *, void *, uintptr_t, int, int, int *,
                          x5_failure *);
int x5_plot_revealed_v1(void*,void*,uintptr_t,int*,x5_failure*);
int x5_plot_is_water_v1(void *, void *, uintptr_t, int *, x5_failure *);
int x5_plot_bonus_art_tag_v1(void *, void *, int, const char **, x5_failure *);
int x5_plot_consume_dirty_v1(void*,void*,uintptr_t,x5_failure*);
int x5_plot_asset_v1(void *, void *, int, int, x5_plot_asset *, x5_failure *);
int x5_plot_fallback_info_v1(void *, void *, int, int, uintptr_t *, x5_failure *);
int x5_plot_fallback_goody_v1(void *, void *, int, int *, x5_failure *);
int x5_plot_fallback_art_v1(void *, void *, int, uintptr_t, x5_plot_asset *, x5_failure *);
int x5_plot_fallback_riverside_v1(void *, void *, uintptr_t, int *, x5_failure *);
#ifdef __cplusplus
}
#endif
