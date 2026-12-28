#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
enum { X5_T_GRAPHICS, X5_T_SELECTION, X5_T_STATISTICS, X5_T_CLOCK };
typedef struct {int32_t graphics,dirty,active,turn,slice,active_turns,elapsed;uint32_t millis; } x5_turn_entry;
typedef struct {int32_t owner,kind,data1,data2,data3;const x5_wide *text;size_t count;} x5_pending_popup;
typedef struct {x5_pending_popup *rows;size_t count;} x5_pending_popups;
int x5_pending_popups_v1(void*,void*,x5_pending_popups*,x5_failure*);
void x5_free_popups_v1(x5_pending_popup*);
int x5_player_option_default_v1(void*,void*,int,int*,x5_failure*);
int x5_graphic_option_default_v1(void*,void*,int,int*,x5_failure*);
int x5_set_player_option_v2(void*,void*,int32_t,int,int,x5_failure*);
typedef struct {int32_t turn,slice,elapsed,active_turns,local,local_turn,units,cities,game_state,game_over,winner,victory,humans,world_cities,local_advanced_points,local_known,local_human,local_alive,local_team;} x5_turn_slice;
int x5_inspect_slice_v1(void*,void*,int,x5_turn_slice*,x5_failure*);
int x5_focus_starting_capital_v1(uintptr_t,void*,void*,x5_failure*);
int x5_turn_entry_v1(void*,void*,int32_t,x5_turn_entry*,x5_failure*);
#ifdef __cplusplus
}
#endif
