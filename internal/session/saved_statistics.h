#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
void x5_report_statistics(uintptr_t);
typedef struct { int32_t multiplayer,reporting,turn,winner,victory,state; const char* type; } x5_victory_stat;
int x5_victory_stat_v1(void*,void*,x5_victory_stat*,x5_failure*);
typedef struct {int32_t era,units,buildings,religions;size_t count;char *map;} x5_saved_stats;
int x5_read_saved_statistics_v1(void *module,void *base,uintptr_t token,x5_saved_stats *out,x5_failure *e);
int x5_reset_saved_statistics_v1(void *module,void *base,x5_failure *e);
enum {
    X5_STAT_CITIES_BUILT, X5_STAT_CITIES_RAZED, X5_STAT_RELIGION_FOUNDED,
    X5_STAT_UNITS_BUILT, X5_STAT_UNITS_KILLED, X5_STAT_UNITS_LOST, X5_STAT_BUILDINGS_BUILT,
    X5_STAT_GOLDEN_AGES, X5_STAT_TIME_PLAYED
};
int x5_player_stat_v1(void*,void*,int32_t,int32_t,int32_t,int32_t*,x5_failure*);
#ifdef __cplusplus
}
#endif
