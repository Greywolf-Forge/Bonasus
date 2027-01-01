#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {int32_t teams; uint8_t *edges;} x5_relations;
typedef struct {int32_t slot,x,y,cities;} x5_start_player;
typedef struct {int32_t slot,id,x,y; const char *type;} x5_start_unit;
typedef struct {void *owner; size_t count_players,count_units; const x5_start_player *players; const x5_start_unit *units; } x5_starts;
enum x5_final_phase { X5_SCORE, X5_EVENTS, X5_FINALIZE, X5_VERIFY_FINAL };
enum { X5_FINAL_PENDING_EVENT = -1 };
typedef struct {int32_t turn,population,land,tech,wonders,events,active_events,finalized;} x5_final_world;
int x5_finish_world_v1(void *,void *,int32_t,x5_final_world *,x5_failure *);
int x5_init_items_v1(void *,void *,int,x5_starts *,x5_failure *);
void x5_starts_free_v1(void *);
int x5_init_diplomacy_v1(void *,void *,x5_relations *,x5_failure *);
#ifdef __cplusplus
}
#endif
