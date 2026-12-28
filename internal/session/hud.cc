//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "hud.h"
#include "CvPlayerAI.h"
#include "native_text.hpp"
#include "hud_queries.h"
#include "CvGameAI.h"
#include "CvMap.h"
#include "CvTalkingHeadMessage.h"
#include <memory>
#include <cwchar>



extern "C" int x5_hud_plot_v1(void *mod, void *base, int x, int y,
                               x5_hud_target_point *out, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
    out->valid = s.get<bool (*)(const CvMap *, int, int)>(
        "_ZNK5CvMap6isPlotEii")(&map, x, y);
    if (!out->valid)
      return;
    out->duration = s.get<int (*)(CvGlobals *)>(
        "_ZN9CvGlobals21getEVENT_MESSAGE_TIMEEv")(s.gc);
    out->plotSize =
        s.get<float (*)(CvGlobals *)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc);
    out->y = s.get<float (*)(CvMap *, int)>("_ZN5CvMap13plotYToPointYEi")(&map, y);
    out->x = s.get<float (*)(CvMap *, int)>("_ZN5CvMap13plotXToPointXEi")(&map, x);
  });
}

namespace {
void deliver(uintptr_t token, x5_hud_message &notice) {
  x5abi::HostCallback host;
  x5_hud_show(token, &notice);
}
}
void x5_add_head(uintptr_t token, void *mod, void *base, PlayerTypes id,
                 bool force, int length, const CvWString &text,
                 const char *sound, InterfaceMessageTypes type,
                 const char *icon, ColorTypes color, int x, int y, bool off,
                 bool on, bool historyOnly, int questId) {
  x5world::Session s(mod, base);
  int slots =
      s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
  {
    x5abi::HostCallback host;
    if (!x5_hud_target(token, id, NO_PLAYER, slots, text.size(), historyOnly))
      return;
  }
  auto &game =
      s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
  int turn = s.get<int (*)(CvGame *)>("_ZN6CvGame11getGameTurnEv")(&game);
  auto active = s.get<PlayerTypes (*)(const CvGame *)>(
      "_ZNK6CvGame15getActivePlayerEv")(&game);
  auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
      "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(id);
  x5_hud_message notice{id,
                        force,
                        turn,
                        length,
                        type,
                        color,
                        x,
                        y,
                        off,
                        on,
                        reinterpret_cast<const x5_wide *>(text.data()),
                        text.size(),
                        sound,
                        icon};
  bool alive =
      s.get<bool (*)(const CvPlayer *)>("_ZNK8CvPlayer7isAliveEv")(&player);
  int actions;
  {
    x5abi::HostCallback host;
    actions = x5_hud_add(token, &notice, active, alive,
                         MESSAGE_TYPE_DISPLAY_ONLY, historyOnly);
  }
  if (actions & X5_HUD_ARCHIVE) {


    alignas(CvTalkingHeadMessage) std::byte buf[sizeof(CvTalkingHeadMessage)];
    auto *m = reinterpret_cast<CvTalkingHeadMessage *>(buf);
    auto drop = s.get<void (*)(CvTalkingHeadMessage *)>(
        "_ZN20CvTalkingHeadMessageD1Ev");
    s.get<void (*)(CvTalkingHeadMessage *, int, int, const wchar_t *,
                   const char *, InterfaceMessageTypes, const char *,
                   ColorTypes, int, int, bool, bool)>(
        "_ZN20CvTalkingHeadMessageC1EiiPKwPKc21InterfaceMessageTypesS3_"
        "10ColorTypesiibb")(m, turn, length, text.c_str(), sound, type, icon,
                            color, x, y, off, on);
    std::unique_ptr<CvTalkingHeadMessage, decltype(drop)> obj(m, drop);
    if (historyOnly && type == MESSAGE_TYPE_QUEST)
      s.get<void (*)(CvTalkingHeadMessage *, int)>(
          "_ZN20CvTalkingHeadMessage9setLengthEi")(m, questId);
    if (actions & X5_HUD_SHOWN)
      s.get<void (*)(CvTalkingHeadMessage *, bool)>(
          "_ZN20CvTalkingHeadMessage8setShownEb")(m, true);
    s.get<void (*)(CvPlayer *, const CvTalkingHeadMessage &)>(
        "_ZN8CvPlayer10addMessageERK20CvTalkingHeadMessage")(&player, *m);
    x5abi::HostCallback host;
    x5_hud_control(token, X5_HUD_DIRTY_LOG, id);
  }
}


void x5_add_log_head(uintptr_t token, void *mod, void *base, PlayerTypes id,
                     const CvWString &text, InterfaceMessageTypes type,
                     int questId) {
  if (id == NO_PLAYER)
    return;
  x5world::Session s(mod, base);
  int length = s.get<int (*)(CvGlobals *)>(
      "_ZN9CvGlobals21getEVENT_MESSAGE_TIMEEv")(s.gc);
  x5_add_head(token, mod, base, id, false, length, text, nullptr, type, nullptr,
              NO_COLOR, -1, -1, false, false, true, questId);
}
namespace {
x5_hud_message describeMessage(const x5world::Session &s, PlayerTypes recipient,
                               const CvTalkingHeadMessage &m) {
  auto read = [&](const char *name) {
    return s.get<int (*)(const CvTalkingHeadMessage *)>(name)(&m);
  };
  auto flag = [&](const char *name) {
    return s.get<bool (*)(const CvTalkingHeadMessage *)>(name)(&m);
  };
  auto str = [&](const char *name) {
    return s.get<const CvString &(*)(const CvTalkingHeadMessage *)>(name)(&m)
        .c_str();
  };
  auto text = s.get<const wchar_t *(*)(const CvTalkingHeadMessage *)>(
      "_ZNK20CvTalkingHeadMessage14getDescriptionEv")(&m);
  return {recipient,
          false,
          read("_ZNK20CvTalkingHeadMessage7getTurnEv"),
          read("_ZNK20CvTalkingHeadMessage9getLengthEv"),
          s.get<InterfaceMessageTypes (*)(const CvTalkingHeadMessage *)>(
              "_ZNK20CvTalkingHeadMessage14getMessageTypeEv")(&m),
          s.get<ColorTypes (*)(const CvTalkingHeadMessage *)>(
              "_ZNK20CvTalkingHeadMessage13getFlashColorEv")(&m),
          read("_ZNK20CvTalkingHeadMessage4getXEv"),
          read("_ZNK20CvTalkingHeadMessage4getYEv"),
          flag("_ZNK20CvTalkingHeadMessage18getOffScreenArrowsEv"),
          flag("_ZNK20CvTalkingHeadMessage17getOnScreenArrowsEv"),
          reinterpret_cast<const x5_wide *>(text),
          text ? std::wcslen(text) : 0,
          str("_ZNK20CvTalkingHeadMessage8getSoundEv"),
          str("_ZNK20CvTalkingHeadMessage7getIconEv")};
}
}
void x5_show_head(uintptr_t token, void *mod, void *base,
                  const CvTalkingHeadMessage &m) {
  x5world::Session s(mod, base);
  auto &g = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
  auto active = s.get<PlayerTypes (*)(const CvGame *)>(
      "_ZNK6CvGame15getActivePlayerEv")(&g);
  auto data = describeMessage(s, active, m);
  deliver(token, data);
}
extern "C" int x5_turn_log_v2(void *mod, void *base, int recipient,
                              x5_turn_log *v, x5_failure *err) {
  return x5world::run(mod, base, err, [&](const x5world::Session &s) {
    int slots =
        s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
    if (recipient < 0 || recipient >= slots)
      throw std::runtime_error("SDK log recipient outside player table");
    auto id = static_cast<PlayerTypes>(recipient);
    auto &p = s.get<CvPlayerAI &(*)(PlayerTypes)>(
        "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(id);
    const auto &fifo = s.get<const CvMessageQueue &(*)(const CvPlayer *)>(
        "_ZNK8CvPlayer15getGameMessagesB5cxx11Ev")(&p);
    auto rows = std::make_unique<x5_log_entry[]>(fifo.size());
    auto sender = s.get<PlayerTypes (*)(const CvTalkingHeadMessage *)>(
        "_ZNK20CvTalkingHeadMessage13getFromPlayerEv");
    auto target = s.get<ChatTargetTypes (*)(const CvTalkingHeadMessage *)>(
        "_ZNK20CvTalkingHeadMessage9getTargetEv");
    size_t n = 0;
    for (const auto &m : fifo)
      rows[n++] = {describeMessage(s, id, m), sender(&m), target(&m)};
    v->rows = rows.release();
    v->count = n;
  });
}
extern "C" void x5_release_turn_log(x5_log_entry *rows) { delete[] rows; }


extern "C" int x5_flash_contact(uintptr_t token,void* mod,void* base,int32_t who,x5_failure* f){
    return x5world::run(mod,base,f,[&](const x5world::Session& s){
        auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(who));
        auto name=s.get<const wchar_t*(*)(const CvPlayer*)>("_ZNK8CvPlayer10getNameKeyEv")(&player);
        auto text=x5text::notice(token,L"TXT_KEY_MISC_TRYING_TO_CONTACT",name);
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto active=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        int duration=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals21getEVENT_MESSAGE_TIMEEv")(s.gc);
        x5_add_head(token,mod,base,active,true,duration,text,"AS2D_CONTACT",MESSAGE_TYPE_DISPLAY_ONLY,nullptr,NO_COLOR,-1,-1,false,false);
    });
}
