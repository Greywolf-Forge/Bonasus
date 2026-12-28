//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "cursor.h"
#include "CvGameAI.h"
extern "C" int x5_cursor_v1(void *module, void *base, const char *type,
                            int mode, x5_cursor_art *out, x5_failure *f) {
  return x5world::run(module, base, f, [&](const x5world::Session &s) {
    auto &modes =
        s.infos<CvInterfaceModeInfo>("_ZN9CvGlobals20getInterfaceModeInfoEv");
    if (!type && modes.empty())
      type = "CURSOR_BUSY";
    if (type) {
      out->index = s.get<int (*)(const CvGlobals *, const char *, bool)>(
          "_ZNK9CvGlobals20getInfoTypeForStringEPKcb")(s.gc, type, false);
    } else {
      if (mode < 0 || size_t(mode) >= modes.size() || !modes[mode])
        throw std::runtime_error("cursor requires a live interface mode");
      out->index = s.get<int (*)(const CvInterfaceModeInfo *)>(
          "_ZNK19CvInterfaceModeInfo14getCursorIndexEv")(modes[mode]);
    }
    if (out->index == -1)
      return;
    auto &art = s.infos<CvCursorInfo>("_ZN9CvGlobals13getCursorInfoEv");
    if (art.empty()) {
      out->index = -1;
      return;
    }
    if (out->index < 0 || size_t(out->index) >= art.size() || !art[out->index])
      throw std::runtime_error(
          "interface cursor outside active SDK cursor catalog");
    out->type = s.get<const char *(*)(const CvInfoBase *)>(
        "_ZNK10CvInfoBase7getTypeEv")(art[out->index]);
    out->path = s.get<const char *(*)(CvCursorInfo *)>(
        "_ZN12CvCursorInfo7getPathEv")(art[out->index]);
  });
}
extern "C" int x5_cursor_turn_v1(void *mod, void *base, int *active, int *over,
                                 int *between, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto &game =
        s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    *active = s.get<int (*)(const CvGame *)>(
        "_ZNK6CvGame27countNumHumanGameTurnActiveEv")(&game);
    *over = s.get<GameStateTypes (*)(const CvGame *)>(
                "_ZNK6CvGame12getGameStateEv")(&game) == GAMESTATE_OVER;
    *between = s.get<bool (*)(const CvGame *)>(
        "_ZNK6CvGame22getHotPbemBetweenTurnsEv")(&game);
  });
}
