//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "city_lifecycle_sdk.h"
#include "CvCity.h"
#include "CvGameAI.h"
#include "CvInfos.h"
#include "CvMap.h"
#include "CvPlot.h"



extern "C" int x5_city_map_plot_v1(void* module, void* base, int32_t x, int32_t y,
                                  uintptr_t* out, x5_failure* error) {
    return x5world::run(module, base, error, [&](const x5world::Session& s) {
        if (!out) throw std::runtime_error("City map plot lacks its output");
        auto& map = s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
        auto* plot = s.get<CvPlot*(*)(const CvMap*,int,int)>("_ZNK5CvMap4plotEii")(&map,x,y);
        *out = reinterpret_cast<uintptr_t>(plot);
    });
}
extern "C" int x5_city_active_team_v1(void* module, void* base, int32_t* out, x5_failure* error) {
    return x5world::run(module, base, error, [&](const x5world::Session& s) {
        if (!out) throw std::runtime_error("City active team lacks its output");
        auto& game = s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        *out = int32_t(s.get<TeamTypes(*)(const CvGame*)>("_ZNK6CvGame13getActiveTeamEv")(&game));
    });
}
extern "C" int x5_city_plot_bonus_v1(void* module, void* base, uintptr_t address,
                                    int32_t team, int32_t* out, x5_failure* error) {
    return x5world::run(module, base, error, [&](const x5world::Session& s) {
        const auto* plot = reinterpret_cast<const CvPlot*>(address);
        if (!plot || !out) throw std::runtime_error("City bonus getter lacks its actual plot");
        *out = int32_t(s.get<BonusTypes(*)(const CvPlot*,TeamTypes)>("_ZNK6CvPlot12getBonusTypeE9TeamTypes")(plot,TeamTypes(team)));
    });
}
extern "C" int x5_city_found_time_v1(void* module, void* base, int32_t* out, x5_failure* error) {
    return x5world::run(module, base, error, [&](const x5world::Session& s) {
        if (!out) throw std::runtime_error("City FOUND time lacks its output");
        auto& found = s.get<CvMissionInfo&(*)(CvGlobals*,MissionTypes)>("_ZN9CvGlobals14getMissionInfoE12MissionTypes")(s.gc,MISSION_FOUND);
        *out = int32_t(s.get<int(*)(const CvMissionInfo*)>("_ZNK13CvMissionInfo7getTimeEv")(&found));
    });
}
extern "C" int x5_city_set_layout_dirty_v1(void* module, void* base, uintptr_t address,
                                          uint8_t dirty, x5_failure* error) {
    return x5world::run(module, base, error, [&](const x5world::Session& s) {
        auto* city = reinterpret_cast<CvCity*>(address);
        if (!city) throw std::runtime_error("City dirty setter lacks its SDK receiver");
        s.get<void(*)(CvCity*,bool)>("_ZN6CvCity14setLayoutDirtyEb")(city,dirty != 0);
    });
}
