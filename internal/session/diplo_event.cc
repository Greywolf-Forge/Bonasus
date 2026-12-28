//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "CvPlayerAI.h"
#include "bridge.h"

extern "C" int x5_receive_diplo_event_v1(void *mod, void *base, int32_t active,
                                         int32_t other, int32_t event,
                                         int32_t first, int32_t second,
                                         x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {

    if (event < 0 || event >= NUM_DIPLOEVENT_TYPES)
      throw std::runtime_error("invalid SDK diplomacy event");
    if (event == DIPLOEVENT_TARGET_CITY &&
        (first < 0 || first >= s.playerCount()))
      throw std::runtime_error("invalid SDK city owner");
    if ((event == DIPLOEVENT_JOIN_WAR || event == DIPLOEVENT_STOP_TRADING) &&
        (first < 0 || first >= s.get<int (*)(CvGlobals *)>(
                                   "_ZN9CvGlobals12getMAX_TEAMSEv")(s.gc)))
      throw std::runtime_error("invalid SDK diplomacy team");
    if (event == DIPLOEVENT_RESEARCH_TECH &&
        (first < 0 || first >= s.get<int (*)(CvGlobals *)>(
                                   "_ZN9CvGlobals15getNumTechInfosEv")(s.gc)))
      throw std::runtime_error("invalid SDK research technology");
    auto &recipient = s.get<CvPlayerAI &(*)(PlayerTypes)>(
        "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(other));
    s.get<void (*)(CvPlayer *, DiploEventTypes, PlayerTypes, int, int)>(
        "_ZN8CvPlayer16handleDiploEventE15DiploEventTypes11PlayerTypesii")(
        &recipient, DiploEventTypes(event), PlayerTypes(active), first, second);
  });
}
