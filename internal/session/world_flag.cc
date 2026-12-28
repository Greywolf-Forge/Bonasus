//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "world_flag.h"
#include "CvGameAI.h"
#include "CvInfos.h"
#include "CvMap.h"
#include "CvPlot.h"
#include "CvUnit.h"
#include <cstdlib>

extern "C" int x5_get_flag_position(void *mod, void *base, void *ptr,
                                    int offset, x5_flag_position *out,
                                    x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto *plot = static_cast<const CvPlot *>(ptr);
    auto coord = s.floatDefines();
    const auto xy = s.plots();
    out->x = xy.x(plot);
    out->y = xy.y(plot);
    out->point_x =
        s.get<float (*)(const CvPlot *)>("_ZNK6CvPlot9getPointXEv")(plot);
    out->point_y =
        s.get<float (*)(const CvPlot *)>("_ZNK6CvPlot9getPointYEv")(plot);
    out->size =
        s.get<float (*)(CvGlobals *)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc);
    out->dx = coord(offset ? "FLAG_OFFSET2_X" : "FLAG_OFFSET_X");
    out->dy = coord(offset ? "FLAG_OFFSET2_Y" : "FLAG_OFFSET_Y");
  });
}
extern "C" int x5_flag_active_visible(void *mod, void *base, void *ptr,
                                      int debug, int *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    *out =
        s.get<bool (*)(const CvPlot *, bool)>("_ZNK6CvPlot15isActiveVisibleEb")(
            static_cast<const CvPlot *>(ptr), debug);
  });
}
extern "C" int x5_flag_unit_get(void *mod, void *base, void *ptr, int field,
                                int *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto *unit = static_cast<const CvUnit *>(ptr);
    switch (field) {
    case X5_FLAG_UNIT_TEAM:
      *out =
          s.get<TeamTypes (*)(const CvUnit *)>("_ZNK6CvUnit7getTeamEv")(unit);
      break;
    case X5_FLAG_UNIT_WAITING:
      *out = s.get<bool (*)(const CvUnit *)>("_ZNK6CvUnit9isWaitingEv")(unit);
      break;
    case X5_FLAG_UNIT_CAN_MOVE:
      *out = s.get<bool (*)(const CvUnit *)>("_ZNK6CvUnit7canMoveEv")(unit);
      break;
    case X5_FLAG_UNIT_MOVED:
      *out = s.get<bool (*)(const CvUnit *)>("_ZNK6CvUnit8hasMovedEv")(unit);
      break;
    default:
      throw std::runtime_error("unknown SDK unit getter");
    }
  });
}
extern "C" int x5_get_flag_units(void *mod, void *base, void *ptr,
                                 int distinguish_trained, x5_flag_order *out,
                                 x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto *plot = static_cast<const CvPlot *>(ptr);
    auto &game =
        s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    auto team = s.get<TeamTypes (*)(const CvGame *)>(
        "_ZNK6CvGame13getActiveTeamEv")(&game);
    out->team = team;
    std::vector<CvUnit *> units;
    s.get<void (*)(const CvGame *, const CvPlot *, std::vector<CvUnit *> &)>(
        "_ZNK6CvGame12getPlotUnitsEPK6CvPlotRSt6vectorIP6CvUnitSaIS5_EE")(
        &game, plot, units);
    auto selected =
        s.get<bool (*)(const CvDLLEntity *)>("_ZNK11CvDLLEntity10IsSelectedEv");
    auto leader = s.get<UnitTypes (*)(const CvUnit *)>(
        "_ZNK6CvUnit17getLeaderUnitTypeEv");
    std::unique_ptr<x5_flag_unit, decltype(&std::free)> rows(
        static_cast<x5_flag_unit *>(
            std::calloc(units.size(), sizeof(x5_flag_unit))),
        &std::free);
    if (!rows && !units.empty())
      throw std::bad_alloc();
    out->first_owner = NO_PLAYER;
    out->badge = 0;
    for (size_t i = 0; i < units.size(); ++i) {
      auto *u = units[i];
      if (!u)
        throw std::runtime_error("empty SDK unit in flag order");
      auto &r = rows.get()[i];
      r.unit = u;
      r.selected = selected(u);
      if (i == 0)
        out->first_owner =
            s.get<PlayerTypes (*)(const CvUnit *)>("_ZNK6CvUnit8getOwnerEv")(u);
      UnitTypes id = leader(u);
      if (id == NO_UNIT)
        continue;


      if (distinguish_trained) {
        const auto *info =
            s.infos<CvUnitInfo>("_ZN9CvGlobals11getUnitInfoEv").at(id);
        if (!info)
          throw std::runtime_error("empty leader in SDK unit catalog");
        if (s.get<int (*)(const CvUnitInfo *)>(
                "_ZNK10CvUnitInfo17getProductionCostEv")(info) > 0) {
          if (out->badge == 0)
            out->badge = 2;
          continue;
        }
      }
      out->badge = 1;
    }
    out->count = units.size();
    out->units = rows.release();
  });
}
extern "C" int x5_map_has_flag_plot(void *mod, void *base, void *ptr, int x,
                                    int y, int *found, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    *found = s.get<CvPlot *(*)(const CvMap *, int, int)>("_ZNK5CvMap4plotEii")(
                 &map, x, y) == ptr;
  });
}
extern "C" int x5_read_flag_visibility(void *mod, void *base,
                                       x5_flag_visibility *rows, size_t count,
                                       x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto main = s.get<CvFlagEntity *(*)(const CvPlot *)>(
        "_ZNK6CvPlot13getFlagSymbolEv");
    auto extra = s.get<CvFlagEntity *(*)(const CvPlot *)>(
        "_ZNK6CvPlot19getFlagSymbolOffsetEv");
    auto visible =
        s.get<bool (*)(const CvPlot *, bool)>("_ZNK6CvPlot15isActiveVisibleEb");
    auto fighting =
        s.get<bool (*)(const CvPlot *)>("_ZNK6CvPlot10isFightingEv");
    for (size_t i = 0; i < count; ++i) {
      auto &row = rows[i];
      auto *plot = static_cast<const CvPlot *>(row.plot);
      if (main(plot) != row.handle && extra(plot) != row.handle)
        throw std::runtime_error("flag outside both SDK plot fields");
      row.visible = visible(plot, false);
      row.fighting = fighting(plot);
    }
  });
}



extern "C" int x5_flag_plot_fighting(void *mod, void *base, void *ptr,
                                      int *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    if (!ptr) throw std::runtime_error("flag lookup requires a plot");
    *out = s.get<bool (*)(const CvPlot *)>("_ZNK6CvPlot10isFightingEv")(
        static_cast<const CvPlot *>(ptr));
  });
}
extern "C" int x5_flag_hover_unit_matches(void *mod, void *base, void *unit,
                                         void *plot, int player, int *out,
                                         x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    if (!unit) throw std::runtime_error("the hovered unit is no longer available for its flag");
    auto *actual = static_cast<const CvUnit *>(unit);
    auto *current = s.get<CvPlot *(*)(const CvUnit *)>("_ZNK6CvUnit4plotEv")(actual);
    *out = 0;
    if (current == plot) {
      *out = s.get<PlayerTypes (*)(const CvUnit *)>("_ZNK6CvUnit8getOwnerEv")(actual) == player;
    }
  });
}
