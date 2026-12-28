//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "globe_view_sdk.h"
#include "world_bridge.hpp"
#include "CvGameAI.h"
#include "CvMap.h"
#include <cstring>
#include <stdexcept>

static_assert(sizeof(bool) == sizeof(uint8_t));

extern "C" int x5_globe_view_active_team_v1(void *module, void *base,
                                            int32_t *out, x5_failure *failure) {
    return x5world::run(module, base, failure, [&](const x5world::Session &s) {
        if (!out) throw std::runtime_error("Globe active-team getter has no output");
        auto &game = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
        *out = static_cast<int32_t>(s.get<TeamTypes (*)(const CvGame *)>(
            "_ZNK6CvGame13getActiveTeamEv")(&game));
    });
}





extern "C" int x5_globe_view_configuration_v1(void *module, void *base,
                                               int32_t team, uint8_t *stars,
                                               uint8_t *round, x5_failure *failure) {
    return x5world::run(module, base, failure, [&](const x5world::Session &s) {
        if (!stars || !round) throw std::runtime_error("Globe configuration has no actual out-cells");
        auto &game = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto call = s.get<void (*)(CvGame *, TeamTypes, bool &, bool &)>(
            "_ZN6CvGame35getGlobeviewConfigurationParametersE9TeamTypesRbS1_");
        bool nativeStars;
        std::memcpy(&nativeStars, stars, sizeof(nativeStars));
        bool nativeRound;
        try {
            call(&game, static_cast<TeamTypes>(team), nativeStars, nativeRound);
        } catch (...) {
            std::memcpy(stars, &nativeStars, sizeof(nativeStars));
            throw;
        }
        std::memcpy(stars, &nativeStars, sizeof(nativeStars));
        std::memcpy(round, &nativeRound, sizeof(nativeRound));
    });
}



extern "C" int x5_globe_view_is_wrap_v1(void *module, void *base,
                                        uint8_t *out, x5_failure *failure) {
    return x5world::run(module, base, failure, [&](const x5world::Session &s) {
        if (!out) throw std::runtime_error("Globe isWrap getter has no output");
        auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
        const bool value = s.wraps(map);
        std::memcpy(out, &value, sizeof(value));
    });
}
