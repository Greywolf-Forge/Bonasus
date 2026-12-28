//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "route.h"
#include "CvMap.h"
#include "CvPlot.h"

using namespace x5world;
extern "C" int x5_route_counts(void *m, void *base, int *types, int *models,
                               x5_failure *f) {
  return run(m, base, f, [&](const Session &s) {
    *types =
        s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals16getNumRouteInfosEv")(s.gc);
    *models = s.get<int (*)(CvGlobals *)>(
        "_ZN9CvGlobals21getNumRouteModelInfosEv")(s.gc);
  });
}
extern "C" int x5_route_definition(void *m, void *base, int i, x5_route_row *v,
                                   x5_failure *f) {
  return run(m, base, f, [&](const Session &s) {
    auto &rows =
        s.infos<CvRouteModelInfo>("_ZN9CvGlobals17getRouteModelInfoEv");
    const auto *r = rows.at(i);
    if (!r)
      throw std::runtime_error("missing route model");
    using Text = const char *(*)(const CvRouteModelInfo *);
    v->type = s.get<RouteTypes (*)(const CvRouteModelInfo *)>(
        "_ZNK16CvRouteModelInfo12getRouteTypeEv")(r);
    v->animated = s.get<bool (*)(const CvRouteModelInfo *)>(
        "_ZNK16CvRouteModelInfo10isAnimatedEv")(r);
    v->path = s.get<Text>("_ZNK16CvRouteModelInfo12getModelFileEv")(r);
    v->late = s.get<Text>("_ZNK16CvRouteModelInfo16getLateModelFileEv")(r);
    v->connect = s.get<Text>("_ZNK16CvRouteModelInfo16getConnectStringEv")(r);
    v->model =
        s.get<Text>("_ZNK16CvRouteModelInfo21getModelConnectStringEv")(r);
    v->turns = s.get<Text>("_ZNK16CvRouteModelInfo15getRotateStringEv")(r);
  });
}
extern "C" int x5_route_observe(void *m, void *base, int x, int y,
                                int neighbors, x5_route_plot *v,
                                x5_failure *f) {
  return run(m, base, f, [&](const Session &s) {
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    auto plot =
        s.get<CvPlot *(*)(const CvMap *, int, int)>("_ZNK5CvMap4plotEii");
    auto *p = plot(&map, x, y);
    const auto xy = s.plots();
    if (!p || xy.x(p) != x || xy.y(p) != y)
      throw std::runtime_error("route outside canonical SDK map");
    v->holder =
        s.get<CvRoute *(*)(const CvPlot *)>("_ZNK6CvPlot14getRouteSymbolEv")(p);
    v->late = s.get<bool (*)(const CvPlot *)>("_ZNK6CvPlot12checkLateEraEv")(p);
    if (!neighbors)
      return;
    v->bias = s.floatDefine("ROUTE_Z_BIAS");
    const auto *dx = s.get<int *(*)(CvGlobals *)>(
        "_ZN9CvGlobals17getPlotDirectionXEv")(s.gc);
    const auto *dy = s.get<int *(*)(CvGlobals *)>(
        "_ZN9CvGlobals17getPlotDirectionYEv")(s.gc);
    if (!dx || !dy ||
        s.get<int (*)(const CvGlobals *)>("_ZNK9CvGlobals16getNumDirectionsEv")(
            s.gc) != NUM_DIRECTION_TYPES)
      throw std::runtime_error("SDK route direction contract unavailable");
    auto isRoute = s.get<bool (*)(const CvPlot *)>("_ZNK6CvPlot7isRouteEv");
    auto river = s.get<bool (*)(const CvPlot *, DirectionTypes)>(
        "_ZNK6CvPlot15isRiverCrossingE14DirectionTypes");
    for (int i = 0; i < NUM_DIRECTION_TYPES; i++) {
      const auto *adj = plot(&map, x + dx[i], y + dy[i]);
      v->adjacent[i] = adj && isRoute(adj);
      v->crossing[i] = river(p, DirectionTypes(i));
    }
  });
}
