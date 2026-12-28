#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct { int32_t turn, active, humans, taken, players, playable, victories, options, advanced_points; } x5_cold_init;
typedef struct {int32_t id,x,y,remaining;} x5_resumed_unit;
typedef struct {int32_t turn,slice,elapsed,active,active_turns,local_count; x5_resumed_unit* local_units;} x5_resume_world;
void x5_resume_drop(x5_resume_world*);
int x5_cold_ready(void*,void*,x5_resume_world*,x5_failure*);
int x5_apply_saved_init_v1(void *module,void *base,x5_cold_init *out,x5_failure *error);
#ifdef __cplusplus
}
#endif
