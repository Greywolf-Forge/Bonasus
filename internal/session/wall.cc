//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "wall.h"
#include "CvPlayerAI.h"
#include "CvCity.h"
#include "CvMap.h"
#include "CvPlot.h"

void x5_wall_change(uintptr_t token, void *mod, void *base, CvCity *city,
                    bool add) {
  x5world::Session s(mod, base);
  if (!city)
    throw std::runtime_error("Great Wall requires a city");
  x5_wall_city v{};
  auto owner =
      s.get<PlayerTypes (*)(const CvCity *)>("_ZNK6CvCity8getOwnerEv")(city);
  v.owner = owner;
  v.city = s.get<int (*)(const CvCity *)>("_ZNK6CvCity5getIDEv")(city);
  int slots =
      s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
  if (owner < 0 || owner >= slots || v.city < 0)
    throw std::runtime_error("invalid Great Wall city owner");
  auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
      "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(owner);
  if (s.get<CvCity *(*)(const CvPlayer *, int)>("_ZNK8CvPlayer7getCityEi")(
          &player, v.city) != city)
    throw std::runtime_error("Great Wall city is absent from the SDK registry");
  v.entity = city->getEntity();
  v.graphics = s.get<bool (*)(const CvGlobals *)>(
      "_ZNK9CvGlobals21IsGraphicsInitializedEv")(s.gc);
  auto *seed = s.get<CvPlot *(*)(const CvCity *)>("_ZNK6CvCity4plotEv")(city);
  if (!seed)
    throw std::runtime_error("missing Great Wall city plot");
  auto area =
      s.get<int (*)(const CvPlot *)>("_ZNK6CvPlot21getAreaIdForGreatWallEv");
  auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
  const auto xy = s.plots();
  v.x = xy.x(seed);
  v.y = xy.y(seed);
  v.area = area(seed);
  v.width = s.get<int (*)(const CvMap *)>("_ZNK5CvMap12getGridWidthEv")(&map);
  v.height = s.get<int (*)(const CvMap *)>("_ZNK5CvMap13getGridHeightEv")(&map);
  v.wrap_x = s.wrapsX(map);
  v.wrap_y = s.wrapsY(map);
  std::vector<x5_wall_plot> plots;
  if (add) {
    int count = s.get<int (*)(const CvMap *)>("_ZNK5CvMap8numPlotsEv")(&map);
    if (count < 1 || int64_t(v.width) * v.height != count)
      throw std::runtime_error("invalid Great Wall SDK grid");
    const auto *dx = s.get<int *(*)(CvGlobals *)>(
        "_ZN9CvGlobals25getPlotCardinalDirectionXEv")(s.gc);
    const auto *dy = s.get<int *(*)(CvGlobals *)>(
        "_ZN9CvGlobals25getPlotCardinalDirectionYEv")(s.gc);
    static_assert(NUM_CARDINALDIRECTION_TYPES == 4);
    std::copy_n(dx, NUM_CARDINALDIRECTION_TYPES, v.dx);
    std::copy_n(dy, NUM_CARDINALDIRECTION_TYPES, v.dy);
    auto at =
        s.get<CvPlot *(*)(const CvMap *, int)>("_ZNK5CvMap11plotByIndexEi");
    auto ownerOf =
        s.get<PlayerTypes (*)(const CvPlot *)>("_ZNK6CvPlot8getOwnerEv");
    plots.reserve(count);
    for (int i = 0; i < count; i++) {
      auto *p = at(&map, i);
      if (!p)
        throw std::runtime_error("Great Wall grid has no plot");
      plots.push_back({ownerOf(p), area(p)});
    }
  }
  x5abi::HostCallback host;
  if (!x5_wall_request(token, reinterpret_cast<uintptr_t>(city), add, &v,
                       plots.data(), plots.size()))
    throw std::runtime_error("Great Wall host request failed");
}

extern "C" int x5_replay_wall(void* mod,void* base,uintptr_t token,uintptr_t expected,int32_t owner,int32_t id,x5_failure* f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
        "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(
        static_cast<PlayerTypes>(owner));
    auto *city = s.get<CvCity *(*)(const CvPlayer *, int)>(
        "_ZNK8CvPlayer7getCityEi")(&player, id);
    if (!city || uintptr_t(city) != expected)
      throw std::runtime_error("Great Wall queued city was replaced before "
                               "graphical initialization");
    x5_wall_change(token, mod, base, city, true);
  });
}
