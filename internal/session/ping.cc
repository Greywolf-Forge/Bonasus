//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "ping.h"
#include "native_text.hpp"
#include "CvGameAI.h"
#include "CvMap.h"
#include "CvMessageControl.h"
#include "CvPlayerAI.h"
#include "CvPlot.h"
#include "hud.h"

namespace {
CvGameAI &pingGame(const x5world::Session &s) {
  return s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
}
}
extern "C" int x5_send_ping_v1(void *mod, void *base, int x, int y,
                               x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto &messages = s.get<CvMessageControl &(*)()>(
        "_ZN16CvMessageControl11getInstanceEv")();
    s.get<void (*)(CvMessageControl *, int, int)>(
        "_ZN16CvMessageControl8sendPingEii")(&messages, x, y);
  });
}
extern "C" int x5_ping_target_v1(void *mod, void *base, int x, int y,
                                 int sender, void **plot, int *allowed,
                                 x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    auto *p = s.get<CvPlot *(*)(const CvMap *, int, int)>("_ZNK5CvMap4plotEii")(
        &map, x, y);
    *plot = p;
    *allowed = s.get<bool (*)(const CvGame *, CvPlot *, PlayerTypes)>(
        "_ZNK6CvGame9canDoPingEP6CvPlot11PlayerTypes")(&pingGame(s), p,
                                                       PlayerTypes(sender));
  });
}
extern "C" int x5_ping_point_v1(void *mod, void *base, void *plot, float *out,
                                x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto pt = s.get<NiPoint3 (*)(const CvPlot *)>("_ZNK6CvPlot8getPointEv")(
        static_cast<CvPlot *>(plot));
    out[0] = pt.x;
    out[1] = pt.y;
    out[2] = pt.z;
  });
}
extern "C" int x5_ping_notice_v1(uintptr_t token, void *mod, void *base, int x,
                                 int y, int sender, const char *icon,
                                 const char *sound, int force, int type,
                                 int off, int on, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
        "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(sender));
    auto name = s.get<const wchar_t *(*)(const CvPlayer *)>(
        "_ZNK8CvPlayer10getNameKeyEv")(&player);
    auto text = x5text::notice(token, L"TXT_KEY_PING_RECEIVED", name);
    auto pc = s.get<PlayerColorTypes (*)(const CvPlayer *)>(
        "_ZNK8CvPlayer14getPlayerColorEv")(&player);
    auto &palette =
        s.get<CvPlayerColorInfo &(*)(CvGlobals *, PlayerColorTypes)>(
            "_ZN9CvGlobals18getPlayerColorInfoE16PlayerColorTypes")(s.gc, pc);
    auto color = s.get<int (*)(const CvPlayerColorInfo *)>(
        "_ZNK17CvPlayerColorInfo19getColorTypePrimaryEv")(&palette);
    int duration = s.get<int (*)(CvGlobals *)>(
        "_ZN9CvGlobals21getEVENT_MESSAGE_TIMEEv")(s.gc);
    auto active = s.get<PlayerTypes (*)(const CvGame *)>(
        "_ZNK6CvGame15getActivePlayerEv")(&pingGame(s));
    x5_add_head(token, mod, base, active, force != 0, duration, text, sound,
                InterfaceMessageTypes(type), icon, ColorTypes(color), x, y,
                off != 0, on != 0);
  });
}
