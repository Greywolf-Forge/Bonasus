#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
int x5_paused_v1(void *, void *, int *, x5_failure *);
int x5_pbem_v1(void *, void *, int *, x5_failure *);
int x5_set_pause_v1(void *, void *, int32_t, x5_failure *);
int x5_resume_notice_v1(uintptr_t, void *, void *, int32_t, x5_failure *);
#ifdef __cplusplus
}
#endif
