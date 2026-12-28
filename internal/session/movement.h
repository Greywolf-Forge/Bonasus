#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
enum { X5_MOVE_READ, X5_MOVE_ORDER, X5_MOVE_PATH };
typedef struct {int32_t present,x,y,remaining,found,turns;} x5_move_observation;
int x5_selection_move_v1(void *,void *,int,int32_t,int32_t,int32_t,int32_t,int,x5_move_observation *,x5_failure *);
#ifdef __cplusplus
}
#endif
