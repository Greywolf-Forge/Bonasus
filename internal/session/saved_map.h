#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    int32_t players,teams,yields,unit_ais,directions,builds,cultures,invisibles,bonuses,improvements,free_mask;
    int32_t axis_words,culture_bytes,wall_bytes,ownership_bytes,bonus_bytes;
    int32_t culture_rows,civ_rows,faith_rows,region_bytes;
    int32_t check_version,max_version,plot_version,river_bytes,extra_flags;
    int32_t unsigned_counts,aids,detriments,domains;
    int32_t sdk_extent;
} x5_map_schema;
int x5_saved_map_schema_v1(void *mod,void *base,x5_map_schema *out,x5_failure *err);
int x5_read_saved_map_v1(void *mod,void *base,uintptr_t token,int32_t *owned,x5_failure *err);
#ifdef __cplusplus
}
#endif
