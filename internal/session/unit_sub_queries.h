#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include "entity_audio_queries.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct { uintptr_t sdk, art, selection, group, plot; int32_t player, unit; } x5_unit_query_owner;
typedef struct { int32_t code; float parameter; } x5_unit_path_entry;
typedef struct { void *storage; const x5_unit_path_entry *entries; size_t count; } x5_unit_path_entries;
typedef struct { void *storage; const int32_t *values; size_t count; } x5_unit_path_ids;
typedef struct { int32_t integer; float real; uintptr_t pointer; void *entity; const char *text; float point[3]; int32_t coords[2]; } x5_unit_query_value;
enum {
 X5_UQ_PATH_MISSION, X5_UQ_CATEGORY_BASE, X5_UQ_CATEGORY_DEFAULT,
 X5_UQ_RANDOM, X5_UQ_RANGED, X5_UQ_DAMAGE_STATES, X5_UQ_DAMAGE,
 X5_UQ_MAX_HP, X5_UQ_PAGE_MAX, X5_UQ_MISSION_EVENT, X5_UQ_EVENT_PATH,
 X5_UQ_PLOT_VISIBLE, X5_UQ_INVISIBLE, X5_UQ_CENTER, X5_UQ_PLOT_FIGHT,
 X5_UQ_SELECTION_LIMIT, X5_UQ_SELECTION_INDEX, X5_UQ_FIGHT, X5_UQ_RENDER_ALWAYS,
 X5_UQ_COMBAT_UNIT, X5_UQ_COMBAT_TIMER, X5_UQ_SUB_ALIVE, X5_UQ_GROUP_SIZE,
 X5_UQ_DOMAIN, X5_UQ_FOOTSTEP_COUNT,
 X5_UQ_GROUP_DEFS, X5_UQ_GROUP_REQUIRED, X5_UQ_WAITING, X5_UQ_BUILD_TYPE,
 X5_UQ_BUILD_MISSION, X5_UQ_BUILD_EVENT, X5_UQ_GROUP_POINTER, X5_UQ_GROUP_INDEX,
 X5_UQ_SELECTION_COUNT, X5_UQ_PLOT_POINTER, X5_UQ_PLOT_POINT_X, X5_UQ_PLOT_POINT_Y,
 X5_UQ_PLOT_POINT, X5_UQ_PLOT_SIZE, X5_UQ_FACING, X5_UQ_DIRECTION_ANGLE,
 X5_UQ_SPACING, X5_UQ_FORMATION_TYPE, X5_UQ_SPEED, X5_UQ_PAD, X5_UQ_QUICK,
 X5_UQ_RENDER_PRIORITY,   X5_UQ_PLOT_COORDS, X5_UQ_RUN_LOOP, X5_UQ_RUN_END,
 X5_UQ_MAP_WRAP_X, X5_UQ_MAP_WRAP_Y, X5_UQ_MAP_WIDTH, X5_UQ_MAP_HEIGHT, X5_UQ_FLAG,
 X5_UQ_ART_RANGED, X5_UQ_COMBAT_EXEMPT, X5_UQ_EXCHANGE_ANGLE, X5_UQ_DEAD, X5_UQ_BELOW_WATER,
 X5_UQ_CAN_FIGHT, X5_UQ_BATTLE_DISTANCE, X5_UQ_RANGED_DEATH_TIME, X5_UQ_PLOT_X, X5_UQ_PLOT_Y, X5_UQ_CARDINAL,
 X5_UQ_PROMOTION_READY, X5_UQ_ENEMY_GLOW, X5_UQ_PARENT_EFFECT_PATH,
 X5_UQ_TRAIL_WIDTH, X5_UQ_TRAIL_TEXTURE, X5_UQ_TRAIL_TAPER, X5_UQ_TRAIL_LENGTH,
 X5_UQ_TRAIL_FADE_START, X5_UQ_TRAIL_FADE_FALLOFF,
 X5_UQ_EVENT_EFFECT, X5_UQ_PATH_FIRST_CATEGORY, X5_UQ_ART_SHADOW_ATTACH_NODE, X5_UQ_VISUAL_TEAM,
 X5_UQ_ATTACKING, X5_UQ_SUICIDE, X5_UQ_PLOT_BEST_DEFENDER, X5_UQ_PATROL_SOUND
};
typedef struct {
 uintptr_t art;
 const char *nif, *shader, *kfm, *tag, *shadow, *shadow_node, *trail;
 float scale, shadow_scale, trail_width, bank_rate;
 int32_t domain, mech, leader, act_as_land, act_as_air;
} x5_unit_sub_art;
int x5_unit_path_entries_v1(void *,void *,x5_unit_query_owner,int32_t,x5_unit_path_entries *,x5_failure *);
int x5_animation_path_entries_v1(void *,void *,int32_t,x5_unit_path_entries *,x5_failure *);
int x5_animation_query_v1(void *,void *,int32_t,int32_t,x5_unit_query_value *,x5_failure *);
void x5_unit_path_entries_drop(void *);
int x5_unit_path_ids_v1(void *,void *,x5_unit_query_owner,x5_unit_path_ids *,x5_failure *);
void x5_unit_path_ids_drop(void *);
int x5_unit_identity_v1(void *,void *,uintptr_t,int32_t *,int32_t *,x5_failure *);
int x5_unit_plot_at_v1(void *,void *,x5_unit_query_owner,int32_t,int32_t,uintptr_t *,x5_failure *);
int x5_unit_direction_v1(void *,void *,x5_unit_query_owner,uintptr_t,int32_t *,x5_failure *);
int x5_unit_query_v1(void *,void *,x5_unit_query_owner,int32_t,int32_t,x5_unit_query_value *,x5_failure *);

int x5_visual_mission_value_v1(void *,void *,int32_t,int32_t,uintptr_t,x5_unit_query_value *,x5_failure *);
int x5_unit_render_priority_v1(void *,void *,x5_unit_query_owner,int32_t,int32_t,int32_t *,x5_failure *);
typedef struct {
 void *storage; const x5_wide *decal; size_t decal_length;
 int32_t visual_owner,player_color,primary,secondary;
 float primary_rgba[4],secondary_rgba[4];
} x5_unit_visual;
int x5_unit_visual_v1(void *,void *,x5_unit_query_owner,x5_unit_visual *,x5_failure *);
void x5_unit_visual_drop(void *);
int x5_unit_primary_v1(void *,void *,x5_unit_query_owner,x5_unit_visual *,x5_failure *);
int x5_unit_footstep_name_v1(void *,void *,x5_unit_query_owner,int32_t,const char **,x5_failure *);
int x5_unit_footstep_script_v2(void *,void *,x5_unit_query_owner,float,float,int32_t,x5_footstep_result *,x5_failure *);
int x5_unit_sub_art_v1(void *,void *,x5_unit_query_owner,int32_t,x5_unit_sub_art *,x5_failure *);
#ifdef __cplusplus
}
#endif

#ifdef __cplusplus
extern "C" {
#endif
int x5_unit_xy_direction_v1(void *,void *,x5_unit_query_owner,int32_t,int32_t,int32_t *,x5_failure *);
#ifdef __cplusplus
}
#endif
