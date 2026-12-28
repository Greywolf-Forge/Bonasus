#pragma once
#include <stddef.h>
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
enum x5_ship_op {
 X5_SHIP_CATALOG, X5_SHIP_LAUNCHED, X5_SHIP_FINISHED_PART, X5_SHIP_NEXT_PART, X5_SHIP_MAXED,
 X5_SHIP_DEFAULT, X5_SHIP_SET_DEFAULT, X5_SHIP_SET_ART, X5_SHIP_FINALIZE_ART,
 X5_SHIP_TEAM, X5_SHIP_MAX_CIV_PLAYERS, X5_SHIP_PLAYER_TEAM, X5_SHIP_CLEAR,
 X5_SHIP_ACTIVE_PLAYER, X5_SHIP_VICTORY, X5_SHIP_SEND, X5_SHIP_ART
};
int x5_add_launch_v1(uintptr_t, int32_t);
typedef struct { int32_t project, part, art; } x5_launch_part;
typedef struct { float x,y,z; size_t count; } x5_launch_origin;
int x5_launch_read_v1(void*, void*, int32_t, x5_launch_origin*, x5_launch_part*, size_t, x5_failure*);
int x5_ship_action_v1(void*, void*, int, int32_t, int32_t, int32_t, int32_t*, x5_failure*);
#ifdef __cplusplus
}
#endif
