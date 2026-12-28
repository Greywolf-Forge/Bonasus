//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "pause.h"
#include "native_text.hpp"
#include "CvGameAI.h"
#include "CvPlayerAI.h"
#include "hud.h"

namespace {
CvGameAI &pauseGame(const x5world::Session &s) {
  return s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
}
}
extern "C" int x5_paused_v1(void *mod, void *base, int *out, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    *out = s.get<bool (*)(const CvGame *)>("_ZNK6CvGame8isPausedEv")(
        &pauseGame(s));
  });
}
extern "C" int x5_pbem_v1(void *mod, void *base, int *out, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    *out =
        s.get<bool (*)(const CvGame *)>("_ZNK6CvGame6isPbemEv")(&pauseGame(s));
  });
}
extern "C" int x5_set_pause_v1(void *mod, void *base, int32_t who,
                               x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    s.get<void (*)(CvGame *, PlayerTypes)>(
        "_ZN6CvGame14setPausePlayerE11PlayerTypes")(&pauseGame(s),
                                                    PlayerTypes(who));
  });
}
extern "C" int x5_resume_notice_v1(uintptr_t token, void *mod, void *base,
                                   int32_t who, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
        "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(who));
    auto name = s.get<const wchar_t *(*)(const CvPlayer *, unsigned)>(
        "_ZNK8CvPlayer7getNameEj")(&player, 0);
    auto text = x5text::notice(token, L"TXT_KEY_SYSTEM_GAME_RESUMED", name);
    auto active = s.get<PlayerTypes (*)(const CvGame *)>(
        "_ZNK6CvGame15getActivePlayerEv")(&pauseGame(s));
    int duration = s.get<int (*)(CvGlobals *)>(
        "_ZN9CvGlobals21getEVENT_MESSAGE_TIMEEv")(s.gc);
    x5_add_head(token, mod, base, active, true, duration, text, "",
                MESSAGE_TYPE_DISPLAY_ONLY, nullptr, NO_COLOR, -1, -1, false,
                false);
  });
}
