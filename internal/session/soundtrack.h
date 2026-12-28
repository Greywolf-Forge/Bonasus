#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
int32_t x5_soundtrack_dirty_bit(void);
int x5_world_music(void*,void*,int,int32_t,int32_t*,int32_t*,char**,x5_failure*);
#ifdef __cplusplus
}
#endif
