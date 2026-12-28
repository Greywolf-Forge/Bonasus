#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {int32_t turn,start_turn,year,max_turns,end_turn,handicap,alive,plots,finalized;
uint32_t map_seed,sync_seed; } x5_game_state;
int x5_game_init_v1(void *,void *,x5_game_state *,x5_failure *);
#ifdef __cplusplus
}
#endif
