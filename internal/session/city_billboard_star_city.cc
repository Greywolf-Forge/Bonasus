//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "city_billboard_star_city.h"
#include "CvCity.h"
#include <stdexcept>

extern "C" int x5_city_billboard_star_city_v1(
    void *mod, void *base, uintptr_t raw, int32_t *out, x5_failure *failure) {
  return x5world::run(mod, base, failure, [&](const x5world::Session &s) {
    if (!raw || !out)
      throw std::runtime_error("City Billboard isStarCity lacks its borrowed city/output");
    *out = s.get<bool (*)(const CvCity *)>("_ZNK6CvCity10isStarCityEv")(
        reinterpret_cast<const CvCity *>(raw));
  });
}
