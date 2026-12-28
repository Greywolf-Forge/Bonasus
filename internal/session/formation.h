#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  float x, y, radius, facing, variance;
} x5_form_entry;
typedef struct {
  const char *type;
  const int *events;
  size_t event_count;
  const x5_form_entry *entries;
  size_t entry_count;
} x5_form_row;
typedef struct {
  void *owner;
  const x5_form_row *rows;
  size_t count;
} x5_form_catalog;
typedef struct {
  int x, y, index, count, limit, group_index;
  float xw, yw, zw, plot_size, south, facing, spacing;
} x5_placement;
typedef struct {
  int owner, id, after_damage, group_size, single, idle_event;
  x5_placement place;
  const char *formation;
  void *storage;
  const int *required;
  size_t group_count;
  int initial_sequence, combat_timer, has_combat_unit;
  float animation_speed;
  int move_sequences[3];
} x5_unit_layout;
typedef struct {
  int owner, id, x, y, style, size, population, found_time;
  float xw, yw, zw;
} x5_city_layout;
int x5_form_catalog_v1(void *, void *, x5_form_catalog *, x5_failure *);
void x5_form_catalog_drop(void *);
int x5_unit_layout_v1(void *, void *, uintptr_t, x5_unit_layout *,
                      x5_failure *);
int x5_unit_place_at(void *, void *, uintptr_t, int, int, x5_placement *,
                     x5_failure *);
void x5_unit_layout_drop(void *);
int x5_city_layout_v1(void *, void *, uintptr_t, x5_city_layout *,
                      x5_failure *);
int x5_layout_draw_v1(void *, void *, float *, size_t, x5_failure *);
#ifdef __cplusplus
}
#endif
