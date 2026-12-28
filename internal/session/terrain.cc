//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "terrain.h"
#include "CvGameAI.h"
#include "CvMap.h"
#include "CvMapGenerator.h"
#include "CvPlot.h"
#include "CvRandom.h"
using namespace x5world;

CvWString x5_sdk_map_name(void *mod, void *base) {
  Session s(mod, base);
  return s.get<CvWString (*)(const CvInitCore *)>(
      "_ZNK10CvInitCore16getMapScriptNameEv")(&s.core());
}


static void observe_generation_bounds(const Session &s, x5_generation *out) {
  auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
  out->plots = s.get<int (*)(const CvMap *)>("_ZNK5CvMap8numPlotsEv")(&map);
  out->terrain_kinds = s.get<int (*)(CvGlobals *)>(
      "_ZN9CvGlobals18getNumTerrainInfosEv")(s.gc);
  out->plot_kinds = NUM_PLOT_TYPES;
}
extern "C" int x5_generation_bounds_v1(void *mod, void *base,
                                       x5_generation *out, x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    observe_generation_bounds(s, out);
  });
}
extern "C" int x5_generator_open_v1(void *mod, void *base, void **owned,
                                    x5_generation *out, x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    auto slot = s.get<CvMapGenerator **>("_ZN14CvMapGenerator7m_pInstE");
    if (*slot)
      throw std::runtime_error("foreign SDK map generator");
    observe_generation_bounds(s, out);
    if (out->plots < 1 || out->terrain_kinds < 1)
      throw std::runtime_error(
          "generator requires allocated plots and an active terrain catalog");
    auto &worlds = s.infos<CvWorldInfo>("_ZN9CvGlobals12getWorldInfoEv");
    auto world = s.core().getWorldSize();
    if (world < 0 || size_t(world) >= worlds.size() || !worlds[world])
      throw std::runtime_error("generator has no active world info");
    auto description = s.get<const wchar_t *(*)(const CvInfoBase *, unsigned)>(
        "_ZNK10CvInfoBase14getDescriptionEj")(worlds[world], 0);

    const int size =
        std::snprintf(nullptr, 0, "Generating Random Map %ls, %ls...",
                      x5_sdk_map_name(mod, base).c_str(), description);
    if (size < 0 || size >= 256)
      throw std::runtime_error(
          "map or world name cannot fit the SDK's native progress message");
    auto &g =
        s.get<CvMapGenerator &(*)()>("_ZN14CvMapGenerator11GetInstanceEv")();
    *owned = &g;
    if (*slot != *owned)
      throw std::runtime_error("generator instance differs from SDK singleton");
  });
}


static void require_generator(const Session &s, void *owned) {
  if (!owned || *s.get<CvMapGenerator **>("_ZN14CvMapGenerator7m_pInstE") != owned)
    throw std::runtime_error("SDK generator ownership changed");
}
extern "C" int x5_generator_generate_v1(void *mod, void *base, void *owned,
                                        int elements, x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    require_generator(s, owned);
    s.get<void (*)(CvMapGenerator *)>(
        elements ? "_ZN14CvMapGenerator15addGameElementsEv"
                 : "_ZN14CvMapGenerator17generateRandomMapEv")(
        static_cast<CvMapGenerator *>(owned));
    require_generator(s, owned);
  });
}
extern "C" int x5_generator_snapshot_v1(void *mod, void *base, void *owned,
                                        x5_tile *out, size_t count,
                                        x5_generation *stats, x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    require_generator(s, owned);
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    auto total = s.get<int (*)(const CvMap *)>("_ZNK5CvMap8numPlotsEv")(&map);
    if (total < 1 || count != size_t(total) || !out)
      throw std::runtime_error("SDK map geometry changed during snapshot");
    auto plot =
        s.get<CvPlot *(*)(const CvMap *, int)>("_ZNK5CvMap11plotByIndexEi");
    auto typ =
        s.get<PlotTypes (*)(const CvPlot *)>("_ZNK6CvPlot11getPlotTypeEv");
    auto terrain = s.get<TerrainTypes (*)(const CvPlot *)>(
        "_ZNK6CvPlot14getTerrainTypeEv");
    auto area = s.get<int (*)(const CvPlot *)>("_ZNK6CvPlot7getAreaEv");
    auto feature=s.get<FeatureTypes(*)(const CvPlot*)>("_ZNK6CvPlot14getFeatureTypeEv");
    auto bonus=s.get<BonusTypes(*)(const CvPlot*,TeamTypes)>("_ZNK6CvPlot12getBonusTypeE9TeamTypes");
    auto improvement=s.get<ImprovementTypes(*)(const CvPlot*)>("_ZNK6CvPlot18getImprovementTypeEv");
    auto north=s.get<bool(*)(const CvPlot*)>("_ZNK6CvPlot10isNOfRiverEv");
    auto west=s.get<bool(*)(const CvPlot*)>("_ZNK6CvPlot10isWOfRiverEv");
    for (int i = 0; i < total; ++i) {
      auto *p = plot(&map, i);
      if (!p)
        throw std::runtime_error("generator left an empty plot");
      out[i] = {typ(p), terrain(p), area(p), feature(p), bonus(p, NO_TEAM), improvement(p), int(north(p)) | (int(west(p)) << 1)};
    }
    stats->land = s.get<int (*)(CvMap *)>("_ZN5CvMap12getLandPlotsEv")(&map);
    stats->areas = s.get<int (*)(CvMap *)>("_ZN5CvMap11getNumAreasEv")(&map);
    auto &game =
        s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    auto &rng =
        s.get<CvRandom &(*)(CvGame *)>("_ZN6CvGame10getMapRandEv")(&game);
    stats->seed =
        s.get<uint32_t (*)(CvRandom *)>("_ZN8CvRandom7getSeedEv")(&rng);
  });
}
extern "C" int x5_generator_close_v1(void *mod, void *base, void *owned,
                                     x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    auto slot = s.get<CvMapGenerator **>("_ZN14CvMapGenerator7m_pInstE");
    if (!owned || *slot != owned)
      throw std::runtime_error("generator identity changed before release");
    s.get<void (*)(CvMapGenerator *)>("_ZN14CvMapGeneratorD0Ev")(*slot);
    *slot = nullptr;
  });
}
