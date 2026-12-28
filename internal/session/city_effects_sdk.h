// SPDX-License-Identifier: MIT
#pragma once
#include "city_info.h"
#ifdef __cplusplus
extern "C" {
#endif
int x5_city_effects_at_v1(void*,void*,uintptr_t,uint32_t,uintptr_t,x5_city_effect_rows*,x5_failure*);
int x5_city_effect_type_v1(void*,void*,const char*,int32_t*,x5_failure*);
int x5_city_effect_path_v1(void*,void*,int32_t,uintptr_t*,const char**,x5_failure*);
int x5_city_effect_scale_v1(void*,void*,uintptr_t,float*,x5_failure*);
#ifdef __cplusplus
}
#endif
