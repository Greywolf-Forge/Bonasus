//go:build bts319 && linux && amd64 && cgo

#include "flag.h"
#include "world_bridge.hpp"
#include "CvPlayerAI.h"
#include <memory>

static int flag_observation(void *module, void *base, int32_t id,
                            x5_flag_palette *v, x5_failure *e, bool full) {
  return x5world::run(module, base, e, [&](const x5world::Session &s) {
    const int count =
        s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
    if (id < 0 || id >= count)
      throw std::runtime_error("flag player outside active SDK roster");
    const auto &pl = s.get<CvPlayerAI &(*)(PlayerTypes)>(
        "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(id));
    int civ = s.get<CivilizationTypes (*)(const CvPlayer *)>(
        "_ZNK8CvPlayer19getCivilizationTypeEv")(&pl);
    if (civ < 0 || civ >= s.get<int (*)(CvGlobals *)>(
                              "_ZN9CvGlobals23getNumCivilizationInfosEv")(s.gc))
      throw std::runtime_error("flag player has no active civilization");
    v->era = s.get<EraTypes (*)(const CvPlayer *)>(
        "_ZNK8CvPlayer13getCurrentEraEv")(&pl);
    v->eras =
        s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals14getNumEraInfosEv")(s.gc);
    if (!full) return;
    v->palette = s.get<PlayerColorTypes (*)(const CvPlayer *)>(
        "_ZNK8CvPlayer14getPlayerColorEv")(&pl);
    const auto *palette =
        s.infos<CvPlayerColorInfo>("_ZN9CvGlobals18getPlayerColorInfoEv")
            .at(v->palette);
    if (!palette)
      throw std::runtime_error("empty player palette");
    v->primary = s.get<ColorTypes (*)(const CvPlayerColorInfo *)>(
        "_ZNK17CvPlayerColorInfo19getColorTypePrimaryEv")(palette);
    v->secondary = s.get<ColorTypes (*)(const CvPlayerColorInfo *)>(
        "_ZNK17CvPlayerColorInfo21getColorTypeSecondaryEv")(palette);
    v->white =
        s.get<bool (*)(const CvPlayer *)>("_ZNK8CvPlayer11isWhiteFlagEv")(&pl);
    if (v->white)
      v->white_index = s.get<int (*)(const CvGlobals *, const char *, bool)>(
          "_ZNK9CvGlobals20getInfoTypeForStringEPKcb")(s.gc, "COLOR_WHITE",
                                                       false);
    auto decal =
        std::make_unique<CvWString>(s.get<CvWString (*)(const CvPlayer *)>(
            "_ZNK8CvPlayer12getFlagDecalEv")(&pl));
    v->decal = reinterpret_cast<const x5_wide *>(decal->c_str());
    v->length = decal->size();
    v->storage = decal.release();
  });
}
extern "C" int x5_flag_art(void *module, void *base, int32_t id,
                            x5_flag_palette *v, x5_failure *e) {
  return flag_observation(module, base, id, v, e, false);
}
extern "C" int x5_flag_appearance(void *module, void *base, int32_t id,
                                   x5_flag_palette *v, x5_failure *e) {
  return flag_observation(module, base, id, v, e, true);
}
extern "C" void x5_flag_release(void *storage) {
  delete static_cast<CvWString *>(storage);
}
