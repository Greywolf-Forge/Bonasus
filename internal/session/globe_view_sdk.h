#pragma once
#include "bridge.h"
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
int x5_globe_view_active_team_v1(void *, void *, int32_t *, x5_failure *);
int x5_globe_view_configuration_v1(void *, void *, int32_t, uint8_t *, uint8_t *, x5_failure *);
int x5_globe_view_is_wrap_v1(void *, void *, uint8_t *, x5_failure *);
#ifdef __cplusplus
}
#endif
