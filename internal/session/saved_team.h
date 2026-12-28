#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct { int32_t members,population,cities,known_techs,alive; } x5_loaded_team;
typedef struct {
    int32_t teams,commerce,domains,vote_sources,victories,routes,projects;
    int32_t unit_classes,building_classes,buildings,techs,terrains,improvements,yields,bonuses;
    int32_t players,extra_counters,contact_arrays,member_list,target_bytes;
    int32_t check_version,max_version,ai_version,unit_roles,building_arrays;
    int32_t tech_arrays,post_tech_arrays,yield_matrices,plot_memory,plots;
    int32_t sdk_extent;
} x5_team_schema;
int x5_saved_team_schema_v1(void *mod,void *base,x5_team_schema *out,x5_failure *err);
int x5_read_saved_team_v1(void *mod,void *base,int32_t id,uintptr_t token,x5_loaded_team *out,x5_failure *err);
#ifdef __cplusplus
}
#endif
