#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
enum { X5_FLAG_POSITION = 1, X5_FLAG_UNITS, X5_FLAG_ERA, X5_FLAG_VISIBLE };
void *x5_world_flag_create(uintptr_t, int);
void x5_world_flag_drop(uintptr_t, void *);
int x5_world_flag_player(uintptr_t, void *);
void *x5_world_flag_plot(uintptr_t, void *);
void x5_world_flag_change(uintptr_t, void *, int, void *, int);
typedef struct {
  int x, y;
  float point_x, point_y, size, dx, dy;
} x5_flag_position;
typedef struct {
  void *unit;
  int selected;
} x5_flag_unit;
typedef struct {
  x5_flag_unit *units;
  size_t count;
  int team, first_owner, badge;
} x5_flag_order;
int x5_get_flag_position(void *, void *, void *, int, x5_flag_position *,
                         x5_failure *);
enum {
  X5_FLAG_UNIT_TEAM,
  X5_FLAG_UNIT_WAITING,
  X5_FLAG_UNIT_CAN_MOVE,
  X5_FLAG_UNIT_MOVED
};
int x5_flag_plot_fighting(void *, void *, void *, int *, x5_failure *);
int x5_flag_hover_unit_matches(void *, void *, void *, void *, int, int *, x5_failure *);
int x5_flag_active_visible(void *, void *, void *, int, int *, x5_failure *);
int x5_flag_unit_get(void *, void *, void *, int, int *, x5_failure *);
int x5_get_flag_units(void *, void *, void *, int, x5_flag_order *, x5_failure *);
int x5_map_has_flag_plot(void *, void *, void *, int, int, int *, x5_failure *);
typedef struct {
  void *plot, *handle;
  int visible, fighting;
} x5_flag_visibility;
int x5_read_flag_visibility(void *, void *, x5_flag_visibility *, size_t,
                            x5_failure *);
#ifdef __cplusplus
}
#endif
