//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "culture.h"
#include "CvGameAI.h"
#include "CvMap.h"
#include "CvPlot.h"

extern "C" int x5_culture_cells(void *module, void *base, int width, int height,
                                int viewer, x5_culture_cell *out, size_t length,
                                x5_failure *f) {
  return x5world::run(module, base, f, [&](const x5world::Session &s) {
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    auto w = s.get<int (*)(const CvMap *)>("_ZNK5CvMap12getGridWidthEv")(&map);
    auto h = s.get<int (*)(const CvMap *)>("_ZNK5CvMap13getGridHeightEv")(&map);
    if (!out || w <= 0 || h <= 0 || w != width || h != height ||
        (size_t(w) + 2) * (size_t(h) + 2) != length)
      throw std::runtime_error("culture grid differs from active map");
    auto &game =
        s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    auto team = s.get<TeamTypes (*)(const CvGame *)>(
        "_ZNK6CvGame13getActiveTeamEv")(&game);
    if (team != viewer)
      throw std::runtime_error("culture team differs from visibility surface");
    auto plot =
        s.get<CvPlot *(*)(const CvMap *, int, int)>("_ZNK5CvMap4plotEii");
    auto revealed = s.get<PlayerTypes (*)(const CvPlot *, TeamTypes, bool)>(
        "_ZNK6CvPlot16getRevealedOwnerE9TeamTypesb");
    auto water = s.get<bool (*)(const CvPlot *)>("_ZNK6CvPlot7isWaterEv");
    auto river =
        s.get<CvRiver *(*)(const CvPlot *)>("_ZNK6CvPlot14getRiverSymbolEv");
    for (int64_t y = -1; y <= h; ++y) {
      for (int64_t x = -1; x <= w; ++x) {
        auto *p = plot(&map, int(x), int(y));
        *out++ = {p && team != NO_TEAM ? int(revealed(p, team, true)) : -1,
                  !p || water(p), p ? river(p) : nullptr};
      }
    }
  });
}
