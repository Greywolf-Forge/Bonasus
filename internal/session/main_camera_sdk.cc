//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "main_camera_sdk.h"
#include "world_bridge.hpp"
#include <stdexcept>




extern "C" int x5_main_camera_scalar(void *module, void *base, uint32_t kind,
                                     float *value, x5_failure *failure) {
    return x5world::run(module, base, failure, [&](const x5world::Session &s) {
        if (!value) throw std::runtime_error("Main camera getter has no result storage");
        const char *name = nullptr;
        switch (kind) {
        case X5_MAIN_CAMERA_START_DISTANCE: name = "_ZN9CvGlobals24getCAMERA_START_DISTANCEEv"; break;
        case X5_MAIN_CAMERA_MIN_DISTANCE: name = "_ZN9CvGlobals22getCAMERA_MIN_DISTANCEEv"; break;
        case X5_MAIN_CAMERA_MAX_TURN_OFFSET: name = "_ZN9CvGlobals25getCAMERA_MAX_TURN_OFFSETEv"; break;
        case X5_MAIN_CAMERA_SPECIAL_PITCH: name = "_ZN9CvGlobals23getCAMERA_SPECIAL_PITCHEv"; break;
        case X5_MAIN_CAMERA_UPPER_PITCH: name = "_ZN9CvGlobals21getCAMERA_UPPER_PITCHEv"; break;
        case X5_MAIN_CAMERA_LOWER_PITCH: name = "_ZN9CvGlobals21getCAMERA_LOWER_PITCHEv"; break;
        case X5_MAIN_CAMERA_MAX_YAW: name = "_ZN9CvGlobals17getCAMERA_MAX_YAWEv"; break;
        case X5_MAIN_CAMERA_MIN_YAW: name = "_ZN9CvGlobals17getCAMERA_MIN_YAWEv"; break;
        case X5_MAIN_CAMERA_FIELD_OF_VIEW: name = "_ZN9CvGlobals16getFIELD_OF_VIEWEv"; break;
        case X5_MAIN_CAMERA_FAR_CLIP_Z_HEIGHT: name = "_ZN9CvGlobals27getCAMERA_FAR_CLIP_Z_HEIGHTEv"; break;
        case X5_MAIN_CAMERA_MAX_TRAVEL_DISTANCE: name = "_ZN9CvGlobals29getCAMERA_MAX_TRAVEL_DISTANCEEv"; break;
        default: throw std::runtime_error("unknown Main camera scalar getter");
        }
        *value = s.get<float (*)(CvGlobals *)>(name)(s.gc);
    });
}
