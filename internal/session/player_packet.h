#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif



typedef struct {
  size_t wide[6], narrow[4];
  int32_t player, white, handicap, civ, team, leader, color, art_style;
  int32_t claim, status, playable, minor, ready;
} x5_player_fields_v1;
typedef struct {
  const x5_wide *wide[6];
  const char *narrow[4];
} x5_player_view_v1;

void x5_send_player_info_v1(uintptr_t, int32_t);
int x5_player_packet_read_v1(void *, void *, int32_t, x5_player_fields_v1 *,
                             x5_player_view_v1 *, x5_failure *);
int x5_player_packet_before_v1(void *, void *, int32_t, const x5_wide **,
                               size_t *, int32_t *, int32_t *, int32_t *,
                               x5_failure *);
int x5_player_packet_write_v1(void *, void *, const x5_player_fields_v1 *,
                              const x5_wide *, size_t, const char *, size_t,
                              x5_failure *);
#ifdef __cplusplus
}
#endif
