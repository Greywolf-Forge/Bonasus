#pragma once
#include "bridge.h"
#ifdef __cplusplus
extern "C" {
#endif
enum {
 X5_PRIVATE_SCENE_ACTIVE_PLAYER,
 X5_PRIVATE_SCENE_CIVILIZATION_COUNT,
 X5_PRIVATE_SCENE_CIVILIZATION_PALETTE
};
int x5_private_scene_scalar(void *, void *, int, int32_t, int32_t *, x5_failure *);
int x5_private_scene_civilization_flag(void *, void *, int32_t, const char **, x5_failure *);
#ifdef __cplusplus
}
#endif
