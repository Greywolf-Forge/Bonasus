//go:build bts319 && linux && amd64 && cgo

#include "plot_art.h"
#include "world_bridge.hpp"

#include "CvArtFileMgr.h"
#include "CvPlot.h"

extern "C" int x5_plot_is_water_v1(void *mod, void *base, uintptr_t raw,
                                    int *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    if (!raw || !out)
      throw std::runtime_error("missing plot for isWater");
    *out = s.get<bool (*)(const CvPlot *)>("_ZNK6CvPlot7isWaterEv")(
        reinterpret_cast<const CvPlot *>(raw));
  });
}

extern "C" int x5_plot_bonus_art_tag_v1(void *mod, void *base, int ordinal,
                                         const char **out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    const auto *info =
        s.infos<CvBonusInfo>("_ZN9CvGlobals12getBonusInfoEv").at(ordinal);
    if (!info || !out)
      throw std::runtime_error("missing bonus art receiver");
    const auto *art = s.get<const CvArtInfoBonus *(*)(const CvBonusInfo *)>(
        "_ZNK11CvBonusInfo10getArtInfoEv")(info);
    if (!art)
      throw std::runtime_error("missing resolved bonus art");

    *out = s.get<const char *(*)(const CvAssetInfoBase *)>(
        "_ZNK15CvAssetInfoBase6getTagEv")(art);
  });
}

extern "C" int x5_plot_asset_v1(void *mod, void *base, int improvement,
                                int ordinal, x5_plot_asset *out,
                                x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    *out = {};
    const CvArtInfoScalableAsset *art;
    if (improvement) {
      auto *info =
          s.infos<CvImprovementInfo>("_ZN9CvGlobals18getImprovementInfoEv")
              .at(ordinal);
      const auto *a =
          s.get<const CvArtInfoImprovement *(*)(const CvImprovementInfo *)>(
              "_ZNK17CvImprovementInfo10getArtInfoEv")(info);
      if (!a)
        throw std::runtime_error("improvement has no SDK ArtInfo");
      art = a;
      out->shader_nif = s.get<const char *(*)(const CvArtInfoImprovement *)>(
          "_ZNK20CvArtInfoImprovement12getShaderNIFEv")(a);
      out->goody = s.get<bool (*)(const CvImprovementInfo *)>(
          "_ZNK17CvImprovementInfo7isGoodyEv")(info);
      out->riverside = s.get<bool (*)(const CvImprovementInfo *)>(
          "_ZNK17CvImprovementInfo19isRequiresRiverSideEv")(info);
    } else {
      auto *info =
          s.infos<CvBonusInfo>("_ZN9CvGlobals12getBonusInfoEv").at(ordinal);
      const auto *a = s.get<const CvArtInfoBonus *(*)(const CvBonusInfo *)>(
          "_ZNK11CvBonusInfo10getArtInfoEv")(info);
      if (!a)
        throw std::runtime_error("bonus has no SDK ArtInfo");
      art = a;
      out->shader_nif = s.get<const char *(*)(const CvArtInfoBonus *)>(
          "_ZNK14CvArtInfoBonus12getShaderNIFEv")(a);
    }
    out->nif = s.get<const char *(*)(const CvArtInfoAsset *)>(
        "_ZNK14CvArtInfoAsset6getNIFEv")(art);
    out->kfm = s.get<const char *(*)(const CvArtInfoAsset *)>(
        "_ZNK14CvArtInfoAsset6getKFMEv")(art);
    out->art_scale = s.get<float (*)(const CvScalableInfo *)>(
        "_ZNK14CvScalableInfo8getScaleEv")(art);
    out->global_scale = s.floatDefine(improvement ? "BONUS_SCALE" : "IMPROVEMENT_SCALE");
  });
}

extern "C" int x5_plot_river_size_v1(void *mod, void *base, float *out,
                                     x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    *out = s.get<float (*)(CvGlobals *)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc);
  });
}

extern "C" int x5_plot_river_fact_v1(void *mod, void *base, uintptr_t raw,
                                     int direction, int query, int *out,
                                     x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    const auto *p = reinterpret_cast<const CvPlot *>(raw);
    if (!p || direction < 0 || direction >= NUM_DIRECTION_TYPES)
      throw std::runtime_error("invalid direction or expired plot");
    auto d = static_cast<DirectionTypes>(direction);
    if (query == X5_PLOT_CROSSING) {
      *out = s.get<bool (*)(const CvPlot *, DirectionTypes)>(
          "_ZNK6CvPlot15isRiverCrossingE14DirectionTypes")(p, d);
    } else if (query == X5_PLOT_CLOCKWISE) {
      *out = s.get<bool (*)(const CvPlot *, DirectionTypes)>(
          "_ZNK6CvPlot28isRiverCrossingFlowClockwiseE14DirectionTypes")(p, d);
    } else if (query == X5_PLOT_NEIGHBOR_IMPROVEMENT) {
      const auto xy = s.plots();
      auto y = xy.y(p), x = xy.x(p);
      const auto *ys = s.get<int *(*)(CvGlobals *)>(
          "_ZN9CvGlobals17getPlotDirectionYEv")(s.gc);
      const auto *xs = s.get<int *(*)(CvGlobals *)>(
          "_ZN9CvGlobals17getPlotDirectionXEv")(s.gc);
      if (!ys || !xs)
        throw std::runtime_error("missing direction array");
      const auto &map =
          s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
      const auto *n = s.get<CvPlot *(*)(const CvMap *, int, int)>(
          "_ZNK5CvMap4plotEii")(&map, x + xs[d], y + ys[d]);
      *out = n ? s.get<ImprovementTypes (*)(const CvPlot *)>(
                     "_ZNK6CvPlot18getImprovementTypeEv")(n)
               : NO_IMPROVEMENT;
    } else
      throw std::runtime_error("unknown riverside plot query");
  });
}


extern "C" int x5_plot_revealed_v1(void* mod,void* base,uintptr_t raw,int* out,x5_failure* err){
 return x5world::run(mod,base,err,[&](const x5world::Session &s){
 const auto& game=s.get<CvGame&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
 auto team=s.get<TeamTypes(*)(const CvGame*)>("_ZNK6CvGame13getActiveTeamEv")(&game);
 *out=team!=NO_TEAM&&s.get<bool(*)(const CvPlot*,TeamTypes,bool)>("_ZNK6CvPlot10isRevealedE9TeamTypesb")(reinterpret_cast<CvPlot*>(raw),team,true);
 });
}
extern "C" int x5_plot_consume_dirty_v1(void* mod,void* base,uintptr_t raw,x5_failure* err){
 return x5world::run(mod,base,err,[&](const x5world::Session &s){
 auto* plot=reinterpret_cast<CvPlot*>(raw);
 s.get<void(*)(CvPlot*,bool)>("_ZN6CvPlot14setLayoutDirtyEb")(plot,false);
 s.get<void(*)(CvPlot*)>("_ZN6CvPlot23setLayoutStateToCurrentEv")(plot);
 });
}

extern "C" int x5_plot_light_v1(void *mod,void *base,const char **value,x5_failure *failure) {
 return x5world::run(mod,base,failure,[&](const x5world::Session &s){
 auto &mgr=s.get<CvArtFileMgr &(*)()>("_ZN12CvArtFileMgr11GetInstanceEv")();
 const auto *info=s.get<CvArtInfoInterface*(*)(const CvArtFileMgr*,const char*)>("_ZNK12CvArtFileMgr19getInterfaceArtInfoEPKc")(&mgr,"LIGHTING_UNITS");
 *value=info?s.get<const char*(*)(const CvAssetInfoBase*)>("_ZNK15CvAssetInfoBase7getPathEv")(info):nullptr;
 });
}



extern "C" int x5_plot_fallback_info_v1(void *mod, void *base, int improvement,
                                        int ordinal, uintptr_t *out,
                                        x5_failure *err) {
 return x5world::run(mod, base, err, [&](const x5world::Session &s) {
  if (improvement)
   *out = reinterpret_cast<uintptr_t>(s.infos<CvImprovementInfo>("_ZN9CvGlobals18getImprovementInfoEv").at(ordinal));
  else
   *out = reinterpret_cast<uintptr_t>(s.infos<CvBonusInfo>("_ZN9CvGlobals12getBonusInfoEv").at(ordinal));
 });
}
extern "C" int x5_plot_fallback_goody_v1(void *mod, void *base, int ordinal,
                                         int *out, x5_failure *err) {
 return x5world::run(mod, base, err, [&](const x5world::Session &s) {
  const auto *info = s.infos<CvImprovementInfo>("_ZN9CvGlobals18getImprovementInfoEv").at(ordinal);
  *out = s.get<bool (*)(const CvImprovementInfo *)>("_ZNK17CvImprovementInfo7isGoodyEv")(info);
 });
}
extern "C" int x5_plot_fallback_art_v1(void *mod, void *base, int improvement,
                                       uintptr_t raw, x5_plot_asset *out,
                                       x5_failure *err) {
 return x5world::run(mod, base, err, [&](const x5world::Session &s) {
  if (!raw) throw std::runtime_error("Plot fallback has no retained SDK Info");
  *out = {};
  const CvArtInfoScalableAsset *art;
  if (improvement) {
   const auto *info = reinterpret_cast<const CvImprovementInfo *>(raw);
   const auto *a = s.get<const CvArtInfoImprovement *(*)(const CvImprovementInfo *)>("_ZNK17CvImprovementInfo10getArtInfoEv")(info);
   if (!a) throw std::runtime_error("improvement has no SDK ArtInfo");
   art = a;
   out->shader_nif = s.get<const char *(*)(const CvArtInfoImprovement *)>("_ZNK20CvArtInfoImprovement12getShaderNIFEv")(a);
  } else {
   const auto *info = reinterpret_cast<const CvBonusInfo *>(raw);
   const auto *a = s.get<const CvArtInfoBonus *(*)(const CvBonusInfo *)>("_ZNK11CvBonusInfo10getArtInfoEv")(info);
   if (!a) throw std::runtime_error("bonus has no SDK ArtInfo");
   art = a;
   out->shader_nif = s.get<const char *(*)(const CvArtInfoBonus *)>("_ZNK14CvArtInfoBonus12getShaderNIFEv")(a);
  }
  out->nif = s.get<const char *(*)(const CvArtInfoAsset *)>("_ZNK14CvArtInfoAsset6getNIFEv")(art);
  out->kfm = s.get<const char *(*)(const CvArtInfoAsset *)>("_ZNK14CvArtInfoAsset6getKFMEv")(art);
  out->art_scale = s.get<float (*)(const CvScalableInfo *)>("_ZNK14CvScalableInfo8getScaleEv")(art);
  out->global_scale = s.floatDefine(improvement ? "BONUS_SCALE" : "IMPROVEMENT_SCALE");
 });
}
extern "C" int x5_plot_fallback_riverside_v1(void *mod, void *base, uintptr_t raw,
                                             int *out, x5_failure *err) {
 return x5world::run(mod, base, err, [&](const x5world::Session &s) {
  if (!raw) throw std::runtime_error("Plot Riverside has no retained ImprovementInfo");
  const auto *info = reinterpret_cast<const CvImprovementInfo *>(raw);
  *out = s.get<bool (*)(const CvImprovementInfo *)>("_ZNK17CvImprovementInfo19isRequiresRiverSideEv")(info);
 });
}
