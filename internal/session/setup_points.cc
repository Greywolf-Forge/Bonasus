//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "setup_points.h"

extern "C" int x5_advanced_option_v1(void) { return GAMEOPTION_ADVANCED_START; }

extern "C" int x5_preview_points_v1(void *module, void *base, int world, int era,
                                    int speed, int32_t *points, x5_failure *error) {
    return x5world::run(module, base, error, [&](const x5world::Session &s) {
        if (!s.infos<CvWorldInfo>("_ZN9CvGlobals12getWorldInfoEv").at(world) ||
            !s.infos<CvEraInfo>("_ZN9CvGlobals10getEraInfoEv").at(era) ||
            !s.infos<CvGameSpeedInfo>("_ZN9CvGlobals16getGameSpeedInfoEv").at(speed))
            throw std::runtime_error("unavailable SDK Advanced Start setting");
        auto reset = s.get<void (*)(CvInitCore *)>("_ZN10CvInitCore24resetAdvancedStartPointsEv");
        auto &draft = s.core("_ZN9CvGlobals14getIniInitCoreEv");


        struct Restore {
            CvInitCore &core;
            WorldSizeTypes world;
            EraTypes era;
            GameSpeedTypes speed;
            int points;
            ~Restore() {
                core.setWorldSize(world);
                core.setEra(era);
                core.setGameSpeed(speed);
                core.setNumAdvancedStartPoints(points);
            }
        } restore{draft, draft.getWorldSize(), draft.getEra(), draft.getGameSpeed(),
                  draft.getNumAdvancedStartPoints()};
        draft.setWorldSize(static_cast<WorldSizeTypes>(world));
        draft.setEra(static_cast<EraTypes>(era));
        draft.setGameSpeed(static_cast<GameSpeedTypes>(speed));
        reset(&draft);
        *points = draft.getNumAdvancedStartPoints();
    });
}
