//go:build bts319 && linux && amd64 && cgo

#include "setup.h"
#include "finders.h"
#include "world_bridge.hpp"
#include "xml_reset.hpp"
#include "CvEventReporter.h"
#include "CvGameAI.h"
#include "CvMap.h"
#include "CvPlayerAI.h"
#include "CvTeamAI.h"

using namespace x5world;



extern "C" int x5_world_to_menu_v1(void *module, void *base, x5_failure *err) {
    return run(module, base, err, [](const Session &s) {
        auto game = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv");
        auto map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv");
        auto team = s.get<CvTeamAI &(*)(TeamTypes)>("_ZN8CvTeamAI13getTeamNonInlE9TeamTypes");
        auto player = s.get<CvPlayerAI &(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes");
        auto plots = s.get<int (*)(const CvMap *)>("_ZNK5CvMap8numPlotsEv");
        auto ready = s.get<bool (*)(const CvGame *)>("_ZNK6CvGame18isFinalInitializedEv");
        auto units = s.get<int (*)(const CvPlayer *)>("_ZNK8CvPlayer11getNumUnitsEv");
        auto cities = s.get<int (*)(const CvPlayer *)>("_ZNK8CvPlayer12getNumCitiesEv");
        auto popups = s.get<const CvPopupQueue &(*)(const CvPlayer *)>("_ZNK8CvPlayer9getPopupsB5cxx11Ev");
        const int nt = s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals12getMAX_TEAMSEv")(s.gc);
        const int np = s.playerCount();
        CvInitCore *cores[] = {&s.core(), &s.core("_ZN9CvGlobals17getLoadedInitCoreEv"),
                               &s.core("_ZN9CvGlobals14getIniInitCoreEv")};
        auto *utility = s.get<CvDLLUtilityIFaceBase *(*)(CvGlobals *)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
        auto *g = &game(s.gc);
        auto *m = &map(s.gc);
        const auto type = cores[0]->getType();
        if ((type != GAME_SP_NEW && type != GAME_SP_SCENARIO && type != GAME_SP_LOAD) ||
            !ready(g) || plots(m) <= 0 || nt <= 0 || np <= 0)
            throw std::runtime_error("SDK menu reset requires a complete single-player world");



        auto init = s.get<void (*)(CvInitCore *, GameMode)>("_ZN10CvInitCore4initE8GameMode");
        auto &reporter = s.get<CvEventReporter &(*)()>("_ZN15CvEventReporter11getInstanceEv")();
        auto stats = s.get<void (*)(CvEventReporter *)>("_ZN15CvEventReporter15resetStatisticsEv");
        auto resetGame = s.get<void (*)(CvGame *, HandicapTypes, bool)>("_ZN6CvGame5resetE13HandicapTypesb");
        auto resetMap = s.get<void (*)(CvMap *, CvMapInitData *)>("_ZN5CvMap5resetEP13CvMapInitData");
        auto resetTeam = s.get<void (*)(CvTeam *, TeamTypes, bool)>("_ZN6CvTeam5resetE9TeamTypesb");
        auto resetPlayer = s.get<void (*)(CvPlayer *, PlayerTypes, bool)>("_ZN8CvPlayer5resetE11PlayerTypesb");
        std::vector<CvTeamAI *> teams(nt);
        std::vector<CvPlayerAI *> players(np);
        for (int i = 0; i < nt; ++i)
            teams[i] = &team(TeamTypes(i));
        for (int i = 0; i < np; ++i)
            players[i] = &player(PlayerTypes(i));

        for (auto *core : cores)
            init(core, GAMEMODE_NORMAL);
        stats(&reporter);
        x5xml::gameReset([&]{
            resetGame(g, NO_HANDICAP, false);
        });
        CvMapInitData empty;
        resetMap(m, &empty);
        for (int i = 0; i < nt; ++i)
            resetTeam(teams[i], TeamTypes(i), false);
        for (int i = 0; i < np; ++i)
            resetPlayer(players[i], PlayerTypes(i), false);

        x5_finders_end_world(utility->getFAStarIFace());
        if (&game(s.gc) != g || &map(s.gc) != m || ready(g) || plots(m) != 0)
            throw std::runtime_error("SDK menu reset did not retire the world");
        for (auto *core : cores)
            if (core->getMode() != GAMEMODE_NORMAL || core->getType() != GAME_NONE ||
                core->getActivePlayer() != NO_PLAYER)
                throw std::runtime_error("SDK menu reset retained an active InitCore");
        for (int i = 0; i < nt; ++i)
            if (&team(TeamTypes(i)) != teams[i])
                throw std::runtime_error("SDK menu reset replaced a team");
        for (int i = 0; i < np; ++i) {
            auto *p = players[i];
            if (&player(PlayerTypes(i)) != p || units(p) || cities(p) || !popups(p).empty())
                throw std::runtime_error("SDK menu reset left a player in use");
        }
    });
}
