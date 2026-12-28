//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "relief.h"
#include "CvArtFileMgr.h"
#include "CvMap.h"
#include "CvPlot.h"
#include <memory>
#include <cstring>
using namespace x5world;
namespace {
struct Owned {
  std::vector<x5_relief_plot> plots;
  std::vector<x5_relief_model> models;
};
const char *fixed(const char *s) {
  if (!s || !std::memchr(s, 0, 32))
    throw std::runtime_error("unterminated RiverModelInfo TCHAR[32]");
  return s;
}
}
extern "C" int x5_relief_observe(void *mod, void *base, x5_relief_map *out,
                                 x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    const auto active = s.get<int (*)(CvGlobals *)>(
        "_ZN9CvGlobals20getActiveLandscapeIDEv")(s.gc);
    auto &infos = s.infos<CvLandscapeInfo>("_ZN9CvGlobals16getLandscapeInfoEv");
    if (active < 0 || size_t(active) >= infos.size() || !infos[active] ||
        !infos[0])
      throw std::runtime_error("no active SDK landscape");
    auto *l = infos[active];
    auto *grid = infos[0];


    out->random = s.get<bool (*)(const CvLandscapeInfo *)>(
        "_ZNK15CvLandscapeInfo11isRandomMapEv")(l);
    out->height_file = s.get<const char *(*)(CvLandscapeInfo *)>(
        "_ZN15CvLandscapeInfo12getHeightMapEv")(l);
    auto &art =
        s.get<CvArtFileMgr &(*)()>("_ZN12CvArtFileMgr11GetInstanceEv")();
    using InterfaceLookup =
        CvArtInfoInterface *(*)(const CvArtFileMgr *, const char *);
    const auto *sun =
        s.get<InterfaceLookup>("_ZNK12CvArtFileMgr19getInterfaceArtInfoEPKc")(
            &art, "LIGHTING_SUNLIGHT");
    if (sun)
      out->sun_file = s.get<const char *(*)(const CvAssetInfoBase *)>(
          "_ZNK15CvAssetInfoBase7getPathEv")(sun);
    out->water = s.get<int (*)(const CvLandscapeInfo *)>(
        "_ZNK15CvLandscapeInfo14getWaterHeightEv")(l);
    out->cell_x = s.get<int (*)(const CvLandscapeInfo *)>(
        "_ZNK15CvLandscapeInfo21getHorizontalGameCellEv")(grid);
    out->cell_y = s.get<int (*)(const CvLandscapeInfo *)>(
        "_ZNK15CvLandscapeInfo19getVerticalGameCellEv")(grid);
    auto zscale = s.get<float (*)(const CvLandscapeInfo *)>(
        "_ZNK15CvLandscapeInfo9getZScaleEv");
    out->z_scale = zscale(grid);
    out->water_z_scale = zscale(l);
    out->hill_scale = s.get<float (*)(const CvLandscapeInfo *)>(
        "_ZNK15CvLandscapeInfo12getHillScaleEv")(grid);
    out->peak_scale = s.get<float (*)(const CvLandscapeInfo *)>(
        "_ZNK15CvLandscapeInfo12getPeakScaleEv")(grid);
    out->plot_size =
        s.get<float (*)(CvGlobals *)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc);
    out->hires_option = GRAPHICOPTION_HIRES_TERRAIN;
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    out->width =
        s.get<int (*)(const CvMap *)>("_ZNK5CvMap12getGridWidthEv")(&map);
    out->height =
        s.get<int (*)(const CvMap *)>("_ZNK5CvMap13getGridHeightEv")(&map);
    out->wrap_x = s.wrapsX(map);
    out->wrap_y = s.wrapsY(map);
    const auto n = s.get<int (*)(const CvMap *)>("_ZNK5CvMap8numPlotsEv")(&map);
    if (n <= 0 || int64_t(out->width) * out->height != n)
      throw std::runtime_error("invalid SDK map extent");
    auto rows = std::make_unique<Owned>();
    rows->plots.reserve(n);
    auto lookup =
        s.get<CvPlot *(*)(const CvMap *, int)>("_ZNK5CvMap11plotByIndexEi");
    auto kind =
        s.get<PlotTypes (*)(const CvPlot *)>("_ZNK6CvPlot11getPlotTypeEv");
    using Flag = bool (*)(const CvPlot *);
    auto water = s.get<Flag>("_ZNK6CvPlot7isWaterEv"),
         north = s.get<Flag>("_ZNK6CvPlot10isNOfRiverEv"),
         west = s.get<Flag>("_ZNK6CvPlot10isWOfRiverEv");
    using Direction = CardinalDirectionTypes (*)(const CvPlot *);
    auto we = s.get<Direction>("_ZNK6CvPlot19getRiverWEDirectionEv"),
         ns = s.get<Direction>("_ZNK6CvPlot19getRiverNSDirectionEv");
    for (int i = 0; i < n; i++) {
      const auto *p = lookup(&map, i);
      if (!p)
        throw std::runtime_error("missing SDK relief plot");
      rows->plots.push_back(
          {kind(p), we(p), ns(p), water(p), north(p), west(p)});
    }
    using Text = const char *(*)(const CvRiverModelInfo *);
    auto file = s.get<Text>("_ZNK16CvRiverModelInfo12getModelFileEv"),
         border = s.get<Text>("_ZNK16CvRiverModelInfo13getBorderFileEv"),
         connect = s.get<Text>("_ZNK16CvRiverModelInfo16getConnectStringEv"),
         rotate = s.get<Text>("_ZNK16CvRiverModelInfo15getRotateStringEv"),
         delta = s.get<Text>("_ZNK16CvRiverModelInfo14getDeltaStringEv");
    auto texture = s.get<int (*)(const CvRiverModelInfo *)>(
        "_ZNK16CvRiverModelInfo15getTextureIndexEv");
    for (auto *r :
         s.infos<CvRiverModelInfo>("_ZN9CvGlobals17getRiverModelInfoEv")) {
      if (!r)
        throw std::runtime_error("null SDK RiverModelInfo");
      rows->models.push_back({file(r), fixed(connect(r)), fixed(rotate(r)),
                              fixed(delta(r)), border(r), texture(r)});
    }
    out->plots = rows->plots.data();
    out->models = rows->models.data();
    out->nplots = rows->plots.size();
    out->nmodels = rows->models.size();
    out->owner = rows.release();
  });
}
extern "C" void x5_relief_drop(void *ptr) { delete static_cast<Owned *>(ptr); }
