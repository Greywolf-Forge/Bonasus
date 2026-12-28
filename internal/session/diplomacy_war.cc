//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "world_bridge.hpp"
#include "diplomacy_war.h"
#include "CvGameAI.h"

extern "C" int x5_diplo_war_active_team_v1(void *mod, void *base, int32_t *out, x5_failure *f) {
    return x5world::run(mod, base, f, [&](const x5world::Session &s) {
        auto &game = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
        *out = s.get<TeamTypes (*)(const CvGame *)>("_ZNK6CvGame13getActiveTeamEv")(&game);
    });
}
