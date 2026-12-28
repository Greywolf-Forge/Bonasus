#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>

#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    int32_t players,teams,buildings,yields,trade_bytes,free_mask;
    int32_t units,unit_classes,building_classes,projects,civics,votes,religions,corps,vote_sources;
    int32_t special_units,special_buildings,leaders,traits,civilizations;
    int32_t techs,check_version,max_version,ai_version,extra_counters,extra_options;
    int32_t periods,rank_arrays,discovery_bytes,history_types;
    int32_t extra_flags,city_refs,trailing_counters;
    int32_t sdk_extent;
} x5_game_schema;
typedef struct { int32_t turn, elapsed, cities, active, replays, last_turn; uint32_t map_seed,sync_seed; const x5_wide *last_text; size_t last_text_count; } x5_loaded_game;
int x5_saved_game_schema_v1(void *module,void *base,x5_game_schema *out,x5_failure *err);
int x5_check_saved_info_storage_v1(void *,void *,const x5_game_schema *,size_t,size_t,size_t,x5_failure *);
int x5_read_saved_game_v1(void *module,void *base,uintptr_t token,x5_loaded_game *out,x5_failure *err);
#ifdef __cplusplus
}
#endif
