//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "player_info.h"
#include "entities.h"
#include "CvCity.h"
#include "CvPlayerAI.h"
#include "CvUnit.h"
#include "CvPlot.h"
#include "CvGameAI.h"
#include "CvDLLUtilityIFaceBase.h"
#include "CvDLLInterfaceIFaceBase.h"
#include <type_traits>
#include <utility>

namespace {
template<class T, class = void> struct SharedUnitEntity : std::false_type {};
template<class T> struct SharedUnitEntity<T, std::void_t<decltype(
    std::declval<const T&>().isUsingDummyEntities())>> : std::true_type {};
}



extern "C" int x5_player_info_scan(void *mod, void *base, uintptr_t token,
                                   x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto count =
        s.get<int (*)(const CvGlobals *)>("_ZNK9CvGlobals16getMaxCivPlayersEv");
    auto player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
        "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes");
    auto alive = s.get<bool (*)(const CvPlayer *)>("_ZNK8CvPlayer7isAliveEv");
    using Cities = CvCity *(*)(const CvPlayer *, int *, bool);
    using Units = CvUnit *(*)(const CvPlayer *, int *, bool);
    auto firstCity = s.get<Cities>("_ZNK8CvPlayer9firstCityEPib");
    auto nextCity = s.get<Cities>("_ZNK8CvPlayer8nextCityEPib");
    auto firstUnit = s.get<Units>("_ZNK8CvPlayer9firstUnitEPib");
    auto nextUnit = s.get<Units>("_ZNK8CvPlayer8nextUnitEPib");
    using Shared = bool (*)(const CvUnit *);
    Shared shared = nullptr;
    if constexpr (SharedUnitEntity<CvUnit>::value)
      shared = s.get<Shared>("_ZNK6CvUnit20isUsingDummyEntitiesEv");
    auto visit = [&](int kind, auto *object) {
      x5abi::HostCallback env;
      x5_player_info_read read{};
      const int result = x5_player_info_visit(token, kind, object,
                                              object->getEntity(), &read);
      if (result < 0)
        throw std::runtime_error("city/unit info receiver failed");
    };
    for (int64_t i = 0; i <= count(s.gc); ++i) {
      auto &p = player(static_cast<PlayerTypes>(i));
      if (!alive(&p))
        continue;
      int cursor = 0;
      for (auto *c = firstCity(&p, &cursor, false); c;
           c = nextCity(&p, &cursor, false))
        visit(X5_CITY, c);
      cursor = 0;
      for (auto *u = firstUnit(&p, &cursor, false); u;
           u = nextUnit(&p, &cursor, false)) {


        if (!shared || !shared(u))
          visit(X5_UNIT, u);
      }
    }
  });
}
extern "C" int x5_player_local_dirty(void *mod, void *base, int kind, void *obj,
                                     int clear, int *value, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    if (kind == X5_CITY) {
      auto *city = static_cast<CvCity *>(obj);
      if (clear)
        s.get<void (*)(CvCity *, bool)>("_ZN6CvCity12setInfoDirtyEb")(city,
                                                                      false);
      else
        *value =
            s.get<bool (*)(const CvCity *)>("_ZNK6CvCity11isInfoDirtyEv")(city);
    } else {
      auto *u = static_cast<CvUnit *>(obj);
      if (clear)
        s.get<void (*)(CvUnit *, bool)>("_ZN6CvUnit15setInfoBarDirtyEb")(u,
                                                                         false);
      else
        *value =
            s.get<bool (*)(const CvUnit *)>("_ZNK6CvUnit14isInfoBarDirtyEv")(u);
    }
  });
}
namespace {
CvGameAI &game(const x5world::Session &s) {
  return s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
}
CvDLLUtilityIFaceBase *utility(const x5world::Session &s) {
  return s.get<CvDLLUtilityIFaceBase *(*)(CvGlobals *)>(
      "_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
}
}
extern "C" int x5_unit_info_owner(void *mod, void *base, void *unit, int op,
                                  void **out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto *u = static_cast<CvUnit *>(unit);
    switch (op) {
    case X5_HEALTH_PLOT:
      *out = s.get<CvPlot *(*)(const CvUnit *)>("_ZNK6CvUnit4plotEv")(u);
      break;
    case X5_HEALTH_OPPONENT:
      *out =
          s.get<CvUnit *(*)(const CvUnit *)>("_ZNK6CvUnit13getCombatUnitEv")(u);
      break;
    case X5_HEALTH_HEAD:
      *out = utility(s)->getInterfaceIFace()->getSelectionUnit(0);
      break;
    default:
      throw std::runtime_error("invalid health owner getter");
    }
  });
}
extern "C" int x5_unit_info_value(void *mod, void *base, void *unit, void *plot,
                                  int op, int *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto *u = static_cast<CvUnit *>(unit);
    auto *p = static_cast<CvPlot *>(plot);
    using Test = bool (*)(const CvUnit *);
    using Num = int (*)(const CvUnit *);
    using Center = CvUnit *(*)(const CvPlot *);
    switch (op) {
    case X5_HEALTH_PLAYER:
      *out = s.get<PlayerTypes (*)(const CvGame *)>(
          "_ZNK6CvGame15getActivePlayerEv")(&game(s));
      break;
    case X5_HEALTH_DOMAIN:
      *out = s.get<DomainTypes (*)(const CvUnit *)>(
                 "_ZNK6CvUnit13getDomainTypeEv")(u) == DOMAIN_AIR;
      break;
    case X5_HEALTH_AIR_ATTACK:
      *out = s.get<Test>("_ZNK6CvUnit12canAirAttackEv")(u);
      break;
    case X5_HEALTH_FIGHT:
      *out = s.get<Test>("_ZNK6CvUnit8canFightEv")(u);
      break;
    case X5_HEALTH_OPTION:
      *out = utility(s)->getGraphicOption(GRAPHICOPTION_HEALTH_BARS);
      break;
    case X5_HEALTH_CENTER:
      *out = s.get<Center>("_ZNK6CvPlot13getCenterUnitEv")(p) == u;
      break;
    case X5_HEALTH_DEBUG_CENTER:
      *out = s.get<Center>("_ZNK6CvPlot18getDebugCenterUnitEv")(p) == u;
      break;
    case X5_HEALTH_FIGHTING:
      *out = s.get<Test>("_ZNK6CvUnit10isFightingEv")(u);
      break;
    case X5_HEALTH_ATTACKING:
      *out = s.get<Test>("_ZNK6CvUnit11isAttackingEv")(u);
      break;
    case X5_HEALTH_DAMAGE:
      *out = s.get<Num>("_ZNK6CvUnit9getDamageEv")(u);
      break;
    case X5_HEALTH_HP:
      *out = s.get<Num>("_ZNK6CvUnit12maxHitPointsEv")(u);
      break;
    case X5_HEALTH_DEAD:
      *out = s.get<Test>("_ZNK6CvUnit6isDeadEv")(u);
      break;
    case X5_HEALTH_DEFENDING:
      *out = s.get<Test>("_ZNK6CvUnit11isDefendingEv")(u);
      break;
    case X5_HEALTH_ACTIVE_TEAM:
      *out = s.get<TeamTypes (*)(const CvGame *)>(
          "_ZNK6CvGame13getActiveTeamEv")(&game(s));
      break;
    case X5_HEALTH_VISUAL_TEAM: {
      auto owner = s.get<PlayerTypes (*)(const CvUnit *, TeamTypes)>(
          "_ZNK6CvUnit14getVisualOwnerE9TeamTypes")(u, NO_TEAM);
      auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
          "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(owner);
      *out = s.get<TeamTypes (*)(const CvPlayer *)>("_ZNK8CvPlayer7getTeamEv")(
          &player);
      break;
    }
    default:
      throw std::runtime_error("invalid health state getter");
    }
  });
}
extern "C" int x5_unit_info_strength(void *mod, void *base, void *unit,
                                     void *plot, void *opponent, int op,
                                     float *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto *u = static_cast<CvUnit *>(unit);
    auto *p = static_cast<CvPlot *>(plot);
    auto *v = static_cast<CvUnit *>(opponent);
    using Air = float (*)(const CvUnit *, const CvUnit *);
    using Strength = float (*)(const CvUnit *, const CvPlot *, const CvUnit *);
    switch (op) {
    case X5_STRENGTH_AIR_CURRENT:
      *out = s.get<Air>("_ZNK6CvUnit21airCurrCombatStrFloatEPKS_")(u, v);
      break;
    case X5_STRENGTH_AIR_MAX:
      *out = s.get<Air>("_ZNK6CvUnit20airMaxCombatStrFloatEPKS_")(u, v);
      break;
    case X5_STRENGTH_CURRENT:
      *out = s.get<Strength>("_ZNK6CvUnit18currCombatStrFloatEPK6CvPlotPKS_")(
          u, p, v);
      break;
    case X5_STRENGTH_MAX:
      *out = s.get<Strength>("_ZNK6CvUnit17maxCombatStrFloatEPK6CvPlotPKS_")(
          u, p, v);
      break;
    case X5_STRENGTH_WIDTH:
      *out = s.floatDefine("HEALTH_BAR_WIDTH");
      break;
    case X5_STRENGTH_MODIFIER:
      *out = s.get<float (*)(const CvUnit *)>(
          "_ZNK6CvUnit20getHealthBarModifierEv")(u);
      break;
    default:
      throw std::runtime_error("invalid health strength getter");
    }
  });
}

extern "C" int x5_health_constructor(void *mod, void *base,
                                     x5_health_layout *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    const auto width = s.floatDefine("HEALTH_BAR_WIDTH");
    *out = {s.get<int (*)(const CvGlobals *)>(
                "_ZNK9CvGlobals22getNUM_HEALTHBAR_TYPESEv")(s.gc),
            HEALTHBAR_ALIVE_ATTACK, HEALTHBAR_ALIVE_DEFEND, HEALTHBAR_DEAD,
            width};
  });
}
