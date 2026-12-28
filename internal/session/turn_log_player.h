#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  int32_t team, human, alive;
} x5_log_player;
typedef struct {
  int revealed, x, y;
  float px, py, pz, scale, travel;
} x5_log_point;
int x5_log_point_v1(void *, void *, int, int, int, x5_log_point *,
                    x5_failure *);
int x5_log_player_v1(void *, void *, int32_t, x5_log_player *, x5_failure *);
int x5_log_members_v1(void *, void *, int32_t, int32_t *, x5_failure *);
int x5_log_name_v1(void *, void *, int32_t, int, const x5_wide **, size_t *,
                   x5_failure *);
#ifdef __cplusplus
}
#endif
