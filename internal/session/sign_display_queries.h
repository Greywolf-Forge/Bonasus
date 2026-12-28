//go:build bts319 && linux && amd64 && cgo
#pragma once
#include "setup.h"
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
int x5_sign_active_player_v1(void*,void*,int32_t*,x5_failure*);
int x5_sign_player_team_v1(void*,void*,int32_t,int32_t*,x5_failure*);
#ifdef __cplusplus
}
#endif
