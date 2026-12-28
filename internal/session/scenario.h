#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  int32_t slots, teams, options, multiplayer, controls, calendars, art_styles,
      era, speed, handicap, open, computer, taken;
} x5_scenario_schema;
typedef struct {
  int32_t world, climate, sea, era, speed, calendar, turn, max_turns,
      elimination, advanced, score;
  uint32_t map_seed, sync_seed;
} x5_scenario_game;
int x5_scenario_schema_v1(void *, void *, x5_scenario_schema *, x5_failure *);
int x5_scenario_game_v1(void *, void *, x5_scenario_game *, const x5_wide *,
                        size_t, int, const uint8_t *, size_t, const uint8_t *,
                        size_t, const uint8_t *, size_t, const uint8_t *,
                        size_t, x5_failure *);
int x5_scenario_player_v1(void *, void *, int32_t, const int32_t *,
                          const x5_wide *, size_t, int, int, int,
                          x5_failure *);
int x5_scenario_ready_v1(void *, void *, int32_t, int32_t, int32_t,
                         x5_failure *);
int x5_scenario_slot_v1(void *, void *, int32_t, int32_t *, x5_failure *);
int x5_scenario_finders_v1(void *, void *, x5_failure *);
#ifdef __cplusplus
}
#endif
