//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "entity_spatial_world.h"
#include "world_bridge.hpp"
#include "CvMap.h"



extern "C" int x5_entity_spatial_map_v1(void *mod, void *base,
                                       x5_entity_spatial_map *out, x5_failure *failure) {
    return x5world::run(mod, base, failure, [&](const x5world::Session &s) {
        auto map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv");
        out->width = static_cast<uint32_t>(s.get<int (*)(const CvMap *)>(
            "_ZNK5CvMap12getGridWidthEv")(&map(s.gc)));
        out->height = static_cast<uint32_t>(s.get<int (*)(const CvMap *)>(
            "_ZNK5CvMap13getGridHeightEv")(&map(s.gc)));
        out->plot_size = s.get<float (*)(CvGlobals *)>(
            "_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc);
    });
}
