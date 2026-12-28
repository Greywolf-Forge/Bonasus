//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "game_info.h"
#include "x5_init_core.inc"
#include "CvGameAI.h"

extern "C" int x5_game_pointer_v1(void *mod, void *base, int *out,
                                  x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    *out = s.get<CvGameAI *(*)(CvGlobals *)>("_ZN9CvGlobals14getGamePointerEv")(
               s.gc) != nullptr;
  });
}

namespace {
CvWString copyString(const x5_wide *p, size_t n) {
  CvWString value;
  if (n)
    value.assign(reinterpret_cast<const wchar_t *>(p), n);
  return value;
}
}
extern "C" int x5_apply_game_info_v1(void *mod, void *base,
                                     const x5_wide *name, size_t n,
                                     const x5_wide *encoded, size_t m,
                                     x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto set = s.get<void (*)(CvInitCore *, const CvWString &, bool)>(
        "_ZN10CvInitCore16setAdminPasswordERK9CvWStringb");
#if X5_SET_GAME_NAME_EXTERNAL


    auto gameName = s.get<void (*)(CvInitCore *, const CvWString &)>(
        "_ZN10CvInitCore11setGameNameERK9CvWString");
    gameName(&s.core(), copyString(name, n));
#else
    s.core().setGameName(copyString(name, n));
#endif
    set(&s.core(), copyString(encoded, m), false);
  });
}
