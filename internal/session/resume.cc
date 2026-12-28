//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "CvGameAI.h"
#include "CvMap.h"
#include "CvPlayerAI.h"
#include "CvUnit.h"
#include "cold.h"

extern "C" void x5_resume_drop(x5_resume_world *out) {
  delete[] out->local_units;
}

extern "C" int x5_cold_ready(void *mod, void *base, x5_resume_world *out,
                             x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    auto &g =
        s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    const auto &core = s.core();
    if (core.getType() != GAME_SP_LOAD ||
        !s.get<bool (*)(const CvGame *)>("_ZNK6CvGame18isFinalInitializedEv")(
            &g) ||
        s.get<bool (*)(const CvGame *)>("_ZNK6CvGame17isGameMultiPlayerEv")(&g))
      throw std::runtime_error(
          "native world is not a finalized single-player load");
    out->turn = s.get<int (*)(CvGame *)>("_ZN6CvGame11getGameTurnEv")(&g);
    out->slice =
        s.get<int (*)(const CvGame *)>("_ZNK6CvGame12getTurnSliceEv")(&g);
    out->elapsed = s.get<int (*)(const CvGame *)>(
        "_ZNK6CvGame19getElapsedGameTurnsEv")(&g);
    out->active = s.get<PlayerTypes (*)(const CvGame *)>(
        "_ZNK6CvGame15getActivePlayerEv")(&g);
    out->active_turns =
        s.get<int (*)(CvGame *)>("_ZN6CvGame20getNumGameTurnActiveEv")(&g);
    if (out->turn < 0 || out->slice < 0 || out->elapsed < 0 ||
        out->active != core.getActivePlayer())
      throw std::runtime_error("inconsistent loaded SDK time or active slot");
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    if (s.get<int (*)(CvMap *)>("_ZNK5CvMap8numPlotsEv")(&map) <= 0)
      throw std::runtime_error("no loaded SDK map");


    const int width =
        s.get<int (*)(const CvMap *)>("_ZNK5CvMap12getGridWidthEv")(&map);
    const int height =
        s.get<int (*)(const CvMap *)>("_ZNK5CvMap13getGridHeightEv")(&map);
    auto player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
        "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes");
    auto count =
        s.get<int (*)(const CvPlayer *)>("_ZNK8CvPlayer11getNumUnitsEv");
    auto first = s.get<CvUnit *(*)(const CvPlayer *, int *, bool)>(
        "_ZNK8CvPlayer9firstUnitEPib");
    auto next = s.get<CvUnit *(*)(const CvPlayer *, int *, bool)>(
        "_ZNK8CvPlayer8nextUnitEPib");
    auto lookup =
        s.get<CvUnit *(*)(const CvPlayer *, int)>("_ZNK8CvPlayer7getUnitEi");
    auto id = s.get<int (*)(const CvUnit *)>("_ZNK6CvUnit5getIDEv");
    auto owner =
        s.get<PlayerTypes (*)(const CvUnit *)>("_ZNK6CvUnit8getOwnerEv");
    auto group =
        s.get<CvSelectionGroup *(*)(const CvUnit *)>("_ZNK6CvUnit8getGroupEv");
    auto ux = s.units().x;
    auto uy = s.units().y;
    auto moves = s.get<int (*)(const CvUnit *)>("_ZNK6CvUnit9movesLeftEv");
    std::unique_ptr<x5_resumed_unit[]> local;
    const int slots =
        s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
    for (int i = 0; i < slots; ++i) {
      auto &p = player(static_cast<PlayerTypes>(i));
      int iter = 0, seen = 0;
      const int total = count(&p);
      if (total < 0)
        throw std::runtime_error("negative SDK unit count");
      if (i == out->active && total > 0) {
        local = std::make_unique<x5_resumed_unit[]>(total);
        out->local_count = total;
      }
      for (auto *u = first(&p, &iter, false); u; u = next(&p, &iter, false)) {
        const int key = id(u), x = ux(u), y = uy(u);
        if (++seen > total || owner(u) != i || lookup(&p, key) != u ||
            !group(u) || x < 0 || x >= width || y < 0 || y >= height)
          throw std::runtime_error("saved SDK unit has inconsistent owner, "
                                   "group, location or identity");
        if (i == out->active)
          local[seen - 1] = {key, x, y, moves(u)};
      }
      if (seen != total)
        throw std::runtime_error(
            "saved native unit iterator disagrees with player census");
    }
    out->local_units = local.release();
  });
}
