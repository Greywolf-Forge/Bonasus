#include "sdk_wide.h"
#pragma once
#include "basic.h"
#ifdef __cplusplus
extern "C" {
#endif
enum x5_setup_family { X5_WORLD, X5_CLIMATE, X5_SEA, X5_ERA, X5_SPEED, X5_CIV, X5_LEADER, X5_HANDICAP, X5_COLOR, X5_OPTION, X5_VICTORY, X5_FORCE_CONTROL };
typedef struct {int32_t world,climate,sea,era,speed,active,max_turns,edited_points,points; uint32_t map_seed,sync_seed;} x5_setup_fields;
typedef struct {int32_t slot,team,human,civ,leader,handicap,color,net,claim;} x5_setup_seat;
typedef struct {int32_t index,enabled;} x5_setup_toggle;
int x5_civilization_name_key(void *, void *, int32_t, int, const x5_wide **, size_t *, x5_failure *);
int x5_set_player_name(void *, void *, int, const x5_wide *, size_t, x5_failure *);
int x5_prepare_cores_v1(void *,void *,x5_failure *);
int x5_world_to_menu_v1(void *,void *,x5_failure *);
int x5_setup_catalog_v1(void *,void *,int32_t,x5_info_types *,x5_failure *);
int32_t x5_unrestricted_option_v1(void);
int x5_option_visible_v1(void*,void*,int32_t,int32_t*,x5_failure*);
int x5_setup_civ_v1(void *,void *,int32_t,int32_t,int32_t *,x5_failure *);
int x5_setup_capacity_v1(void *,void *,int32_t *,x5_failure *);
int x5_setup_calendar_v1(void*,void*,x5_setup_fields*,int32_t*,int32_t*,int32_t*,x5_failure*);
int x5_scenario_edit_v1(void *,void *,int32_t,int32_t,int32_t,int32_t,x5_setup_toggle *,size_t,x5_setup_toggle *,size_t,x5_failure *);
int x5_setup_apply_v1(void *,void *,x5_setup_fields *,x5_setup_seat *,size_t,x5_setup_toggle *,size_t,x5_setup_toggle *,size_t,x5_failure *);
#ifdef __cplusplus
}
#endif
