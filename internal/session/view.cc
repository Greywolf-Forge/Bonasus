//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "view.h"
#include "CvGameAI.h"
#include "CvMap.h"
#include "CvPlot.h"
using namespace x5world;



extern "C" int x5_view_v1(void *mod, void *base, x5_perspective *out, uint8_t *states, size_t n,
                          x5_failure *f) {
    return run(mod, base, f, [&](const Session &s) {
        auto &game = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
        auto active = s.get<PlayerTypes (*)(const CvGame *)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        out->player = active;
        out->team = NO_TEAM;
        if (active == NO_PLAYER)
            return;
        const auto count = s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
        if (active < 0 || active >= count)
            throw std::runtime_error("invalid active SDK player");
        auto team = s.get<TeamTypes (*)(const CvInitCore *, PlayerTypes)>(
            "_ZNK10CvInitCore7getTeamE11PlayerTypes")(&s.core(), active);
        if (team < 0 || team >= s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals12getMAX_TEAMSEv")(s.gc))
            throw std::runtime_error("active player has no SDK team");
        out->team = team;
        out->width = s.get<int (*)(const CvMap *)>("_ZNK5CvMap12getGridWidthEv")(&map);
        out->height = s.get<int (*)(const CvMap *)>("_ZNK5CvMap13getGridHeightEv")(&map);
        out->wrap_x = s.wrapsX(map);
        out->wrap_y = s.wrapsY(map);
        out->remembered_light = s.floatDefine("FOW_WAS_VISIBLE_COLOR");
        if (!states)
            return;
        if (out->width < 1 || out->height < 1 || size_t(out->width) * out->height != n)
            throw std::runtime_error("visibility dimensions changed");
        auto plot = s.get<CvPlot *(*)(const CvMap *, int)>("_ZNK5CvMap11plotByIndexEi");
        using Visibility = bool (*)(const CvPlot *, TeamTypes, bool);
        auto visible = s.get<Visibility>("_ZNK6CvPlot9isVisibleE9TeamTypesb");
        auto explored = s.get<Visibility>("_ZNK6CvPlot10isRevealedE9TeamTypesb");
        for (size_t i = 0; i < n; ++i) {
            auto *p = plot(&map, int(i));
            if (!p)
                throw std::runtime_error("map has no plot for active view");
            states[i] = visible(p, team, false) ? 2 : explored(p, team, false) ? 1 : 0;
        }
    });
}
