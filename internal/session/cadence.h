#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
uint32_t x5_game_milliseconds(void);
int x5_can_advance(void*,void*,int*,x5_failure*);
#ifdef __cplusplus
}
#endif
