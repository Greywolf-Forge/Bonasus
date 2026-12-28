#pragma once
#include "setup.h"
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
int x5_sign_plot_ref_v1(void*,void*,int32_t,int32_t,uintptr_t*,x5_failure*);
int x5_sign_point_v1(void*,void*,uintptr_t,float*,x5_failure*);
int x5_sign_primary_v1(void*,void*,int32_t,float*,x5_failure*);
int x5_sign_pitboss_v1(void*,void*,int32_t*,x5_failure*);
#ifdef __cplusplus
}
#endif
