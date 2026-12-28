//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "private_scene_queries.h"
#include "world_bridge.hpp"
#include "CvGameAI.h"

namespace {
const CvCivilizationInfo *private_civilization(const x5world::Session &s, int32_t id) {
 const auto &rows = s.infos<CvCivilizationInfo>("_ZN9CvGlobals19getCivilizationInfoEv");
 if (id < 0 || size_t(id) >= rows.size() || !rows[id])
  throw std::runtime_error("scene query: civilization is outside the active SDK catalog");
 return rows[id];
}
}

extern "C" int x5_private_scene_scalar(void *mod, void *base, int field,
 int32_t id, int32_t *out, x5_failure *err) {
 return x5world::run(mod, base, err, [&](const x5world::Session &s) {
  switch (field) {
  case X5_PRIVATE_SCENE_ACTIVE_PLAYER: {
   auto &game = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
   *out = s.get<PlayerTypes (*)(const CvGame *)>(
    "_ZNK6CvGame15getActivePlayerEv")(&game);
   break;
  }
  case X5_PRIVATE_SCENE_CIVILIZATION_COUNT:
   *out = s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals23getNumCivilizationInfosEv")(s.gc);
   break;
  case X5_PRIVATE_SCENE_CIVILIZATION_PALETTE:
   *out = s.get<int (*)(const CvCivilizationInfo *)>(
    "_ZNK18CvCivilizationInfo21getDefaultPlayerColorEv")(private_civilization(s, id));
   break;
  default: throw std::runtime_error("unknown scene property query");
  }
 });
}

extern "C" int x5_private_scene_civilization_flag(void *mod, void *base,
 int32_t civilization, const char **out, x5_failure *err) {
 return x5world::run(mod, base, err, [&](const x5world::Session &s) {
  *out = s.get<const char *(*)(const CvCivilizationInfo *)>(
   "_ZNK18CvCivilizationInfo14getFlagTextureEv")(private_civilization(s, civilization));
 });
}
