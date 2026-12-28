//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "CvPlayerAI.h"
#include "CvGameAI.h"
#include "entities.h"
#include "CvSelectionGroup.h"
#include "CvUnit.h"



extern "C" int x5_entity_source_v1(void *mod, void *base, uintptr_t id, int op, int request, int selected, int resolve,
                                   x5_motion_source *out, x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &s) {
        auto *u = reinterpret_cast<CvUnit *>(id);
        out->owner = s.get<PlayerTypes (*)(const CvUnit *)>("_ZNK6CvUnit8getOwnerEv")(u);
        out->id = s.get<int (*)(const CvUnit *)>("_ZNK6CvUnit5getIDEv")(u);
        const auto unitXY = s.units();
        out->x = unitXY.x(u);
        out->y = unitXY.y(u);
        out->group = s.get<int (*)(const CvUnit *)>("_ZNK6CvUnit10getGroupIDEv")(u);
        out->idle = MISSION_IDLE;
        out->fortify = MISSION_FORTIFY;
        out->build_order = MISSION_BUILD;
        out->build = NO_BUILD;
        out->build_mission = NO_MISSION;
        out->build_event = ENTITY_EVENT_NONE;
        if (out->owner == NO_PLAYER || out->group < 0)
            return;
        auto *g = s.get<CvSelectionGroup *(*)(const CvUnit *)>("_ZNK6CvUnit8getGroupEv")(u);
        if (!g)
            throw std::runtime_error("live unit refers to a missing SDK group");
        out->timer = s.get<int (*)(const CvSelectionGroup *)>("_ZNK16CvSelectionGroup15getMissionTimerEv")(g);
        out->busy = s.get<bool (*)(CvSelectionGroup *)>("_ZN16CvSelectionGroup6isBusyEv")(g);
        if (!resolve || op != X5_M_NOTIFY || (request != NO_MISSION && request != MISSION_BUILD))
            return;
        if (request == NO_MISSION) {
            out->waiting = s.get<bool (*)(const CvUnit *)>("_ZNK6CvUnit9isWaitingEv")(u);
            if (out->waiting && !selected)
                return;
        }
        const auto build = s.get<BuildTypes (*)(const CvUnit *)>("_ZNK6CvUnit12getBuildTypeEv")(u);
        out->build = build;
        if (build == NO_BUILD)
            return;
        if (build < 0 || build >= s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals16getNumBuildInfosEv")(s.gc))
            throw std::runtime_error("entity build outside current SDK catalog");
        auto &info = s.get<CvBuildInfo &(*)(CvGlobals *, BuildTypes)>(
            "_ZN9CvGlobals12getBuildInfoE10BuildTypes")(s.gc, build);
        out->build_mission =
            s.get<int (*)(const CvBuildInfo *)>("_ZNK11CvBuildInfo14getMissionTypeEv")(&info);
        out->build_event = s.get<int (*)(const CvBuildInfo *)>("_ZNK11CvBuildInfo14getEntityEventEv")(&info);
    });
}
extern "C" int x5_entity_event_v1(void *mod, void *base, int mission, int32_t *event, int32_t *ticks,
                                  x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &s) {
        int count = s.get<int (*)(const CvGlobals *)>("_ZNK9CvGlobals18getNumMissionInfosEv")(s.gc);
        if (mission < 0 || mission >= count)
            throw std::runtime_error("notification outside current SDK mission catalog");
        auto &info = s.get<CvMissionInfo &(*)(CvGlobals *, MissionTypes)>(
            "_ZN9CvGlobals14getMissionInfoE12MissionTypes")(s.gc, static_cast<MissionTypes>(mission));
        *event = s.get<EntityEventTypes (*)(const CvMissionInfo *)>("_ZNK13CvMissionInfo14getEntityEventEv")(
            &info);
        *ticks = s.get<int (*)(const CvMissionInfo *)>("_ZNK13CvMissionInfo7getTimeEv")(&info);
    });
}

extern "C" int x5_entity_era_v1(void *mod, void *base, uintptr_t object,
                                int32_t *current, size_t *eras,
                                x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &s) {
        auto *unit = reinterpret_cast<const CvUnit *>(object);
        auto owner = s.get<PlayerTypes (*)(const CvUnit *)>(
            "_ZNK6CvUnit8getOwnerEv")(unit);
        int slots = s.get<int (*)(CvGlobals *)>(
            "_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
        if (owner < 0 || owner >= slots)
            throw std::runtime_error("SDK era update has no unit owner");
        auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
            "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(owner);
        *current = s.get<EraTypes (*)(const CvPlayer *)>(
            "_ZNK8CvPlayer13getCurrentEraEv")(&player);
        *eras = s.infos<CvEraInfo>("_ZN9CvGlobals10getEraInfoEv").size();
    });
}

extern "C" int x5_move_timing_v1(void *mod,void *base,uintptr_t entity,int combat,
                                 float *speed,float *pad,int *quick,x5_failure *err) {
    return x5world::run(mod,base,err,[&](const x5world::Session &s) {
        const auto *unit=reinterpret_cast<const CvUnit*>(entity);
        *pad=combat?0:s.get<float(*)(const CvUnit*)>("_ZNK6CvUnit19getAnimationPadTimeEv")(unit);
        *speed=s.get<float(*)(const CvUnit*)>("_ZNK6CvUnit20getAnimationMaxSpeedEv")(unit);
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto player=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        if(player==NO_PLAYER) throw std::runtime_error("ExecuteMove without active player");
        auto &owner=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(player);
        *quick=s.get<bool(*)(const CvPlayer*,PlayerOptionTypes)>("_ZNK8CvPlayer8isOptionE17PlayerOptionTypes")(&owner,PLAYEROPTION_QUICK_MOVES);
    });
}
