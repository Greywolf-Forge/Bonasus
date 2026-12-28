//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "ground_input.h"
#include "engine.h"
#include "CvEventReporter.h"
#include "CvMap.h"
#include "CvPlot.h"
CvPlot *x5_ground_pick(uintptr_t owner, void *mod, void *base, int x, int y,
                       NiPoint3 &point) {
    x5_ground_hit hit{};
    int outcome;
    {
        x5abi::HostCallback host;
        outcome = x5_project_ground(owner, x, y, &hit);
    }
    if (outcome < 0)
        throw std::runtime_error("no current world projection for SDK ray");
    if (!outcome)
        return nullptr;
    x5world::Session s(mod, base);
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    if (s.get<int (*)(const CvMap *)>("_ZNK5CvMap12getGridWidthEv")(&map) !=
            hit.width ||
        s.get<int (*)(const CvMap *)>("_ZNK5CvMap13getGridHeightEv")(&map) !=
            hit.height)
        throw std::runtime_error("changed SDK map during input");
    if (hit.has_point) {
        point.x = hit.point[0];
        point.y = hit.point[1];
        point.z = hit.point[2];
    } else {


        float size =
            s.get<float (*)(CvGlobals *)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc);
        point.x = (hit.grid_x - hit.width * 0.5f) * size;
        point.y = (hit.grid_y - hit.height * 0.5f) * size;
        {
            x5abi::HostCallback host;
            if (!x5_engine_height(owner, point.x, point.y, 0.0f, false, &point.z))
                throw std::runtime_error("world input terrain sampling failed");
        }
    }
    return s.get<CvPlot *(*)(CvMap *, float, float)>("_ZN5CvMap11pointToPlotEff")(&map, point.x, point.y);
}
extern "C" int x5_report_key(void *mod, void *base, int event, int key, int x,
                             int y, int *consumed, x5_failure *f) {
    return x5world::run(mod, base, f, [&](const x5world::Session &s) {
        auto &reporter = s.get<CvEventReporter &(*)()>(
            "_ZN15CvEventReporter11getInstanceEv")();
        *consumed = s.get<bool (*)(CvEventReporter *, int, int, int, int)>(
            "_ZN15CvEventReporter8kbdEventEiiii")(&reporter, event, key, x, y);
    });
}
