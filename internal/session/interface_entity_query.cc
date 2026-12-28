//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "world_bridge.hpp"
#include "interface_entity_query.h"
#include "CvGameAI.h"
#include "CvPlayerAI.h"
#include "CvUnit.h"
#include "CvInfos.h"

extern "C" int x5_entity_pick_debug(void *mod, void *base, int32_t *out, x5_failure *error) {
    return x5world::run(mod, base, error, [&](const x5world::Session &s) {
        auto &game = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
        *out = s.get<bool (*)(const CvGame *)>("_ZNK6CvGame11isDebugModeEv")(&game);
    });
}



extern "C" int x5_entity_pick_unit_allowed(void *mod, void *base, x5_unit_query_owner owner,
                                          int32_t *out, x5_failure *error) {
    return x5world::run(mod, base, error, [&](const x5world::Session &s) {
        if (owner.player < 0 || owner.player >= s.playerCount() || owner.unit < 0 || !owner.sdk)
            throw std::runtime_error("entity pick lacks its full SDK Unit identity");
        auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(owner.player));
        auto *unit = s.get<CvUnit *(*)(const CvPlayer *, int)>("_ZNK8CvPlayer7getUnitEi")(&player, owner.unit);
        if (!unit || reinterpret_cast<uintptr_t>(unit) != owner.sdk)
            throw std::runtime_error("entity pick reached a different SDK Unit allocation");
        auto &game = s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
        const auto active = s.get<PlayerTypes (*)(const CvGame *)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        const auto visual = s.get<PlayerTypes (*)(const CvUnit *, TeamTypes)>("_ZNK6CvUnit14getVisualOwnerE9TeamTypes")(unit, NO_TEAM);
        *out = active == visual;
    });
}



extern "C" int x5_interface_pointer_right_menu(void *mod, void *base, int32_t *out, x5_failure *error) {
 return x5world::run(mod,base,error,[&](const x5world::Session &s){
  auto &game=s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
  const auto active=s.get<PlayerTypes (*)(const CvGame *)>("_ZNK6CvGame15getActivePlayerEv")(&game);
  if(active<0 || active>=s.playerCount()) throw std::runtime_error("pointer query has no active player");
  auto &player=s.get<CvPlayerAI &(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(active);
  *out=s.get<bool (*)(const CvPlayer *,PlayerOptionTypes)>("_ZNK8CvPlayer8isOptionE17PlayerOptionTypes")(&player,PLAYEROPTION_RIGHT_CLICK_MENU);
 });
}


extern "C" int x5_interface_pointer_goto_mode(void *mod,void *base,int32_t mode,int32_t *out,x5_failure *error){
 return x5world::run(mod,base,error,[&](const x5world::Session &s){
  auto &rows=s.infos<CvInterfaceModeInfo>("_ZN9CvGlobals20getInterfaceModeInfoEv");
  if(mode<0 || size_t(mode)>=rows.size() || !rows[mode]) throw std::runtime_error("pointer mode is outside the SDK catalog");
  *out=s.get<bool (*)(const CvInterfaceModeInfo *)>("_ZNK19CvInterfaceModeInfo11getGotoPlotEv")(rows[mode]);
 });
}
