#pragma once
#include "basic.h"
#ifdef __cplusplus
extern "C" {
#endif
int x5_setup_draw_v1(void*,void*,uint32_t*,uint16_t,const char*,uint16_t*,size_t,x5_failure*);
int x5_map_option_v1(void*,void*,int32_t,int32_t,x5_failure*);
int x5_world_players_v1(void*,void*,int32_t,int32_t*,x5_failure*);
#ifdef __cplusplus
}
#endif
