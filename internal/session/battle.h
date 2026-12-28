#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
enum {X5_DEF_BASE=0,X5_DEF_BATTLE,X5_DEF_AIR};
typedef struct {int32_t wave,ranged,killed[2],alive[2];} x5_battle_round;
typedef struct {
    void *units[2];
    uintptr_t sdk_units[2],plot;
    int32_t owner[2],id[2],kind,mission,x,y,has_plot;
    float seconds;
    int32_t damage[2][3],first_strikes[2],air_damage[2],advance,ranged,melee;
    int32_t count;
    x5_battle_round *rounds;
} x5_battle_copy;
int x5_battle_read(void*,void*,void*,x5_battle_copy*,x5_failure*);
void x5_entity_definition(uintptr_t,void*);
#ifdef __cplusplus
}
#endif
