//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "CvArtFileMgr.h"
#include "CvGameAI.h"
#include "CvMap.h"
#include "CvPlayerAI.h"
#include "CvPlot.h"
#include "CvUnit.h"
#include "figures.h"
#include <memory>

namespace {
struct Storage {
  std::vector<x5_visible_unit> units;
  std::vector<x5_unit_figure> figures;
};
}
extern "C" int x5_observe_figures(void *mod, void *base, void* selection, int team,
                                  const int32_t *indices, size_t count,
                                  x5_visible_figures *out, x5_failure *error) {
  return x5world::run(mod, base, error, [&](const x5world::Session &s) {
    auto data = std::make_unique<Storage>();
    auto &game =
        s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    auto active = s.get<PlayerTypes (*)(const CvGame *)>(
        "_ZNK6CvGame15getActivePlayerEv")(&game);
    if (active == NO_PLAYER ||
        s.get<TeamTypes (*)(const CvInitCore *, PlayerTypes)>(
            "_ZNK10CvInitCore7getTeamE11PlayerTypes")(&s.core(), active) !=
            team)
      throw std::runtime_error("unit perspective changed");
    auto visible = s.get<bool (*)(const CvPlot *, TeamTypes, bool)>(
        "_ZNK6CvPlot9isVisibleE9TeamTypesb");
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    auto plot =
        s.get<CvPlot *(*)(const CvMap *, int)>("_ZNK5CvMap11plotByIndexEi");
    auto units = s.get<int (*)(const CvPlot *)>("_ZNK6CvPlot11getNumUnitsEv");
    auto unit = s.get<CvUnit *(*)(const CvPlot *, int)>(
        "_ZNK6CvPlot14getUnitByIndexEi");
    auto invisible = s.get<bool (*)(const CvUnit *, TeamTypes, bool, bool)>(
        "_ZNK6CvUnit11isInvisibleE9TeamTypesbb");
    auto owner =
        s.get<PlayerTypes (*)(const CvUnit *)>("_ZNK6CvUnit8getOwnerEv");
    auto id = s.get<int (*)(const CvUnit *)>("_ZNK6CvUnit5getIDEv");
    auto direction = s.get<DirectionTypes (*)(const CvUnit *, bool)>(
        "_ZNK6CvUnit18getFacingDirectionEb");
    auto canMove=s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit7canMoveEv");
    auto hasMoved=s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit8hasMovedEv");
    auto domain=s.get<DomainTypes(*)(const CvUnit*)>("_ZNK6CvUnit13getDomainTypeEv");
    auto info =
        s.get<CvUnitInfo &(*)(const CvUnit *)>("_ZNK6CvUnit11getUnitInfoEv");
    auto type = s.get<const char *(*)(const CvInfoBase *)>(
        "_ZNK10CvInfoBase7getTypeEv");
    auto button =
        s.get<const char *(*)(const CvUnit *)>("_ZNK6CvUnit9getButtonEv");
    auto groups =
        s.get<int (*)(const CvUnit *)>("_ZNK6CvUnit19getGroupDefinitionsEv");
    auto required = s.get<int (*)(const CvUnit *, int)>(
        "_ZNK6CvUnit20getUnitGroupRequiredEi");
    auto player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
        "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes");
    auto era =
        s.get<EraTypes (*)(const CvPlayer *)>("_ZNK8CvPlayer13getCurrentEraEv");
    auto art = s.get<const CvArtInfoUnit *(*)(const CvUnit *, int, EraTypes)>(
        "_ZNK6CvUnit10getArtInfoEi8EraTypes");
    auto tag = s.get<const char *(*)(const CvAssetInfoBase *)>(
        "_ZNK15CvAssetInfoBase6getTagEv");
    auto nif = s.get<const char *(*)(const CvArtInfoAsset *)>(
        "_ZNK14CvArtInfoAsset6getNIFEv");
    auto kfm = s.get<const char *(*)(const CvArtInfoAsset *)>(
        "_ZNK14CvArtInfoAsset6getKFMEv");
    auto shader = s.get<const char *(*)(const CvArtInfoUnit *)>(
        "_ZNK13CvArtInfoUnit12getShaderNIFEv");
    auto scale = s.get<float (*)(const CvScalableInfo *)>(
        "_ZNK14CvScalableInfo8getScaleEv");
    auto center=s.get<CvUnit*(*)(const CvPlot*)>("_ZNK6CvPlot18getDebugCenterUnitEv");
    auto plotFight=s.get<bool(*)(const CvPlot*)>("_ZNK6CvPlot10isFightingEv");
    auto unitFight=s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit10isFightingEv");
    auto always=s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit14isRenderAlwaysEv");
    auto index=s.get<int(*)(const CvSelectionGroup*,CvUnit*,int)>("_ZNK16CvSelectionGroup12getUnitIndexEP6CvUniti");
    int limit=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals23getUNIT_MULTISELECT_MAXEv")(s.gc);
    const auto *head = selection ? s.get<CvUnit*(*)(const CvSelectionGroup*)>(
        "_ZNK16CvSelectionGroup11getHeadUnitEv")(static_cast<CvSelectionGroup*>(selection)) : nullptr;
    const auto *cursorPlot = head ? s.get<CvPlot*(*)(const CvSelectionGroup*)>(
        "_ZNK16CvSelectionGroup4plotEv")(static_cast<CvSelectionGroup*>(selection)) : nullptr;
    int plots = s.get<int (*)(const CvMap *)>("_ZNK5CvMap8numPlotsEv")(&map);
    const bool debug =
        s.get<bool (*)(const CvGame *)>("_ZNK6CvGame11isDebugModeEv")(&game);
    for (size_t i = 0; i < count; ++i) {
      if (indices[i] < 0 || indices[i] >= plots)
        throw std::runtime_error("visible plot outside SDK map");
      auto *p = plot(&map, indices[i]);
      if (!p)
        throw std::runtime_error("missing visible SDK plot");
      if (!visible(p, TeamTypes(team), debug))
        continue;
      auto n = units(p);
      for (int j = 0; j < n; ++j) {
        auto *u = unit(p, j);
        if (!u)
          throw std::runtime_error("missing SDK unit on visible plot");
        if (invisible(u, TeamTypes(team), debug, true))
          continue;
        auto who = owner(u);
        auto time = era(&player(who));
        int entries = groups(u);
        if (entries < 0)
          throw std::runtime_error("negative source unit group count");
        x5_visible_unit row{who,
                            id(u),
                            indices[i],
                            direction(u, false),
                            domain(u)==DOMAIN_LAND,canMove(u),hasMoved(u),reinterpret_cast<uintptr_t>(u),
                            data->figures.size(),
                            size_t(entries),
                            type(&info(u)),
                            button(u)};
        for (int k = 0; k < entries; ++k) {
          auto *a = art(u, k, time);
          if (!a)
            throw std::runtime_error("active SDK unit style has no unit art");
          data->figures.push_back(
              {required(u, k), tag(a), nif(a), shader(a), kfm(a), scale(a)});
        }
        const auto visual=s.get<PlayerTypes(*)(const CvUnit*,TeamTypes)>("_ZNK6CvUnit14getVisualOwnerE9TeamTypes")(u,TeamTypes(team));
        if(visual==NO_PLAYER)throw std::runtime_error("visible unit has no visual owner");
        const auto pc=s.get<PlayerColorTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer14getPlayerColorEv")(&player(visual));
        const auto& held=s.get<CvPlayerColorInfo&(*)(CvGlobals*,PlayerColorTypes)>("_ZN9CvGlobals18getPlayerColorInfoE16PlayerColorTypes")(s.gc,pc);
        const auto primary=s.get<ColorTypes(*)(const CvPlayerColorInfo*)>("_ZNK17CvPlayerColorInfo19getColorTypePrimaryEv")(&held);
        const auto& color=s.get<CvColorInfo&(*)(CvGlobals*,ColorTypes)>("_ZN9CvGlobals12getColorInfoE10ColorTypes")(s.gc,primary);
        const auto& source=s.get<const NiColorA&(*)(const CvColorInfo*)>("_ZNK11CvColorInfo8getColorEv")(&color);
        row.color[0]=source.r;row.color[1]=source.g;row.color[2]=source.b;row.color[3]=source.a;
        row.visual_owner=visual;row.player_color=pc;row.primary_color=primary;
        row.center=center(p)==u; row.plot_fight=plotFight(p); row.unit_fight=unitFight(u);
        row.selection_limit=limit;
        row.selection_index=selection?index(static_cast<CvSelectionGroup*>(selection),u,limit):-1;
        row.render_always=always(u);
        if (u == head && cursorPlot) {
          row.selection_head = 1;
          row.cursor_xy[0] = s.get<float(*)(const CvPlot*)>("_ZNK6CvPlot9getPointXEv")(cursorPlot);
          row.cursor_xy[1] = s.get<float(*)(const CvPlot*)>("_ZNK6CvPlot9getPointYEv")(cursorPlot);
          row.below_water_cursor = s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit18isRenderBelowWaterEv")(u)
              && s.get<bool(*)(const CvPlot*)>("_ZNK6CvPlot7isWaterEv")(cursorPlot);
        }
        data->units.push_back(row);
      }
    }
    *out = {data.get(), data->units.data(), data->figures.data(),
            data->units.size(), data->figures.size(), selection && s.get<bool(*)(CvSelectionGroup*)>("_ZN16CvSelectionGroup6isBusyEv")(static_cast<CvSelectionGroup*>(selection))};
    data.release();
  });
}
extern "C" void x5_drop_figures(void *p) { delete static_cast<Storage *>(p); }

extern "C" int x5_misc_effect(void* mod,void* base,const char* token,x5_effect_art* out,x5_failure* err){
  return x5world::run(mod,base,err,[&](const x5world::Session& s){
   auto &mgr=s.get<CvArtFileMgr&(*)()>("_ZN12CvArtFileMgr11GetInstanceEv")();
   auto *a=s.get<CvArtInfoMisc*(*)(const CvArtFileMgr*,const char*)>("_ZNK12CvArtFileMgr14getMiscArtInfoEPKc")(&mgr,token);
   if(!a)throw std::runtime_error("missing SDK effect art");
   *out={s.get<const char*(*)(const CvArtInfoAsset*)>("_ZNK14CvArtInfoAsset6getKFMEv")(a),
         s.get<const char*(*)(const CvArtInfoAsset*)>("_ZNK14CvArtInfoAsset6getNIFEv")(a),
         s.get<float(*)(const CvScalableInfo*)>("_ZNK14CvScalableInfo8getScaleEv")(a),
         s.get<float(*)(CvGlobals*)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc)};
  });
}
