#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
enum x5_live_part {
    X5_WRITE_GAME,
    X5_WRITE_MAP,
    X5_WRITE_TEAM,
    X5_WRITE_PLAYER,
    X5_WRITE_STATS,
    X5_WRITE_CHECKSUM
};
typedef struct {
    int32_t version, players, teams;
} x5_write_schema;
int x5_write_schema_v1(void *, void *, x5_write_schema *, x5_failure *);
int x5_live_write_v1(void *, void *, int32_t part, int32_t slot, uintptr_t out, x5_failure *);
int x5_presave_v1(void *, void *, x5_failure *);
#ifdef __cplusplus
}
#endif
