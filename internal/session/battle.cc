//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "battle.h"
#include "CvStructs.h"
#include "CvUnit.h"
#include "CvPlot.h"
#include <cmath>
#include <cstdlib>
namespace {
using x5world::Session;
void readBattle(const Session &s, const CvBattleDefinition *b, x5_battle_copy &out) {
    static_assert(BATTLE_UNIT_COUNT == 2 && BATTLE_TIME_COUNT == 3);
    auto damage = s.get<int (*)(const CvBattleDefinition *, BattleUnitTypes, BattleTimeTypes)>(
        "_ZNK18CvBattleDefinition9getDamageE15BattleUnitTypes15BattleTimeTypes");
    auto strikes = s.get<int (*)(const CvBattleDefinition *, BattleUnitTypes)>(
        "_ZNK18CvBattleDefinition15getFirstStrikesE15BattleUnitTypes");
    for (int i = 0; i < BATTLE_UNIT_COUNT; i++) {
        out.first_strikes[i] = strikes(b, BattleUnitTypes(i));
        for (int t = 0; t < BATTLE_TIME_COUNT; t++)
            out.damage[i][t] = damage(b, BattleUnitTypes(i), BattleTimeTypes(t));
    }
    out.advance =
        s.get<bool (*)(const CvBattleDefinition *)>("_ZNK18CvBattleDefinition15isAdvanceSquareEv")(b);
    out.ranged =
        s.get<int (*)(const CvBattleDefinition *)>("_ZNK18CvBattleDefinition18getNumRangedRoundsEv")(b);
    out.melee =
        s.get<int (*)(const CvBattleDefinition *)>("_ZNK18CvBattleDefinition17getNumMeleeRoundsEv")(b);
    out.count =
        s.get<int (*)(const CvBattleDefinition *)>("_ZNK18CvBattleDefinition18getNumBattleRoundsEv")(b);
    if (out.count < 0)
        throw std::runtime_error("negative SDK battle round count");
    auto at = s.get<const CvBattleRound &(*)(const CvBattleDefinition *, int)>(
        "_ZNK18CvBattleDefinition14getBattleRoundEi");
    auto ranged = s.get<bool (*)(const CvBattleRound *)>("_ZNK13CvBattleRound13isRangedRoundEv");
    auto wave = s.get<int (*)(const CvBattleRound *)>("_ZNK13CvBattleRound11getWaveSizeEv");
    auto killed = s.get<int (*)(const CvBattleRound *, BattleUnitTypes)>(
        "_ZNK13CvBattleRound12getNumKilledE15BattleUnitTypes");
    auto alive = s.get<int (*)(const CvBattleRound *, BattleUnitTypes)>(
        "_ZNK13CvBattleRound11getNumAliveE15BattleUnitTypes");
    std::unique_ptr<x5_battle_round, decltype(&std::free)> rows(
        static_cast<x5_battle_round *>(std::calloc(size_t(out.count), sizeof(x5_battle_round))), std::free);
    if (out.count && !rows)
        throw std::bad_alloc();
    for (int i = 0; i < out.count; i++) {
        const auto &round = at(b, i);
        auto &r = rows.get()[i];
        r.ranged = ranged(&round);
        r.wave = wave(&round);
        for (int j = 0; j < BATTLE_UNIT_COUNT; j++) {
            r.killed[j] = killed(&round, BattleUnitTypes(j));
            r.alive[j] = alive(&round, BattleUnitTypes(j));
        }
    }
    out.rounds = rows.release();
}
}
extern "C" int x5_battle_read(void *mod, void *base, void *borrowed, x5_battle_copy *out, x5_failure *err) {
    return x5world::run(mod, base, err, [&](const Session &s) {
        auto *m = static_cast<const CvMissionDefinition *>(borrowed);
        if (!m)
            throw std::runtime_error("null SDK mission definition");
        const auto type = s.get<MissionTypes (*)(const CvMissionDefinition *)>(
            "_ZNK19CvMissionDefinition14getMissionTypeEv")(m);
        out->mission = type;
        out->seconds =
            s.get<float (*)(const CvMissionDefinition *)>("_ZNK19CvMissionDefinition14getMissionTimeEv")(m);
        if (!std::isfinite(out->seconds) || out->seconds < 0)
            throw std::runtime_error("invalid SDK mission duration");
        auto unit = s.get<CvUnit *(*)(const CvMissionDefinition *, BattleUnitTypes)>(
            "_ZNK19CvMissionDefinition7getUnitE15BattleUnitTypes");
        auto owner = s.get<PlayerTypes (*)(const CvUnit *)>("_ZNK6CvUnit8getOwnerEv");
        auto id = s.get<int (*)(const CvUnit *)>("_ZNK6CvUnit5getIDEv");
        for (int i = 0; i < BATTLE_UNIT_COUNT; i++) {
            auto *u = unit(m, BattleUnitTypes(i));
            if (u) {
                out->units[i] = u->getEntity();
                out->sdk_units[i] = reinterpret_cast<uintptr_t>(u);
                out->owner[i] = owner(u);
                out->id[i] = id(u);
            } else {
                out->owner[i] = NO_PLAYER;
                out->id[i] = -1;
            }
        }
        auto *plot =
            s.get<const CvPlot *(*)(const CvMissionDefinition *)>("_ZNK19CvMissionDefinition7getPlotEv")(m);
        const auto xy = s.plots();
        out->has_plot = plot != nullptr;
        out->plot = reinterpret_cast<uintptr_t>(plot);
        out->x = plot ? xy.x(plot) : -1;
        out->y = plot ? xy.y(plot) : -1;


        switch (type) {
        case MISSION_BEGIN_COMBAT:
            out->kind = X5_DEF_BATTLE;
            readBattle(s, static_cast<const CvBattleDefinition *>(m), *out);
            break;
        case MISSION_AIRSTRIKE:
        case MISSION_PARADROP:
        case MISSION_AIRPATROL:
        case MISSION_RECON:
        case MISSION_AIRBOMB: {
            out->kind = X5_DEF_AIR;
            auto damage = s.get<int (*)(const CvAirMissionDefinition *, BattleUnitTypes)>(
                "_ZNK22CvAirMissionDefinition9getDamageE15BattleUnitTypes");
            for (int i = 0; i < BATTLE_UNIT_COUNT; i++)
                out->air_damage[i] =
                    damage(static_cast<const CvAirMissionDefinition *>(m), BattleUnitTypes(i));
            break;
        }
        case MISSION_GOLDEN_AGE:
        case MISSION_CAPTURED:
        case MISSION_SURRENDER:
        case MISSION_NUKE:
        case MISSION_BOMBARD:
        case MISSION_PILLAGE:
        case MISSION_RANGE_ATTACK:
            out->kind = X5_DEF_BASE;
            break;
        default:
            throw std::runtime_error("unknown SDK mission definition layout");
        }
    });
}
