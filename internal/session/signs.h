#include "sdk_wide.h"
#pragma once
#include "setup.h"
#include <stdint.h>
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
int x5_sign_plot_v1(void*,void*,int32_t,int32_t,int32_t*,int32_t*,x5_failure*);
int x5_sign_teams_v1(void*,void*,int32_t,int32_t*,int32_t*,x5_failure*);
int x5_engine_sign_landmark(uintptr_t,int32_t,int32_t,x5_wide*,size_t);
int x5_engine_clear_signs(uintptr_t);
#ifdef __cplusplus
}
#endif
#ifdef __cplusplus
class CvPlot;
void x5_sign_landmark(uintptr_t,void*,void*,CvPlot*,const wchar_t*);
#endif
