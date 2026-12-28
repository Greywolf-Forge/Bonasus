//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "world_flag_appearance.h"
#include "world_bridge.hpp"
#include "CvPlayerAI.h"
#include <memory>

namespace {
const CvPlayer &flag_player(const x5world::Session &s, int32_t id) {
 if (id < 0 || id >= s.playerCount())
  throw std::runtime_error("flag lookup: player is outside the active SDK roster");
 return s.get<CvPlayerAI &(*)(PlayerTypes)>(
  "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(id));
}
}

extern "C" int x5_flag_appearance_scalar(void *mod, void *base, int32_t player,
 int field, int32_t palette, int32_t *out, x5_failure *err) {
 return x5world::run(mod, base, err, [&](const x5world::Session &s) {
  switch (field) {
  case X5_FLAG_APPEARANCE_PALETTE:
   *out = s.get<PlayerColorTypes (*)(const CvPlayer *)>(
    "_ZNK8CvPlayer14getPlayerColorEv")(&flag_player(s, player));
   break;
  case X5_FLAG_APPEARANCE_WHITE:
   *out = s.get<bool (*)(const CvPlayer *)>(
    "_ZNK8CvPlayer11isWhiteFlagEv")(&flag_player(s, player));
   break;
  case X5_FLAG_APPEARANCE_WHITE_COLOR:
   *out = s.get<int (*)(const CvGlobals *, const char *, bool)>(
    "_ZNK9CvGlobals20getInfoTypeForStringEPKcb")(s.gc, "COLOR_WHITE", false);
   break;
  case X5_FLAG_APPEARANCE_PRIMARY:
  case X5_FLAG_APPEARANCE_SECONDARY: {
   const auto &rows = s.infos<CvPlayerColorInfo>("_ZN9CvGlobals18getPlayerColorInfoEv");
   if (palette < 0 || size_t(palette) >= rows.size() || !rows[palette])
    throw std::runtime_error("flag lookup: palette is outside the active SDK catalog");
   const char *symbol = field == X5_FLAG_APPEARANCE_PRIMARY ?
    "_ZNK17CvPlayerColorInfo19getColorTypePrimaryEv" :
    "_ZNK17CvPlayerColorInfo21getColorTypeSecondaryEv";
   *out = s.get<int (*)(const CvPlayerColorInfo *)>(symbol)(rows[palette]);
   break;
  }
  default: throw std::runtime_error("unknown flag property query");
  }
 });
}

extern "C" int x5_flag_appearance_color_lane(void *mod, void *base, int32_t id,
 int lane, float *out, x5_failure *err) {
 return x5world::run(mod, base, err, [&](const x5world::Session &s) {
  if (lane < 0 || lane >= 4) throw std::runtime_error("flag color channel is outside NiColorA");


  const auto &rows = s.infos<CvColorInfo>("_ZN9CvGlobals12getColorInfoEv");
  if (id < 0 || size_t(id) >= rows.size() || !rows[id])
   throw std::runtime_error("flag color is outside the active SDK catalog");
  const auto &color = s.get<const NiColorA &(*)(const CvColorInfo *)>(
   "_ZNK11CvColorInfo8getColorEv")(rows[id]);
  switch (lane) { case 0: *out = color.r; break; case 1: *out = color.g; break;
   case 2: *out = color.b; break; case 3: *out = color.a; break; }
 });
}

extern "C" int x5_flag_appearance_decal(void *mod, void *base, int32_t player,
 x5_flag_palette *out, x5_failure *err) {
 return x5world::run(mod, base, err, [&](const x5world::Session &s) {
  auto decal = std::make_unique<CvWString>(s.get<CvWString (*)(const CvPlayer *)>(
   "_ZNK8CvPlayer12getFlagDecalEv")(&flag_player(s, player)));
  out->decal = reinterpret_cast<const x5_wide *>(decal->c_str());
  out->length = decal->size();
  out->storage = decal.release();
 });
}
