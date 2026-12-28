//go:build bts319 && linux && amd64 && cgo

#include "plot_builder.h"
#include "world_bridge.hpp"

#include "CvMap.h"
#include "CvPlot.h"
#include "CvPlayerAI.h"
#include "CvGame.h"
#include <memory>
namespace {
struct Domains {
  std::vector<const char *> eras, bonuses, improvements;
};
template <class T>
x5_plot_names names(const x5world::Session &s, const char *symbol,
                    std::vector<const char *> &out) {
  auto type =
      s.get<const char *(*)(const CvInfoBase *)>("_ZNK10CvInfoBase7getTypeEv");
  for (auto *row : s.infos<T>(symbol)) {
    if (!row)
      throw std::runtime_error("empty SDK L-system Info");
    const char *name = type(row);
    if (!name || !*name)
      throw std::runtime_error("unnamed SDK L-system Info");
    out.push_back(name);
  }
  return {out.data(), out.size()};
}
}
extern "C" int x5_plot_domains_v1(void *mod, void *base, x5_plot_domains *out,
                                  x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto d = std::make_unique<Domains>();
    *out = {d.get(),
            names<CvEraInfo>(s, "_ZN9CvGlobals10getEraInfoEv", d->eras),
            names<CvBonusInfo>(s, "_ZN9CvGlobals12getBonusInfoEv", d->bonuses),
            names<CvImprovementInfo>(s, "_ZN9CvGlobals18getImprovementInfoEv",
                                     d->improvements),
            s.get<int &(*)(CvGlobals *)>(
                "_ZN9CvGlobals19getNumArtStyleTypesEv")(s.gc)};
    d.release();
  });
}
extern "C" void x5_plot_domains_drop(void *p) {
  delete static_cast<Domains *>(p);
}
extern "C" int x5_plot_enum_v1(void *mod, void *base, const char *word,
                               int *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    *out = s.get<int (*)(const CvGlobals *, const char *)>(
        "_ZNK9CvGlobals12getTypesEnumEPKc")(s.gc, word);
  });
}
extern "C" int x5_plot_position_v1(void *mod, void *base, uintptr_t raw,
                                   x5_plot_position *out,
                                   x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto *p = reinterpret_cast<CvPlot *>(raw);
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    const auto xy = s.plots();
    if (!p ||
        s.get<CvPlot *(*)(const CvMap *, int, int)>("_ZNK5CvMap4plotEii")(
            &map, xy.x(p), xy.y(p)) != p)
      throw std::runtime_error("PlotBuilder parent does not belong to the current SDK map");
    const float y =
        s.get<float (*)(const CvPlot *)>("_ZNK6CvPlot9getPointYEv")(p);
    const float x =
        s.get<float (*)(const CvPlot *)>("_ZNK6CvPlot9getPointXEv")(p);
    *out = {
        xy.x(p),
        xy.y(p),
        s.get<int (*)(const CvMap *)>("_ZNK5CvMap12getGridWidthEv")(&map),
        s.get<int (*)(const CvMap *)>("_ZNK5CvMap13getGridHeightEv")(&map),
        s.wrapsX(map),
        s.wrapsY(map),
        x,
        y,
        s.get<float (*)(CvGlobals *)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc)};
  });
}



extern "C" int x5_plot_type_names_v1(void *mod, void *base, int bonus,
                                    int improvement, const char **bonus_type,
                                    const char **improvement_type,
                                    x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    if (!bonus_type || !improvement_type)
      throw std::runtime_error("Plot type names lack their output fields");
    *bonus_type = nullptr;
    *improvement_type = nullptr;
    auto type = s.get<const char *(*)(const CvInfoBase *)>(
        "_ZNK10CvInfoBase7getTypeEv");
    if (improvement != NO_IMPROVEMENT) {
      auto *info = s.infos<CvImprovementInfo>(
          "_ZN9CvGlobals18getImprovementInfoEv").at(improvement);
      if (!info)
        throw std::runtime_error("Plot Improvement type has no SDK Info");
      *improvement_type = type(info);
      if (!*improvement_type || !**improvement_type)
        throw std::runtime_error("Plot Improvement Info has no type");
    }
    if (bonus != NO_BONUS) {
      auto *info = s.infos<CvBonusInfo>("_ZN9CvGlobals12getBonusInfoEv").at(bonus);
      if (!info)
        throw std::runtime_error("Plot Bonus type has no SDK Info");
      *bonus_type = type(info);
      if (!*bonus_type || !**bonus_type)
        throw std::runtime_error("Plot Bonus Info has no type");
    }
  });
}

extern "C" int x5_plot_views_v2(void *mod, void *base, const x5_plot_request *inputs,
                                size_t size, x5_plot_view *out,
                                x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto bonus = s.get<void (*)(CvPlot *, BonusTypes &, bool &, bool &)>(
        "_ZN6CvPlot20getVisibleBonusStateER10BonusTypesRbS2_");
    auto imp = s.get<void (*)(CvPlot *, ImprovementTypes &, bool &)>(
        "_ZN6CvPlot26getVisibleImprovementStateER16ImprovementTypesRb");
    auto dirty =
        s.get<bool (*)(const CvPlot *)>("_ZNK6CvPlot13isLayoutDirtyEv");
    auto different = s.get<bool (*)(const CvPlot *)>(
        "_ZNK6CvPlot22isLayoutStateDifferentEv");
    auto type = s.get<const char *(*)(const CvInfoBase *)>(
        "_ZNK10CvInfoBase7getTypeEv");
    auto &bonuses = s.infos<CvBonusInfo>("_ZN9CvGlobals12getBonusInfoEv");
    auto &improvements =
        s.infos<CvImprovementInfo>("_ZN9CvGlobals18getImprovementInfoEv");
    for (size_t i = 0; i < size; i++) {
      auto *plot = reinterpret_cast<CvPlot *>(inputs[i].plot);
      if (!plot)
        throw std::runtime_error("expired SDK plot layout");
      auto &row = out[i];
      row.dirty = dirty(plot);
      row.different = different(plot);
      if (inputs[i].only_if_dirty && !row.dirty && !row.different)
        continue;
      BonusTypes b;
      ImprovementTypes a;
      bool improved, bworked, iworked;
      bonus(plot, b, improved, bworked);
      imp(plot, a, iworked);
      const char *bt = b == NO_BONUS ? nullptr : type(bonuses.at(b));
      const char *it = a == NO_IMPROVEMENT ? nullptr : type(improvements.at(a));
      row = {b, a, improved, bworked, iworked, row.dirty, row.different,
                bt, it};
    }
  });
}

extern "C" int x5_plot_fact_v1(void *mod, void *base, uintptr_t raw, int field,
                               int index, int *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto *p = reinterpret_cast<CvPlot *>(raw);
    if (field == X5_PB_LAYOUT_REQUIRED) {
      if (!p)
        throw std::runtime_error("layout predicate has no live SDK plot");


      bool changed = s.get<bool (*)(const CvPlot *)>(
          "_ZNK6CvPlot13isLayoutDirtyEv")(p);
      if (!changed)
        changed = s.get<bool (*)(const CvPlot *)>(
            "_ZNK6CvPlot22isLayoutStateDifferentEv")(p);
      if (!changed) {
        *out = 0;
        return;
      }
      auto &game =
          s.get<CvGame &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
      auto team = s.get<TeamTypes (*)(const CvGame *)>(
          "_ZNK6CvGame13getActiveTeamEv")(&game);
      *out = s.get<bool (*)(const CvPlot *, TeamTypes, bool)>(
          "_ZNK6CvPlot10isRevealedE9TeamTypesb")(p, team, true);
      return;
    }
    if (field == X5_PB_HILLS) {
      *out = s.get<PlotTypes (*)(const CvPlot *)>("_ZNK6CvPlot11getPlotTypeEv")(p) == PLOT_HILLS;
      return;
    }
    if (field == X5_PB_CITY) {
      *out = s.get<bool (*)(const CvPlot *, bool, TeamTypes)>("_ZNK6CvPlot6isCityEb9TeamTypes")(p, false, NO_TEAM);
      return;
    }
    if (field == X5_PB_YIELD_COUNT) {
      *out = s.get<int (*)(const CvGlobals *)>("_ZNK9CvGlobals18getNUM_YIELD_TYPESEv")(s.gc);
      return;
    }
    if (field == X5_PB_YIELD) {
      if (index < 0 || index >= NUM_YIELD_TYPES)
        throw std::runtime_error("plot yield outside compiled SDK domain");
      *out = s.get<int (*)(const CvPlot *, YieldTypes)>("_ZNK6CvPlot8getYieldE10YieldTypes")(p, static_cast<YieldTypes>(index));
      return;
    }
    if (field == X5_PB_IRRIGATION) {
      *out = s.get<bool (*)(const CvPlot *, bool)>(
          "_ZNK6CvPlot21isIrrigationAvailableEb")(p, false);
      return;
    }
    if (field == X5_PB_OWNER) {
      *out =
          s.get<PlayerTypes (*)(const CvPlot *)>("_ZNK6CvPlot8getOwnerEv")(p);
      return;
    }
    if (field == X5_PB_ACTIVE) {
      auto &game =
          s.get<CvGame &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
      *out = s.get<PlayerTypes (*)(const CvGame *)>(
          "_ZNK6CvGame15getActivePlayerEv")(&game);
      return;
    }
    if (index < 0 || index >= s.playerCount())
      throw std::runtime_error("invalid SDK player for plot art");
    auto &pl = s.get<CvPlayerAI &(*)(PlayerTypes)>(
        "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(
        static_cast<PlayerTypes>(index));
    if (field == X5_PB_ERA)
      *out = s.get<EraTypes (*)(const CvPlayer *)>(
          "_ZNK8CvPlayer13getCurrentEraEv")(&pl);
    else if (field == X5_PB_STYLE)
      *out = s.get<ArtStyleTypes (*)(const CvPlayer *)>(
          "_ZNK8CvPlayer15getArtStyleTypeEv")(&pl);
    else
      throw std::runtime_error("unknown plot art query");
  });
}
