//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "entity_spatial_camera.h"
#include "world_bridge.hpp"
#include "CvMap.h"
#include <stdexcept>


extern "C" int x5_entity_spatial_wrap_v1(void *mod, void *base, int32_t axis,
                                        int32_t *out, x5_failure *failure) {
    return x5world::run(mod, base, failure, [&](const x5world::Session &s) {
        if (axis != 0 && axis != 1) throw std::runtime_error("invalid spatial wrap axis");
        auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
        *out = axis == 0
            ? s.wrapsX(map)
            : s.wrapsY(map);
    });
}
