//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "river.h"
#include "CvMap.h"
#include "CvArtFileMgr.h"
#include "CvPlot.h"

extern "C" int x5_river_source(void *m, void *base, int x, int y,
                               x5_river_view *out, x5_failure *failure) {
  return x5world::run(m, base, failure, [&](const x5world::Session &s) {
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    auto plot =
        s.get<CvPlot *(*)(const CvMap *, int, int)>("_ZNK5CvMap4plotEii");
    const auto *p = plot(&map, x, y);
    const auto xy = s.plots();
    if (!p || xy.x(p) != x || xy.y(p) != y)
      throw std::runtime_error("river source outside canonical map");
    out->holder =
        s.get<CvRiver *(*)(const CvPlot *)>("_ZNK6CvPlot14getRiverSymbolEv")(p);
    out->plot_x =
        s.get<float (*)(const CvPlot *)>("_ZNK6CvPlot9getPointXEv")(p);
    out->plot_y =
        s.get<float (*)(const CvPlot *)>("_ZNK6CvPlot9getPointYEv")(p);
    out->plot_size =
        s.get<float (*)(CvGlobals *)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc);
    out->z_bias = s.floatDefine("RIVER_Z_BIAS");
    auto kind =
        s.get<PlotTypes (*)(const CvPlot *)>("_ZNK6CvPlot11getPlotTypeEv");
    using Flag = bool (*)(const CvPlot *);
    using Dir = CardinalDirectionTypes (*)(const CvPlot *);
    auto water = s.get<Flag>("_ZNK6CvPlot7isWaterEv"),
         north = s.get<Flag>("_ZNK6CvPlot10isNOfRiverEv"),
         west = s.get<Flag>("_ZNK6CvPlot10isWOfRiverEv");
    auto we = s.get<Dir>("_ZNK6CvPlot19getRiverWEDirectionEv"),
         ns = s.get<Dir>("_ZNK6CvPlot19getRiverNSDirectionEv");
    auto feat = s.get<FeatureTypes (*)(const CvPlot *)>(
        "_ZNK6CvPlot14getFeatureTypeEv");
    auto art = s.get<const CvArtInfoFeature *(*)(const CvFeatureInfo *)>(
        "_ZNK13CvFeatureInfo10getArtInfoEv");
    auto river = s.get<bool (*)(const CvArtInfoFeature *)>(
        "_ZNK16CvArtInfoFeature10isRiverArtEv");
    auto varieties = s.get<int (*)(const CvArtInfoFeature *)>(
        "_ZNK16CvArtInfoFeature15getNumVarietiesEv");
    auto variety = s.get<const CvArtInfoFeature::FeatureVariety
                             &(*)(const CvArtInfoFeature *, int)>(
        "_ZNK16CvArtInfoFeature10getVarietyEi");
    auto &infos = s.infos<CvFeatureInfo>("_ZN9CvGlobals14getFeatureInfoEv");
    const int dx[] = {0, 1, 1, 0}, dy[] = {0, 0, -1, -1};
    for (int i = 0; i < 4; ++i) {
      auto *v = plot(&map, x + dx[i], y + dy[i]);
      if (!v)
        continue;
      auto &r = out->corners[i];
      r.present = 1;
      r.height = {kind(v), we(v), ns(v), water(v), north(v), west(v)};
      const auto feature = feat(v);
      if (feature == NO_FEATURE)
        continue;
      if (feature < 0 || size_t(feature) >= infos.size() || !infos[feature])
        throw std::runtime_error("river corner references missing FeatureInfo");
      const auto *a = art(infos[feature]);
      if (!a)
        throw std::runtime_error("river corner lacks FeatureArt");
      r.river_art = river(a);
      if (!r.river_art)
        continue;
      if (varieties(a) < 1)
        throw std::runtime_error("river feature lacks variety zero");
      const auto &first = variety(a, 0);
      if (first.getNumArtPieces() < 1 ||
          first.getFeatureArtPiece(0).getNumArtModels() < 1)
        throw std::runtime_error("river feature lacks first model");
      r.flood_texture =
          first.getFeatureArtPiece(0).getArtModel(0).getModelFile().c_str();
    }
  });
}

extern "C" int x5_river_art(void *m, void *base, x5_river_material *out,
                            x5_failure *f) {
  return x5world::run(m, base, f, [&](const x5world::Session &s) {
    auto &mgr =
        s.get<CvArtFileMgr &(*)()>("_ZN12CvArtFileMgr11GetInstanceEv")();
    const auto &rows = mgr.getMiscArtInfo();
    auto name = s.get<const char *(*)(const CvInfoBase *)>(
        "_ZNK10CvInfoBase7getTypeEv");
    auto path = s.get<const char *(*)(const CvAssetInfoBase *)>(
        "_ZNK15CvAssetInfoBase7getPathEv");
    auto lookup = [&](const char *tag) -> const char * {
      for (auto *art : rows)
        if (art && name(art) && std::strcmp(name(art), tag) == 0)
          return path(art);
      return nullptr;
    };
    *out = {lookup("RIVER_BASE_TEXTURE"), lookup("RIVER_NORMAL_MAP_TEXTURE"),
            lookup("RIVER_NORMAL_MAP_MED_TEXTURE"),
            lookup("RIVER_FLOOD_PLAIN_TEXTURE"),
            lookup("RIVER_FLOOD_PLAIN_MASK_TEXTURE")};
  });
}
