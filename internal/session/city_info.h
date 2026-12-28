#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  const x5_wide *data;
  size_t count;
} x5_city_text;
typedef struct {
  float r, g, b, a;
} x5_bar_color;
typedef struct {
  const x5_bar_color *palette;
  size_t colors;
  const float *fractions;
  size_t count;
  int show;
} x5_city_meter;
typedef struct {
  void *storage;
  x5_city_meter food, production;
  x5_bar_color dot, ink, background;
  x5_city_text name, population, order, icons;
  const char *production_icon;
  int capital, selectable;
} x5_city_content;
enum {
  X5_CITY_EFFECTS_OPTION,
  X5_CITY_WLTKD,
  X5_CITY_OCCUPIED,
  X5_CITY_VISIBLE_TO_OWNER,
  X5_CITY_OBSERVER_TEAM,
  X5_CITY_DEBUG
};
int x5_detail_float(void *, void *, const char *, float *, x5_failure *);
int x5_city_reveals(void *, void *, int, const uintptr_t *, unsigned char *,
                    size_t, x5_failure *);
int x5_city_effect_value(void *, void *, void *, int, int *, x5_failure *);
typedef struct {
  void *storage;
  const char *const *names;
  size_t count;
} x5_city_effect_rows;
int x5_city_effects(void *, void *, void *, uintptr_t, x5_city_effect_rows *,
                    x5_failure *);
void x5_city_effects_drop(void *);
int x5_city_content_read(void *, void *, void *, x5_city_content *,
                         x5_failure *);
typedef struct {
  const x5_wide *units;
  size_t count;
  int rows;
} x5_font_group;
typedef struct {
  void *storage;
  const x5_font_group *groups;
  size_t count;
} x5_bitmap_symbols;
int x5_bitmap_font_groups(void *, void *, x5_bitmap_symbols *, x5_failure *);
void x5_bitmap_font_drop(void *);
void x5_city_content_drop(void *);
int x5_interface_art_path(void *, void *, const char *, const char **,
                          x5_failure *);
#ifdef __cplusplus
}
#endif
