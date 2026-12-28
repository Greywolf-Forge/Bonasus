#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
    int32_t player, team, width, height, wrap_x, wrap_y;
    float remembered_light;
} x5_perspective;
int x5_view_v1(void *, void *, x5_perspective *, uint8_t *, size_t, x5_failure *);
#ifdef __cplusplus
}
#endif
