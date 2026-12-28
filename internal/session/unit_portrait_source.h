// SPDX-License-Identifier: MIT
#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
typedef struct { void *art; int32_t active,art_player,domain; } x5_unit_portrait_source;
typedef struct { void *art; int32_t era,unit,domain; } x5_live_unit_portrait_source;
enum { X5_UNIT_SOURCE_KFM, X5_UNIT_SOURCE_SHADER_NIF, X5_UNIT_SOURCE_NIF, X5_UNIT_SOURCE_SHADOW_NIF };
enum { X5_UNIT_SOURCE_SCALE, X5_UNIT_SOURCE_INTERFACE_SCALE, X5_UNIT_SOURCE_SHADOW_SCALE };
enum { X5_UNIT_SOURCE_ACT_AS_LAND, X5_UNIT_SOURCE_ACT_AS_AIR };
int x5_unit_portrait_source_v1(void*,void*,int32_t,x5_unit_portrait_source*,x5_failure*);
int x5_live_unit_portrait_source_v1(void*,void*,int32_t,int32_t,x5_live_unit_portrait_source*,x5_failure*);
int x5_unit_portrait_string_v1(void*,void*,void*,int,const char**,x5_failure*);
int x5_unit_portrait_scalar_v1(void*,void*,void*,int,float*,x5_failure*);
int x5_unit_portrait_flag_v1(void*,void*,void*,int,int*,x5_failure*);
#ifdef __cplusplus
}
#endif
