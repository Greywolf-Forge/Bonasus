#pragma once
#include "setup.h"
#ifdef __cplusplus
extern "C" {
#endif
int x5_menu_ini_axis_v1(void *, void *, int32_t family, const uint8_t *, size_t, x5_failure *);
int x5_menu_copy_ini_game_v1(void *, void *, int loaded, x5_failure *);
int x5_menu_restore_ini_map_v1(void *, void *, x5_failure *);
int x5_menu_world_values_v1(void *, void *, int32_t *, int32_t *, int32_t *, x5_failure *);
#ifdef __cplusplus
}
#endif
