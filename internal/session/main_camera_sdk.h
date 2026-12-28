#pragma once
#include "bridge.h"
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif

typedef enum {
    X5_MAIN_CAMERA_START_DISTANCE,
    X5_MAIN_CAMERA_MIN_DISTANCE,
    X5_MAIN_CAMERA_MAX_TURN_OFFSET,
    X5_MAIN_CAMERA_SPECIAL_PITCH,
    X5_MAIN_CAMERA_UPPER_PITCH,
    X5_MAIN_CAMERA_LOWER_PITCH,
    X5_MAIN_CAMERA_MAX_YAW,
    X5_MAIN_CAMERA_MIN_YAW,
    X5_MAIN_CAMERA_FIELD_OF_VIEW,
    X5_MAIN_CAMERA_FAR_CLIP_Z_HEIGHT,
    X5_MAIN_CAMERA_MAX_TRAVEL_DISTANCE
} x5_main_camera_scalar_kind;


int x5_main_camera_scalar(void *module, void *base, uint32_t kind,
                          float *value, x5_failure *failure);
#ifdef __cplusplus
}
#endif
