//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "world_bridge.hpp"
#include "diplomacy_opening.h"
#include "CvGameAI.h"
#include "CvPlayerAI.h"
#include "CvTeamAI.h"
#include "CvMessageControl.h"

namespace {
CvPlayerAI *borrow(void *value) {
    if (!value) throw std::runtime_error("diplomacy opening lost its actual player receiver");
    return static_cast<CvPlayerAI *>(value);
}
}

extern "C" int x5_diplo_open_active_v1(void *mod, void *base, int32_t *out, x5_failure *f) {
    return x5world::run(mod, base, f, [&](const x5world::Session &s) {
        auto &game = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
        *out = s.get<PlayerTypes (*)(const CvGame *)>("_ZNK6CvGame15getActivePlayerEv")(&game);
    });
}
extern "C" int x5_diplo_open_player_v1(void *mod, void *base, int32_t id, void **out, x5_failure *f) {
    return x5world::run(mod, base, f, [&](const x5world::Session &s) {
        if (id < 0) throw std::runtime_error("diplomacy opening player is NO_PLAYER");


        *out = &s.get<CvPlayerAI &(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(id));
    });
}
extern "C" int x5_diplo_open_player_query_v1(void *mod, void *base, int32_t op,
    void *receiver, int32_t other, int32_t *out, x5_failure *f) {
    return x5world::run(mod, base, f, [&](const x5world::Session &s) {
        auto *player = borrow(receiver);
        switch (op) {
        case X5_DIPLO_OPEN_CONTACT:
            *out = s.get<bool (*)(const CvPlayer *, PlayerTypes)>("_ZNK8CvPlayer10canContactE11PlayerTypes")(player, PlayerTypes(other)); break;
        case X5_DIPLO_OPEN_GREETING:
            *out = s.get<DiploCommentTypes (*)(const CvPlayerAI *, PlayerTypes)>("_ZNK10CvPlayerAI14AI_getGreetingE11PlayerTypes")(player, PlayerTypes(other)); break;
        case X5_DIPLO_OPEN_TEAM:
            *out = s.get<TeamTypes (*)(const CvPlayer *)>("_ZNK8CvPlayer7getTeamEv")(player); break;
        case X5_DIPLO_OPEN_WILLING:
            *out = s.get<bool (*)(const CvPlayerAI *, PlayerTypes)>("_ZNK10CvPlayerAI18AI_isWillingToTalkE11PlayerTypes")(player, PlayerTypes(other)); break;
        default: throw std::runtime_error("unknown diplomacy opening player operation");
        }
    });
}
extern "C" int x5_diplo_open_team_query_v1(void *mod, void *base, int32_t op,
    int32_t first, int32_t second, int32_t *out, x5_failure *f) {
    return x5world::run(mod, base, f, [&](const x5world::Session &s) {
        if (first < 0 || second < 0) throw std::runtime_error("diplomacy opening team is NO_TEAM");
        auto &team = s.get<CvTeamAI &(*)(TeamTypes)>("_ZN8CvTeamAI13getTeamNonInlE9TeamTypes")(TeamTypes(first));
        switch (op) {
        case X5_DIPLO_OPEN_CAN_DECLARE:
            *out = s.get<bool (*)(const CvTeam *, TeamTypes)>("_ZNK6CvTeam13canDeclareWarE9TeamTypes")(&team, TeamTypes(second)); break;
        case X5_DIPLO_OPEN_AT_WAR:
            *out = s.get<bool (*)(const CvTeam *, TeamTypes)>("_ZNK6CvTeam7isAtWarE9TeamTypes")(&team, TeamTypes(second)); break;
        default: throw std::runtime_error("unknown diplomacy opening team operation");
        }
    });
}
extern "C" int x5_diplo_open_trade_v1(void *mod, void *base, void *receiver,
    int32_t other, x5_trade_row_v1 row, int32_t *out, x5_failure *f) {
    return x5world::run(mod, base, f, [&](const x5world::Session &s) {
        TradeData value{TradeableItems(row.item), row.data, row.offering != 0, row.hidden != 0};
        *out = s.get<bool (*)(const CvPlayer *, PlayerTypes, TradeData, bool)>(
            "_ZNK8CvPlayer12canTradeItemE11PlayerTypes9TradeDatab")(borrow(receiver), PlayerTypes(other), value, false);
    });
}
extern "C" int x5_diplo_open_type_v1(void *mod, void *base, const char *key,
    int32_t *out, x5_failure *f) {
    return x5world::run(mod, base, f, [&](const x5world::Session &s) {
        *out = s.get<int (*)(const CvGlobals *, const char *, bool)>(
            "_ZNK9CvGlobals20getInfoTypeForStringEPKcb")(s.gc, key, false);
    });
}

extern "C" int x5_diplo_declare_war_v1(void *mod, void *base, int32_t rival, x5_failure *f) {
    return x5world::run(mod, base, f, [&](const x5world::Session &s) {
        auto &control=s.get<CvMessageControl&(*)()>("_ZN16CvMessageControl11getInstanceEv")();
        s.get<void(*)(CvMessageControl*,TeamTypes,bool)>("_ZN16CvMessageControl13sendChangeWarE9TeamTypesb")(
            &control,TeamTypes(rival),true);
    });
}
