#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct { int32_t players,teams,civ_players,barbarian,barb_team,barb_civ,barb_leader,barb_handicap,barb_color,colors; } x5_roster;
typedef struct { int32_t slot,alive,human,team,civ,leader,color,gold,cities,units; } x5_player;
int x5_roster_slots_v1(void *,void *,x5_roster *,x5_failure *);
int x5_roster_v1(void *,void *,x5_roster *,x5_failure *);
int x5_color_plan_v1(void *,void *,int32_t *,int32_t,x5_failure *);
int x5_team_init_v1(void *,void *,int32_t,x5_failure *);
int x5_player_init_v1(void *,void *,int32_t,int32_t,const x5_roster *,x5_player *,x5_failure *);
enum x5_player_host_op { X5_SP_BAD_CONNECTION, X5_MP_DIPLOMACY, X5_OPEN_SLOT, X5_CLOSE_SLOT, X5_ALT, X5_CTRL, X5_SHIFT, X5_CHEAT_RESERVED, X5_PITBOSS, X5_SELECTION_LENGTH, X5_CYCLE_SELECTION, X5_CURSOR_UPDATE, X5_NO_TECH_SPLASH, X5_WB_MODE,X5_AUTORUN,X5_ADVANCED_START,X5_END_MESSAGE_GET,X5_END_MESSAGE_SET,X5_HAS_MOVED_GET,X5_HAS_MOVED_SET,X5_CYCLE_GET,X5_CYCLE_CHANGE,X5_SHOW_YIELDS,X5_CITY_TAB_SET,X5_UPDATE_SCREENS,X5_BARE_MAP,X5_SHOW_INTERFACE,X5_SCORE_VISIBLE,X5_SCORE_MINIMIZED,X5_SCORE_TOGGLE_MIN,X5_SCORE_FLASH,X5_SCORE_FLASH_ON,X5_SCORE_FLASH_OFF,X5_MODE_GET,X5_MODE_SET,X5_BUSY_SET, X5_SKIPPED_SAVE_CHECKSUM, X5_SCORE_TOGGLE_VISIBLE, X5_END_COUNTER_GET, X5_END_COUNTER_SET, X5_END_COUNTER_CHANGE, X5_TOGGLE_BARE_MAP, X5_TOGGLE_YIELDS, X5_SPACE_SHIP_UP, X5_KEY_DOWN, X5_MOUSE_DOWN, X5_CLIENT_INPUT, X5_POPUP_UP, X5_POPUP_QUEUED };
enum { X5_SELECTION_BUTTONS_DIRTY=8 };
int x5_selection_ref(uintptr_t,int,int32_t*,int32_t*);
int x5_option_service(uintptr_t,int32_t,int32_t,int32_t);
int x5_main_minimap(uintptr_t);
int x5_mission_tick_ms(void);
int x5_player_host(uintptr_t,int32_t,int32_t);
int x5_plot_indicator_size(uintptr_t,float,float);
int x5_engine_setting(uintptr_t,char*,char*);
int x5_window_size(uintptr_t,int*,int*);
void x5_close_game_handle(intptr_t);
intptr_t x5_open_game_file(uintptr_t,char*);
#ifdef __cplusplus
}
#endif
