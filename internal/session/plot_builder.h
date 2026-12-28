#pragma once
#include "bridge.h"
#include <stddef.h>
#include <stdbool.h>
#ifdef __cplusplus
#include "CvEnums.h"
extern "C" {
#endif
typedef struct {
  const char **items;
  size_t count;
} x5_plot_names;
typedef struct {
  void *owner;
  x5_plot_names eras, bonuses, improvements;
  int styles;
} x5_plot_domains;
typedef struct {
  int x, y, width, height, wrap_x, wrap_y;
  float point_x, point_y, size;
} x5_plot_position;
int x5_plot_domains_v1(void *, void *, x5_plot_domains *, x5_failure *);
void x5_plot_domains_drop(void *);
int x5_plot_enum_v1(void *, void *, const char *, int *, x5_failure *);
int x5_plot_position_v1(void *, void *, uintptr_t, x5_plot_position *,
                        x5_failure *);
typedef struct {
 int bonus,improvement,bonus_improved,bonus_worked,improvement_worked,dirty,different;
 const char *bonus_type,*improvement_type;
} x5_plot_view;


typedef struct {
#ifdef __cplusplus
  BonusTypes bonus;
  ImprovementTypes improvement;
#else
  int bonus, improvement;
#endif
  bool bonus_improved, bonus_worked, improvement_worked;
} x5_plot_visible_state;
#ifdef __cplusplus
static_assert(sizeof(BonusTypes) == sizeof(int) &&
              sizeof(ImprovementTypes) == sizeof(int), "SDK visible enum ABI");
static_assert(sizeof(int) == 4 && sizeof(bool) == 1 &&
              alignof(x5_plot_visible_state) == 4 &&
              sizeof(x5_plot_visible_state) == 12 &&
              offsetof(x5_plot_visible_state, bonus) == 0 &&
              offsetof(x5_plot_visible_state, improvement) == 4 &&
              offsetof(x5_plot_visible_state, bonus_improved) == 8 &&
              offsetof(x5_plot_visible_state, bonus_worked) == 9 &&
              offsetof(x5_plot_visible_state, improvement_worked) == 10,
              "C++ visible-state carrier layout");
#else
_Static_assert(sizeof(int) == 4 && sizeof(bool) == 1 &&
               _Alignof(x5_plot_visible_state) == 4 &&
               sizeof(x5_plot_visible_state) == 12 &&
               offsetof(x5_plot_visible_state, bonus) == 0 &&
               offsetof(x5_plot_visible_state, improvement) == 4 &&
               offsetof(x5_plot_visible_state, bonus_improved) == 8 &&
               offsetof(x5_plot_visible_state, bonus_worked) == 9 &&
               offsetof(x5_plot_visible_state, improvement_worked) == 10,
               "C visible-state carrier layout");
#endif
int x5_plot_visible_bonus_v1(void*,void*,uintptr_t,x5_plot_visible_state*,x5_failure*);
int x5_plot_visible_improvement_v1(void*,void*,uintptr_t,x5_plot_visible_state*,x5_failure*);
int x5_plot_tree_position_v1(void*,void*,uintptr_t,int*,int*,x5_failure*);
typedef struct {
 uintptr_t plot;
 int only_if_dirty;
} x5_plot_request;
int x5_plot_views_v2(void*,void*,const x5_plot_request*,size_t,x5_plot_view*,x5_failure*);

int x5_plot_type_names_v1(void*,void*,int,int,const char**,const char**,x5_failure*);
enum {X5_PB_ERA=0,X5_PB_STYLE,X5_PB_IRRIGATION,X5_PB_OWNER,X5_PB_ACTIVE,X5_PB_YIELD_COUNT,X5_PB_YIELD,X5_PB_CITY,X5_PB_HILLS,X5_PB_LAYOUT_REQUIRED};
int x5_plot_fact_v1(void*,void*,uintptr_t,int,int,int*,x5_failure*);
void *x5_pb_create(uintptr_t);
void x5_pb_init(uintptr_t, void *, uintptr_t);
#ifdef __cplusplus
}
#endif
