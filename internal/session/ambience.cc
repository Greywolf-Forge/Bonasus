//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "ambience.h"
#include "world_bridge.hpp"
#include "CvCity.h"
#include "CvGame.h"
#include "CvMap.h"
#include "CvPlot.h"
#include <cfloat>
#include <cmath>

namespace {
bool visible(const x5world::Session &s, const CvPlot *plot) {
  return s.get<bool (*)(const CvPlot *, bool)>(
      "_ZNK6CvPlot15isActiveVisibleEb")(plot, true);
}



void checkAxis(float p, float extent, int cells) {
  if (!std::isfinite(p) || !(extent > 0) || !std::isnormal(extent) || cells <= 0)
    throw std::runtime_error("invalid camera focus or SDK map extent");
  const double bound = std::fabs(double(p)) + double(extent) / 2;
  if (bound > FLT_MAX / 2 || (bound / extent) * cells > (1u << 30))
    throw std::runtime_error("camera focus outside SDK pointToPlot domain");
}
}



extern "C" int x5_ambient_river(void *mod, void *base, int x, int y,
                               void **holder, int *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    auto *plot = s.get<CvPlot *(*)(const CvMap *, int, int)>(
        "_ZNK5CvMap4plotEii")(&map, x, y);
    const auto xy = s.plots();
    if (!plot || xy.x(plot) != x || xy.y(plot) != y)
      throw std::runtime_error("ambient river outside current map");
    *holder = s.get<CvRiver *(*)(const CvPlot *)>(
        "_ZNK6CvPlot14getRiverSymbolEv")(plot);
    *out = *holder && visible(s, plot);
  });
}

extern "C" int x5_ambient_goody(void *mod, void *base, uintptr_t raw,
                               int *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    const auto *plot = reinterpret_cast<const CvPlot *>(raw);
    if (!plot)
      throw std::runtime_error("ambient improvement has no SDK plot");
    *out = s.get<bool (*)(const CvPlot *, TeamTypes)>(
               "_ZNK6CvPlot7isGoodyE9TeamTypes")(plot, NO_TEAM) &&
           visible(s, plot);
  });
}

extern "C" int x5_ambient_city_visible(void *mod, void *base, uintptr_t raw,
                                      int *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    const auto *city = reinterpret_cast<const CvCity *>(raw);
    if (!city)
      throw std::runtime_error("ambient city has no SDK owner");
    auto &game =
        s.get<CvGame &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    auto team = s.get<TeamTypes (*)(const CvGame *)>(
        "_ZNK6CvGame13getActiveTeamEv")(&game);
    *out = s.get<bool (*)(const CvCity *, TeamTypes, bool)>(
        "_ZNK6CvCity9isVisibleE9TeamTypesb")(city, team, true);
  });
}

extern "C" int x5_ambient_city_music(void *mod, void *base, uintptr_t raw,
                                    int *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    const auto *city = reinterpret_cast<const CvCity *>(raw);
    if (!city)
      throw std::runtime_error("ambient music has no SDK city");
    *out = s.get<int (*)(const CvCity *)>("_ZNK6CvCity16getMusicScriptIdEv")(city);
  });
}

extern "C" int x5_ambient_city_soundscape(void *mod, void *base, uintptr_t raw,
                                         int *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    const auto *city = reinterpret_cast<const CvCity *>(raw);
    if (!city)
      throw std::runtime_error("ambient soundscape has no SDK city");
    *out = s.get<int (*)(const CvCity *)>(
        "_ZNK6CvCity21getSoundscapeScriptIdEv")(city);
  });
}



extern "C" int x5_ambient_plot_soundscape(void *mod, void *base, float x,
                                         float y, int *out, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    using Extent = float (*)(CvMap *);
    using Cells = int (*)(const CvMap *);
    checkAxis(x, s.get<Extent>("_ZN5CvMap14getWidthCoordsEv")(&map),
              s.get<Cells>("_ZNK5CvMap12getGridWidthEv")(&map));
    checkAxis(y, s.get<Extent>("_ZN5CvMap15getHeightCoordsEv")(&map),
              s.get<Cells>("_ZNK5CvMap13getGridHeightEv")(&map));
    const auto *plot = s.get<CvPlot *(*)(CvMap *, float, float)>(
        "_ZN5CvMap11pointToPlotEff")(&map, x, y);
    *out = plot ? s.get<int (*)(const CvPlot *)>(
                      "_ZNK6CvPlot16getSoundScriptIdEv")(plot)
                : -1;
  });
}
