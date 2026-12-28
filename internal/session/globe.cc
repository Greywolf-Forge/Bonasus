//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "CvGameAI.h"
#include "CvPlayerAI.h"
#include "CvPlot.h"
#include "CvUnit.h"
#include "globe.h"
#include "CvMap.h"
#include "globe_layer_result.hpp"

extern "C" int x5_globe_layers_v1(void *module, void *base, uintptr_t sink,
                                  x5_failure *failure) {
  return x5world::run(module, base, failure, [&](const x5world::Session &s) {
    auto &game =
        s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    using Read = void (*)(const CvGame *, std::vector<CvGlobeLayerData> &);
    std::vector<CvGlobeLayerData> descriptors;
    s.get<Read>(
        "_ZNK6CvGame14getGlobeLayersERSt6vectorI16CvGlobeLayerDataSaIS1_EE")(
        &game, descriptors);
    for (auto &item : descriptors) {
      x5abi::HostCallback host;
      x5_globe_layer(sink, item.m_eType, item.m_iNumOptions,
                     item.m_strName.data(), item.m_strButtonHelpTag.data(),
                     item.m_strButtonStyle.data(), item.m_bGlobeViewRequired,
                     item.m_bShouldCitiesZoom);
    }
  });
}

static void copy_globe_indicators(const x5world::Session &s,CvGameAI &game,
        std::vector<NiColorA> &colors, std::vector<CvPlotIndicatorData> &items,
        uintptr_t sink, float *plotSize) {
    *plotSize =
        s.get<float (*)(CvGlobals *)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc);
    static_assert(sizeof(NiColorA) == 4 * sizeof(float));
    if (!colors.empty()) {
      x5abi::HostCallback host;
      if (!x5_globe_colors(sink, &colors.front().r, colors.size()))
        throw std::runtime_error("cannot copy SDK globe texture colors");
    }
    const auto team = s.get<TeamTypes (*)(const CvGame *)>(
        "_ZNK6CvGame13getActiveTeamEv")(&game);
    for (auto &it : items) {
      if (it.m_bFlashing || it.m_bVisibleOnlyIfSelected ||
          it.m_bPersistentRotation)
        throw std::runtime_error(
            "layer requested an unsupported indicator animation");
      float x, y;
      if (it.m_pUnit) {
        if (it.m_bTestEnemyVisibility &&
            !s.get<bool (*)(const CvUnit *, TeamTypes)>(
                "_ZNK6CvUnit19shouldShowEnemyGlowE9TeamTypes")(it.m_pUnit,
                                                               team))
          continue;
        const auto *plot = s.get<CvPlot *(*)(const CvUnit *)>(
            "_ZNK6CvUnit4plotEv")(it.m_pUnit);
        if (!plot)
          continue;
        x = s.get<float (*)(const CvPlot *)>("_ZNK6CvPlot9getPointXEv")(plot);
        y = s.get<float (*)(const CvPlot *)>("_ZNK6CvPlot9getPointYEv")(plot);
      } else {
        x = it.m_Target.x;
        y = it.m_Target.y;
      }


      x5abi::HostCallback host;
      if (!x5_globe_indicator(
              sink, x, y, it.m_kColor.r, it.m_kColor.g, it.m_kColor.b,
              it.m_eVisibility, it.m_strIcon.data(),
              reinterpret_cast<x5_wide *>(it.m_strHelpText.data()),
              it.m_strHelpText.size()))
        throw std::runtime_error("cannot copy SDK plot indicator");
    }
}

extern "C" int x5_globe_result_indicators_v1(void *module, void *base,
       x5_globe_layer_owner *owner, uintptr_t sink, float *plotSize, x5_failure *failure) {
  return x5world::run(module, base, failure, [&](const x5world::Session &s) {
    auto &game = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    copy_globe_indicators(s,game,owner->colors,owner->items,sink,plotSize);
  });
}

extern "C" int x5_globe_indicators_v1(void *module, void *base, int layer,
                                      int option, uintptr_t sink,
                                      float *plotSize, x5_failure *failure) {
  return x5world::run(module, base, failure, [&](const x5world::Session &s) {
    auto &game =
        s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    auto id = s.get<PlayerTypes (*)(const CvGame *)>(
        "_ZNK6CvGame15getActivePlayerEv")(&game);
    if (id == NO_PLAYER)
      throw std::runtime_error("layer has no observing player");
    auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
        "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(id);
    std::vector<NiColorA> colors;
    std::vector<CvPlotIndicatorData> items;
    using Read =
        void (*)(const CvPlayer *, GlobeLayerTypes, int,
                 std::vector<NiColorA> &, std::vector<CvPlotIndicatorData> &);
    s.get<Read>("_ZNK8CvPlayer19getGlobeLayerColorsE15GlobeLayerTypesiRSt6vecto"
                "rI8NiColorASaIS2_EERS1_I19CvPlotIndicatorDataSaIS6_EE")(
        &player, GlobeLayerTypes(layer), option, colors, items);
    copy_globe_indicators(s,game,colors,items,sink,plotSize);
  });
}

extern "C" int x5_globe_layer_result_v1(
    void *module, void *base, int layer, int option,
    x5_globe_layer_result *out, x5_failure *failure) {
  *out = {};
  const int ok = x5world::run(module, base, failure, [&](const x5world::Session &s) {


    out->owner = new x5_globe_layer_owner;
    auto &game =
        s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    const auto id = s.get<PlayerTypes (*)(const CvGame *)>(
        "_ZNK6CvGame15getActivePlayerEv")(&game);
    if (id == NO_PLAYER)
      throw std::runtime_error("layer has no observing player");
    auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
        "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(id);
    using Read = void (*)(const CvPlayer *, GlobeLayerTypes, int,
                         std::vector<NiColorA> &,
                         std::vector<CvPlotIndicatorData> &);
    s.get<Read>(
        "_ZNK8CvPlayer19getGlobeLayerColorsE15GlobeLayerTypesiRSt6vecto"
        "rI8NiColorASaIS2_EERS1_I19CvPlotIndicatorDataSaIS6_EE")(
        &player, GlobeLayerTypes(layer), option,
        out->owner->colors, out->owner->items);
  });

  if (out->owner)
    *out = out->owner->view();
  return ok;
}

extern "C" void x5_globe_layer_result_drop_v1(x5_globe_layer_owner *owner) {
  delete owner;
}

extern "C" int x5_globe_num_plots_v1(
    void *module, void *base, int *out, x5_failure *failure) {
  return x5world::run(module, base, failure, [&](const x5world::Session &s) {
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    *out = s.get<int (*)(const CvMap *)>("_ZNK5CvMap8numPlotsEv")(&map);
  });
}

extern "C" int x5_globe_plot_xy_v1(
    void *module, void *base, int index, int *x, int *y, x5_failure *failure) {
  return x5world::run(module, base, failure, [&](const x5world::Session &s) {
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    const auto *plot = s.get<CvPlot *(*)(const CvMap *, int)>(
        "_ZNK5CvMap11plotByIndexEi")(&map, index);
    if (!plot)
      throw std::runtime_error("missing SDK globe layer plot");
    *x = s.plots().x(plot);
    *y = s.plots().y(plot);
  });
}
