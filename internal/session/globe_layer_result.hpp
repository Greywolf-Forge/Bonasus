// SPDX-License-Identifier: MIT
#pragma once
#include "CvGameCoreDLL.h"
#include "CvStructs.h"
#include "globe.h"
#include <vector>




struct x5_globe_layer_owner {
  std::vector<NiColorA> colors;
  std::vector<CvPlotIndicatorData> items;

  x5_globe_layer_result view() noexcept {
    static_assert(sizeof(NiColorA) == 4 * sizeof(float));
    return {this, colors.empty() ? nullptr : &colors.front().r,
            colors.size(), items.size()};
  }
};
