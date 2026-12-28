//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "region.h"
#include "CvPlot.h"
#include "CvMap.h"

extern "C" int x5_region_source(void *m, void *base, int x0, int y0, int x1,
                                int y1, x5_patch_source *out, size_t count,
                                x5_failure *f) {
  return x5world::run(m, base, f, [&](const x5world::Session &s) {
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    auto w = s.get<int (*)(const CvMap *)>("_ZNK5CvMap12getGridWidthEv")(&map);
    auto h = s.get<int (*)(const CvMap *)>("_ZNK5CvMap13getGridHeightEv")(&map);
    if (x0 < 0 || y0 < 0 || x1 <= x0 || y1 <= y0 ||
        int64_t(x1) > int64_t(w) + 1 || int64_t(y1) > int64_t(h) + 1 ||
        uint64_t(x1 - x0) * uint64_t(y1 - y0) != count)
      throw std::runtime_error("invalid active SDK patch region");
    auto plot =
        s.get<CvPlot *(*)(const CvMap *, int, int)>("_ZNK5CvMap4plotEii");
    auto holder =
        s.get<CvRiver *(*)(const CvPlot *)>("_ZNK6CvPlot14getRiverSymbolEv");
    auto kind =
        s.get<PlotTypes (*)(const CvPlot *)>("_ZNK6CvPlot11getPlotTypeEv");
    auto water = s.get<bool (*)(const CvPlot *)>("_ZNK6CvPlot7isWaterEv");
    size_t index = 0;
    for (int row = y0; row < y1; ++row)
      for (int col = x0; col < x1; ++col) {
        auto &patch = out[index++];
        int x = col - 1, y = h - row;
        constexpr int dx[4] = {0, 1, 1, 0}, dy[4] = {0, 0, -1, -1};
        for (int i = 0; i < 4; ++i) {
          auto *p = plot(&map, x + dx[i], y + dy[i]);
          if (!p)
            continue;
          patch.present |= 1U << i;
          patch.corners[i].kind = kind(p);
          patch.corners[i].water = water(p);
          if (i == 0)
            patch.symbol = holder(p);
        }
      }
  });
}
