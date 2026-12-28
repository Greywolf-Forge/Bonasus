//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "fog_map.h"
#include "CvMap.h"

extern "C" int x5_fog_geometry(void *m, void *b, int *w, int *h, int *wx,
                               int *wy, float *seen, float *dark,
                               x5_failure *e) {
  return x5world::run(m, b, e, [&](const x5world::Session &s) {
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    *w = s.get<int (*)(const CvMap *)>("_ZNK5CvMap12getGridWidthEv")(&map);
    *h = s.get<int (*)(const CvMap *)>("_ZNK5CvMap13getGridHeightEv")(&map);
    *wx = s.wrapsX(map);
    *wy = s.wrapsY(map);
    auto read = s.floatDefines();
    *seen = read("FOW_WAS_VISIBLE_COLOR");
    *dark = read("FOW_MINIMAP_WAS_VISIBLE_COLOR");
  });
}
extern "C" int x5_fog_map_update(void *m, void *b, x5_failure *e) {
  return x5world::run(m, b, e, [&](const x5world::Session &s) {
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    s.get<void (*)(CvMap *)>("_ZN5CvMap9updateFogEv")(&map);
  });
}
