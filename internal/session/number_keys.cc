//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "number_keys.h"
#include "CvCity.h"
#include "CvGameAI.h"
#include "CvPlayerAI.h"
#include "CvUnit.h"
#include "CvDLLUtilityIFaceBase.h"
#include "CvDLLInterfaceIFaceBase.h"

namespace {
CvGameAI &activeGame(const x5world::Session &s) {
  return s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
}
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
