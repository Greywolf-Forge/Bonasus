#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  int owner, id, plot, facing, ground, can_move, has_moved;
  uintptr_t sdk;
  size_t first, count;
  const char *type, *button;
  float color[4];
  int visual_owner, player_color, primary_color;
  int center, plot_fight, unit_fight, render_always, selection_index,
      selection_limit;
  int selection_head, below_water_cursor;
  float cursor_xy[2];
} x5_visible_unit;
typedef struct {
  int required;
  const char *tag, *nif, *shader, *kfm;
  float scale;
} x5_unit_figure;
typedef struct {
  void *storage;
  x5_visible_unit *units;
  x5_unit_figure *figures;
  size_t unit_count, figure_count;
  int selection_busy;
} x5_visible_figures;
int x5_observe_figures(void *, void *, void *selection, int team,
                       const int32_t *plot, size_t count, x5_visible_figures *,
                       x5_failure *);
typedef struct {
  const char *kfm, *nif;
  float scale, plot_size;
} x5_effect_art;
int x5_misc_effect(void *, void *, const char *, x5_effect_art *, x5_failure *);
void x5_drop_figures(void *);
#ifdef __cplusplus
}
#endif
