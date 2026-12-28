#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
int x5_send_ping_v1(void *, void *, int, int, x5_failure *);
int x5_ping_target_v1(void *, void *, int, int, int, void **, int *,
                      x5_failure *);
int x5_ping_point_v1(void *, void *, void *, float *, x5_failure *);
int x5_ping_notice_v1(uintptr_t, void *, void *, int, int, int, const char *,
                      const char *, int, int, int, int, x5_failure *);
#ifdef __cplusplus
}
#endif
