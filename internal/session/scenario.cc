//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "finders.h"
#include "scenario.h"
#include "CvDLLUtilityIFaceBase.h"
#include <algorithm>
using namespace x5world;

extern "C" int x5_scenario_schema_v1(void *mod, void *base,
                                     x5_scenario_schema *out, x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    auto &c = s.core();
    *out = {s.get<int (*)(const CvGlobals *)>(
                "_ZNK9CvGlobals16getMaxCivPlayersEv")(s.gc),
            s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals16getMAX_CIV_TEAMSEv")(s.gc),
            s.gameOptionCount(),
            NUM_MPOPTION_TYPES,
            NUM_FORCECONTROL_TYPES,
            s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals19getNumCalendarInfosEv")(
                s.gc),
            s.get<int &(*)(CvGlobals *)>("_ZN9CvGlobals19getNumArtStyleTypesEv")(
                s.gc),
            c.getEra(),
            c.getGameSpeed(),
            s.get<int (*)(const CvGlobals *, const char *)>(
                "_ZNK9CvGlobals12getDefineINTEPKc")(s.gc, "STANDARD_HANDICAP"),
            SS_OPEN,
            SS_COMPUTER,
            SS_TAKEN};
  });
}
extern "C" int x5_scenario_game_v1(void *mod, void *base, x5_scenario_game *v,
                                   const x5_wide *name, size_t n,
                                   int no_players, const uint8_t *options,
                                   size_t no, const uint8_t *mp, size_t nm,
                                   const uint8_t *controls, size_t nc,
                                   const uint8_t *victories, size_t nv,
                                   x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    auto &active = s.core();
    if (active.getType() != GAME_NONE || !n)
      throw std::runtime_error("scenario requires a fresh SDK InitCore");
    s.get<void (*)(CvInitCore *, GameType)>(
        "_ZN10CvInitCore7setTypeE8GameType")(&active, GAME_SP_SCENARIO);
    const auto path =
        CvWString(std::wstring(reinterpret_cast<const wchar_t *>(name), n));
    s.get<void (*)(CvInitCore *, const CvWString &)>(
        "_ZN10CvInitCore16setMapScriptNameERK9CvWString")(&active, path);
    auto option = s.get<void (*)(CvInitCore *, GameOptionTypes, bool)>(
        "_ZN10CvInitCore9setOptionE15GameOptionTypesb");
    auto multiplayer =
        s.get<void (*)(CvInitCore *, MultiplayerOptionTypes, bool)>(
            "_ZN10CvInitCore11setMPOptionE22MultiplayerOptionTypesb");
    auto force = s.get<void (*)(CvInitCore *, ForceControlTypes, bool)>(
        "_ZN10CvInitCore15setForceControlE17ForceControlTypesb");
    auto set_victories = s.get<void (*)(CvInitCore *, int, const bool *)>(
        "_ZN10CvInitCore12setVictoriesEiPKb");
    auto reset =
        s.get<void (*)(CvInitCore *)>("_ZN10CvInitCore12resetPlayersEv");
    auto wins = std::make_unique<bool[]>(nv);
    for (size_t i = 0; i < nv; i++)
      wins[i] = victories[i] != 0;
    for (auto *c : {&s.core("_ZN9CvGlobals17getLoadedInitCoreEv"), &active}) {
      c->setWorldSize(WorldSizeTypes(v->world));
      c->setClimate(ClimateTypes(v->climate));
      c->setSeaLevel(SeaLevelTypes(v->sea));
      c->setEra(EraTypes(v->era));
      c->setGameSpeed(GameSpeedTypes(v->speed));
      c->setCalendar(CalendarTypes(v->calendar));
      c->setGameTurn(v->turn);
      c->setMaxTurns(v->max_turns);
      c->setMaxCityElimination(v->elimination);
      c->setNumAdvancedStartPoints(v->advanced);
      c->setTargetScore(v->score);
      for (size_t i = 0; i < no; i++)
        option(c, GameOptionTypes(i), options[i] != 0);
      for (size_t i = 0; i < nm; i++)
        multiplayer(c, MultiplayerOptionTypes(i), mp[i] != 0);
      for (size_t i = 0; i < nc; i++)
        force(c, ForceControlTypes(i), controls[i] != 0);
      set_victories(c, nv, wins.get());
      reset(c);
    }
    active.setWBMapNoPlayers(no_players != 0);
    active.setMapRandSeed(v->map_seed);
    active.setSyncRandSeed(v->sync_seed);
  });
}
extern "C" int x5_scenario_player_v1(void *mod, void *base, int32_t slot,
                                     const int32_t *v, const x5_wide *names,
                                     size_t count, int setup_status,
                                     int final_status, int active_only,
                                     x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    const auto id = PlayerTypes(slot);
    auto &active = s.core();
    using Text = void (*)(CvInitCore *, PlayerTypes, const CvWString &);
    Text labels[] = {
        s.get<Text>(
            "_ZN10CvInitCore17setCivDescriptionE11PlayerTypesRK9CvWString"),
        s.get<Text>(
            "_ZN10CvInitCore15setCivShortDescE11PlayerTypesRK9CvWString"),
        s.get<Text>("_ZN10CvInitCore13setLeaderNameE11PlayerTypesRK9CvWString"),
        s.get<Text>(
            "_ZN10CvInitCore15setCivAdjectiveE11PlayerTypesRK9CvWString"),
        s.get<Text>("_ZN10CvInitCore12setFlagDecalE11PlayerTypesRK9CvWString")};
    auto status = s.get<void (*)(CvInitCore *, PlayerTypes, SlotStatus)>(
        "_ZN10CvInitCore13setSlotStatusE11PlayerTypes10SlotStatus");
    for (auto *c : {&s.core("_ZN9CvGlobals17getLoadedInitCoreEv"), &active}) {
      if (active_only && c != &active)
        continue;
      s.get<void (*)(CvInitCore *, PlayerTypes, CivilizationTypes)>(
          "_ZN10CvInitCore6setCivE11PlayerTypes17CivilizationTypes")(
          c, id, CivilizationTypes(v[0]));
      s.get<void (*)(CvInitCore *, PlayerTypes, bool)>(
          "_ZN10CvInitCore14setPlayableCivE11PlayerTypesb")(c, id, v[1] != 0);
      s.get<void (*)(CvInitCore *, PlayerTypes, LeaderHeadTypes)>(
          "_ZN10CvInitCore9setLeaderE11PlayerTypes15LeaderHeadTypes")(
          c, id, LeaderHeadTypes(v[2]));
      s.get<void (*)(CvInitCore *, PlayerTypes, HandicapTypes)>(
          "_ZN10CvInitCore11setHandicapE11PlayerTypes13HandicapTypes")(
          c, id, HandicapTypes(v[3]));
      s.get<void (*)(CvInitCore *, PlayerTypes, TeamTypes)>(
          "_ZN10CvInitCore7setTeamE11PlayerTypes9TeamTypes")(c, id,
                                                             TeamTypes(v[4]));
      s.get<void (*)(CvInitCore *, PlayerTypes, PlayerColorTypes)>(
          "_ZN10CvInitCore8setColorE11PlayerTypes16PlayerColorTypes")(
          c, id, PlayerColorTypes(v[5]));
      s.get<void (*)(CvInitCore *, PlayerTypes, ArtStyleTypes)>(
          "_ZN10CvInitCore11setArtStyleE11PlayerTypes13ArtStyleTypes")(
          c, id, ArtStyleTypes(v[6]));
      s.get<void (*)(CvInitCore *, PlayerTypes, bool)>(
          "_ZN10CvInitCore17setMinorNationCivE11PlayerTypesb")(c, id,
                                                               v[7] != 0);
      s.get<void (*)(CvInitCore *, PlayerTypes, bool)>(
          "_ZN10CvInitCore12setWhiteFlagE11PlayerTypesb")(c, id, v[8] != 0);
      size_t offset = 0;
      for (auto label : labels) {
        auto end = std::find(names + offset, names + count, 0u);
        if (end == names + count)
          throw std::runtime_error("incomplete scenario description");
        label(c, id,
              CvWString(std::wstring(
                  reinterpret_cast<const wchar_t *>(names + offset),
                  end - (names + offset))));
        offset = (end - names) + 1;
      }
      status(c, id, static_cast<SlotStatus>(setup_status));
    }
    status(&active, id, static_cast<SlotStatus>(final_status));
    if (final_status == SS_TAKEN)
      s.get<void (*)(CvInitCore *, PlayerTypes, int)>(
          "_ZN10CvInitCore8setNetIDE11PlayerTypesi")(&active, id, 0);
  });
}
extern "C" int x5_scenario_ready_v1(void *mod, void *base, int32_t selected,
                                    int32_t defined, int32_t no_players,
                                    x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    auto &c = s.core();
    s.get<void (*)(CvInitCore *, PlayerTypes)>(
        "_ZN10CvInitCore15setActivePlayerE11PlayerTypes")(
        &c, PlayerTypes(selected));
    if (c.getActivePlayer() != selected || c.getType() != GAME_SP_SCENARIO ||
        c.getWBMapNoPlayers() != (no_players != 0) ||
        !s.get<bool (*)(const CvInitCore *)>(
            "_ZNK10CvInitCore14getWBMapScriptEv")(&c) ||
        s.get<int (*)(const CvInitCore *)>(
            "_ZNK10CvInitCore20getNumDefinedPlayersEv")(&c) != defined)
      throw std::runtime_error("scenario InitCore postconditions failed");
  });
}
extern "C" int x5_scenario_slot_v1(void *mod, void *base, int32_t slot,
                                   int32_t *out, x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    auto &c = s.core();
    const auto id = static_cast<PlayerTypes>(slot);
    out[0] = s.get<int (*)(const CvInitCore *, PlayerTypes)>(
        "_ZNK10CvInitCore8getNetIDE11PlayerTypes")(&c, id);
    out[1] = s.get<SlotClaim (*)(const CvInitCore *, PlayerTypes)>(
        "_ZNK10CvInitCore12getSlotClaimE11PlayerTypes")(&c, id);
    out[2] = s.get<bool (*)(const CvInitCore *, PlayerTypes)>(
        "_ZNK10CvInitCore8getHumanE11PlayerTypes")(&c, id);
  });
}
extern "C" int x5_scenario_finders_v1(void *mod, void *base, x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    auto *u = s.get<CvDLLUtilityIFaceBase *(*)(CvGlobals *)>(
        "_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
    x5_finders_attach(u->getFAStarIFace(), mod, base);
  });
}
