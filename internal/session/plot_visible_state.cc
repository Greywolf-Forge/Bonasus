//go:build bts319 && linux && amd64 && cgo

#include "plot_builder.h"
#include "world_bridge.hpp"
#include "CvPlot.h"

extern "C" int x5_plot_visible_bonus_v1(void *mod, void *base, uintptr_t raw,
                                      x5_plot_visible_state *state,
                                      x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto *plot = reinterpret_cast<CvPlot *>(raw);
    if (!plot || !state)
      throw std::runtime_error("visible Bonus has no live Plot or retained fields");


    s.get<void (*)(CvPlot *, BonusTypes &, bool &, bool &)>(
        "_ZN6CvPlot20getVisibleBonusStateER10BonusTypesRbS2_")(
        plot, state->bonus, state->bonus_improved, state->bonus_worked);
  });
}

extern "C" int x5_plot_visible_improvement_v1(void *mod, void *base, uintptr_t raw,
                                            x5_plot_visible_state *state,
                                            x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto *plot = reinterpret_cast<CvPlot *>(raw);
    if (!plot || !state)
      throw std::runtime_error("visible Improvement has no live Plot or retained fields");
    s.get<void (*)(CvPlot *, ImprovementTypes &, bool &)>(
        "_ZN6CvPlot26getVisibleImprovementStateER16ImprovementTypesRb")(
        plot, state->improvement, state->improvement_worked);
  });
}

extern "C" int x5_plot_tree_position_v1(void *mod, void *base, uintptr_t raw,
                                      int *x, int *y, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    const auto *plot = reinterpret_cast<const CvPlot *>(raw);
    if (!plot || !x || !y)
      throw std::runtime_error("tree offset query has no live Plot or outputs");
    const auto xy = s.plots();
    *y = xy.y(plot);
    *x = xy.x(plot);
  });
}
