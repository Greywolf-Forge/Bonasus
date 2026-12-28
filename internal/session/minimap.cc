//go:build bts319 && linux && amd64 && cgo

#include "minimap.h"
#include "world_bridge.hpp"

#include "CvMap.h"
#include "CvGameAI.h"
#include "CvPlot.h"
extern "C" int x5_minimap_extents_v1(void *module, void *base, int *w, int *h,
                                     int *rw, int *rh, x5_failure *e) {
  return x5world::run(module, base, e, [&](const x5world::Session &s) {
    auto &m = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    *h = s.get<int (*)(const CvMap *)>("_ZNK5CvMap13getGridHeightEv")(&m);
    *w = s.get<int (*)(const CvMap *)>("_ZNK5CvMap12getGridWidthEv")(&m);
    auto define = s.get<int (*)(const CvGlobals *, const char *)>(
        "_ZNK9CvGlobals12getDefineINTEPKc");
    *rh = define(s.gc, "MINIMAP_RENDER_SIZE");
    *rw = define(s.gc, "MINIMAP_RENDER_SIZE");
  });
}
extern "C" int x5_minimap_refresh_v1(void *module, void *base, x5_failure *e) {
  return x5world::run(module, base, e, [&](const x5world::Session &s) {
    auto &m = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    s.get<void (*)(CvMap *)>("_ZN5CvMap18updateMinimapColorEv")(&m);
  });
}

extern "C" int x5_minimap_center(void *m, void *b, int *out, x5_failure *e) {
  return x5world::run(m, b, e, [&](const x5world::Session &s) {
    auto &g =
        s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    *out = s.get<bool (*)(const CvGame *)>(
        "_ZNK6CvGame19shouldCenterMinimapEv")(&g);
  });
}
extern "C" int x5_minimap_geometry(void *m, void *b, int *wx, int *wy, float *x,
                                   float *y, uint8_t *revealed, size_t n,
                                   x5_failure *e) {
  return x5world::run(m, b, e, [&](const x5world::Session &s) {
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    *wx = s.wrapsX(map);
    *wy = s.wrapsY(map);
    if (revealed) {
      const auto count =
          s.get<int (*)(const CvMap *)>("_ZNK5CvMap8numPlotsEv")(&map);
      if (count <= 0 || static_cast<size_t>(count) != n)
        throw std::runtime_error("minimap was created for a different map");
      auto &game =
          s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
      auto active =
          s.get<TeamTypes (*)(const CvGame *)>("_ZNK6CvGame13getActiveTeamEv");
      auto plot =
          s.get<CvPlot *(*)(const CvMap *, int)>("_ZNK5CvMap11plotByIndexEi");
      auto isRevealed = s.get<bool (*)(const CvPlot *, TeamTypes, bool)>(
          "_ZNK6CvPlot10isRevealedE9TeamTypesb");
      for (int i = 0; i < count; ++i) {
        auto *current = plot(&map, i);
        if (!current)
          throw std::runtime_error("missing native minimap plot");
        revealed[i] = isRevealed(current, active(&game), true);
      }
    }
    auto size = s.get<float (*)(CvGlobals *)>("_ZN9CvGlobals12getPLOT_SIZEEv");
    *x = size(s.gc);
    *y = size(s.gc);
  });
}

extern "C" int x5_minimap_revealed_owners(void *module, void *base, int32_t *owners,
                                         size_t length, x5_failure *e) {
  return x5world::run(module, base, e, [&](const x5world::Session &s) {
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    const int count = s.get<int (*)(const CvMap *)>("_ZNK5CvMap8numPlotsEv")(&map);
    if (count <= 0 || static_cast<size_t>(count) != length)
      throw std::runtime_error("minimap territory requested for a different map");
    auto &game = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    auto team = s.get<TeamTypes (*)(const CvGame *)>("_ZNK6CvGame13getActiveTeamEv")(&game);
    auto plot = s.get<CvPlot *(*)(const CvMap *, int)>("_ZNK5CvMap11plotByIndexEi");
    auto owner = s.get<PlayerTypes (*)(const CvPlot *, TeamTypes, bool)>("_ZNK6CvPlot16getRevealedOwnerE9TeamTypesb");
    for (int i = 0; i < count; ++i) {
      auto *cell = plot(&map, i);
      if (!cell) throw std::runtime_error("missing native minimap plot");
      owners[i] = owner(cell, team, true);
    }
  });
}

extern "C" int x5_minimap_clear_color(void *module, void *base, int32_t *id, x5_failure *e) {
  return x5world::run(module, base, e, [&](const x5world::Session &s) {
    auto lookup = s.get<int (*)(const CvGlobals *, const char *, bool)>("_ZNK9CvGlobals20getInfoTypeForStringEPKcb");
    *id = lookup(s.gc, "COLOR_CLEAR", false);
  });
}
