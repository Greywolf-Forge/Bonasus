#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  int count, attack, defend, dead;
  float width;
} x5_health_layout;
int x5_health_constructor(void *, void *, x5_health_layout *, x5_failure *);
int x5_player_info_scan(void *, void *, uintptr_t, x5_failure *);

typedef struct {
  x5_failure failure;
  void *object;
  int value;
  float strength;
} x5_player_info_read;
int x5_player_info_visit(uintptr_t, int, void *, void *, x5_player_info_read *);
int x5_player_local_dirty(void *, void *, int, void *, int, int *,
                          x5_failure *);
enum {
  X5_HEALTH_PLAYER = 1,
  X5_HEALTH_DOMAIN,
  X5_HEALTH_AIR_ATTACK,
  X5_HEALTH_FIGHT,
  X5_HEALTH_OPTION,
  X5_HEALTH_CENTER,
  X5_HEALTH_DEBUG_CENTER,
  X5_HEALTH_FIGHTING,
  X5_HEALTH_ATTACKING,
  X5_HEALTH_DAMAGE,
  X5_HEALTH_HP,
  X5_HEALTH_DEAD,
  X5_HEALTH_DEFENDING,
  X5_HEALTH_VISUAL_TEAM,
  X5_HEALTH_ACTIVE_TEAM
};
enum {
  X5_STRENGTH_AIR_CURRENT,
  X5_STRENGTH_AIR_MAX,
  X5_STRENGTH_CURRENT,
  X5_STRENGTH_MAX,
  X5_STRENGTH_WIDTH,
  X5_STRENGTH_MODIFIER
};
int x5_unit_info_value(void *, void *, void *, void *, int, int *,
                       x5_failure *);
int x5_unit_info_strength(void *, void *, void *, void *, void *, int, float *,
                          x5_failure *);
int x5_unit_info_owner(void *, void *, void *, int, void **, x5_failure *);
enum { X5_HEALTH_PLOT, X5_HEALTH_OPPONENT, X5_HEALTH_HEAD };
#ifdef __cplusplus
}
#endif
