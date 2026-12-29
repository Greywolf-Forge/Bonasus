//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "number_keys.h"
#include "CvCity.h"
#include "CvGameAI.h"
#include "CvMap.h"
#include "CvPlayerAI.h"
#include "CvPlot.h"
#include "CvSelectionGroup.h"
#include "CvUnit.h"
#include "CvDLLUtilityIFaceBase.h"
#include "CvDLLInterfaceIFaceBase.h"

namespace {
CvGameAI &activeGame(const x5world::Session &s) {
  return s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
}
}

extern "C" int x5_direction_target_v1(void *mod, void *base, int32_t direction,
                                        int shift, x5_direction_target *out,
                                        x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    *out = {};
    const int count = s.get<int (*)(const CvGlobals *)>(
        "_ZNK9CvGlobals16getNumDirectionsEv")(s.gc);
    if (direction < 0 || direction >= count)
      throw std::runtime_error("invalid SDK movement direction");
    auto *dll = s.get<CvDLLUtilityIFaceBase *(*)(CvGlobals *)>(
        "_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
    auto *iface = dll->getInterfaceIFace();
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    if (auto *city = iface->getHeadSelectedCity()) {
      auto &game = activeGame(s);
      auto active = s.get<TeamTypes (*)(const CvGame *)>(
          "_ZNK6CvGame13getActiveTeamEv")(&game);
      auto team = s.get<TeamTypes (*)(const CvCity *)>("_ZNK6CvCity7getTeamEv")(city);
      if (active != team && !s.get<bool (*)(const CvGame *)>(
              "_ZNK6CvGame11isDebugModeEv")(&game))
        return;
      auto owner = s.get<PlayerTypes (*)(const CvCity *)>(
          "_ZNK6CvCity8getOwnerEv")(city);
      int y = s.get<int (*)(const CvCity *)>("_ZNK6CvCity4getYEv")(city);
      int x = s.get<int (*)(const CvCity *)>("_ZNK6CvCity4getXEv")(city);
      using Find = CvCity *(*)(CvMap *, int, int, PlayerTypes, TeamTypes, bool,
                               bool, TeamTypes, DirectionTypes, CvCity *);
      out->city = s.get<Find>(
          "_ZN5CvMap8findCityEii11PlayerTypes9TeamTypesbbS1_14DirectionTypesP6CvCity")(
          &map, x, y, owner, NO_TEAM, false, false, NO_TEAM,
          DirectionTypes(direction), city);
      return;
    }
    auto *unit = iface->getHeadSelectedUnit();
    if (!unit)
      return;
    CvPlot *origin;
    if (shift && iface->mirrorsSelectionGroup()) {
      auto *group = s.get<CvSelectionGroup *(*)(const CvUnit *)>(
          "_ZNK6CvUnit8getGroupEv")(unit);
      if (!group)
        throw std::runtime_error("selected unit has no mission group");
      origin = s.get<CvPlot *(*)(CvSelectionGroup *)>(
          "_ZN16CvSelectionGroup15lastMissionPlotEv")(group);
    } else {
      origin = s.get<CvPlot *(*)(const CvUnit *)>("_ZNK6CvUnit4plotEv")(unit);
    }
    if (!origin)
      throw std::runtime_error("selected unit has no movement origin");
    out->unit = 1;
    const auto point = s.get<NiPoint3 (*)(const CvPlot *)>(
        "_ZNK6CvPlot8getPointEv")(origin);
    out->origin[0] = point.x;
    out->origin[1] = point.y;
    out->origin[2] = point.z;
    const auto coords = s.plots();
    const int x = coords.x(origin) + s.get<int *(*)(CvGlobals *)>(
        "_ZN9CvGlobals17getPlotDirectionXEv")(s.gc)[direction];
    const int y = coords.y(origin) + s.get<int *(*)(CvGlobals *)>(
        "_ZN9CvGlobals17getPlotDirectionYEv")(s.gc)[direction];
    if (auto *dst = s.get<CvPlot *(*)(const CvMap *, int, int)>(
            "_ZNK5CvMap4plotEii")(&map, x, y)) {
      out->destination = 1;
      out->x = coords.x(dst);
      out->y = coords.y(dst);
    }
  });
}

extern "C" int x5_number_assign_v1(void *mod, void *base, int32_t digit,
                                   x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    s.get<void (*)(const CvGame *, int, int, int, int, int, bool, bool)>(
        "_ZNK6CvGame27selectionListGameNetMessageEiiiiibb")(
        &activeGame(s), GAMEMESSAGE_DO_COMMAND, COMMAND_HOTKEY, digit, -1, 0,
        false, false);
  });
}

extern "C" int x5_number_next_v1(void *mod, void *base, int first, int *cursor,
                                 void **unit, int32_t *digit, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto active = s.get<PlayerTypes (*)(const CvGame *)>(
        "_ZNK6CvGame15getActivePlayerEv")(&activeGame(s));
    *unit = nullptr;
    if (active == NO_PLAYER)
      return;
    auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
        "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(active);
    auto *u = s.get<CvUnit *(*)(const CvPlayer *, int *, bool)>(
        first ? "_ZNK8CvPlayer9firstUnitEPib"
              : "_ZNK8CvPlayer8nextUnitEPib")(&player, cursor, false);
    *unit = u;
    if (u)
      *digit = s.get<int (*)(CvUnit *)>("_ZN6CvUnit15getHotKeyNumberEv")(u);
  });
}

extern "C" int x5_number_select_v1(void *mod, void *base, void *unit,
                                   x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    s.get<void (*)(const CvGame *, CvUnit *, bool, bool, bool)>(
        "_ZNK6CvGame10selectUnitEP6CvUnitbbb")(
        &activeGame(s), static_cast<CvUnit *>(unit), true, false, false);
  });
}

extern "C" int x5_number_look_v1(void *mod, void *base, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto *dll = s.get<CvDLLUtilityIFaceBase *(*)(CvGlobals *)>(
        "_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
    dll->getInterfaceIFace()->lookAtSelectionPlot(false);
  });
}

extern "C" int x5_cycle_cities_v1(void *mod, void *base, int forward,
                                  x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    s.get<void (*)(const CvGame *, bool, bool)>("_ZNK6CvGame11cycleCitiesEbb")(
        &activeGame(s), forward != 0, false);
  });
}

extern "C" int x5_build_queue_read_v1(void *mod, void *base, void *city,
                                      uintptr_t token, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    using Queue = std::vector<std::string>;
    Queue names;
    s.get<void (*)(const CvCity *, Queue &)>(
        "_ZNK6CvCity13getBuildQueueERSt6vectorINSt7__cxx1112basic_"
        "stringIcSt11char_traitsIcESaIcEEESaIS6_EE")(
        static_cast<CvCity *>(city), names);
    x5abi::HostCallback host;
    for (auto &item : names)
      x5_build_queue_item_v1(token, item.data(), item.size());
  });
}

extern "C" int x5_build_queue_clear_v1(void *mod, void *base, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    s.get<void (*)(const CvGame *, int, int, int, int, bool, bool, bool, bool)>(
        "_ZNK6CvGame28selectedCitiesGameNetMessageEiiiibbbb")(
        &activeGame(s), GAMEMESSAGE_DO_TASK, TASK_CLEAR_ORDERS, -1, -1, false,
        false, false, false);
  });
}

extern "C" int x5_build_queue_load_v1(void *mod, void *base, const char *name,
                                      x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    s.get<void (*)(const CvGame *, const CvString &)>(
        "_ZNK6CvGame14loadBuildQueueERK8CvString")(&activeGame(s),
                                                   CvString(name));
  });
}
