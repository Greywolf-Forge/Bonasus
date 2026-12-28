//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "unit_globe.h"
#include "world_bridge.hpp"
#include "CvMap.h"
#include <stdexcept>


extern "C" int x5_globe_map_dimension_v1(void *mod, void *base, int32_t axis,
                                         int32_t *out, x5_failure *failure) {
    return x5world::run(mod, base, failure, [&](const x5world::Session &s) {
        if (axis != 0 && axis != 1) throw std::runtime_error("invalid Globe dimension axis");
        auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
        *out = axis == 0
            ? s.get<int (*)(const CvMap *)>("_ZNK5CvMap12getGridWidthEv")(&map)
            : s.get<int (*)(const CvMap *)>("_ZNK5CvMap13getGridHeightEv")(&map);
    });
}

extern "C" int x5_globe_plot_size_v1(void *mod, void *base, float *out, x5_failure *failure) {
    return x5world::run(mod, base, failure, [&](const x5world::Session &s) {
        *out = s.get<float (*)(CvGlobals *)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc);
    });
}
