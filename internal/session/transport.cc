//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "transport.h"
#include "CvGameAI.h"
#include "CvDiploParameters.h"
#include "CvMessageData.h"
#include "CvPlayerAI.h"
#include <memory>



void x5_sp_send(uintptr_t token, void *module, void *base, CvMessageData *p) {
  std::unique_ptr<CvMessageData> owned(p);
  const int type =
      p ? int(x5info::symbol<GameMessageTypes (*)(const CvMessageData *)>(
              module, base, "_ZNK13CvMessageData7getTypeEv")(p))
        : -1;
  x5abi::HostCallback h;
  if (x5_go_keep_message_v2(token, p, type))
    owned.release();
}

extern "C" int x5_sp_execute(void *value, void *base, int execute,
                             x5_failure *f) {
  try {
    x5abi::SDKScope scope;
    std::unique_ptr<CvMessageData> owned(static_cast<CvMessageData *>(value));
    if (!owned)
      throw std::runtime_error("null SDK message");
    if (!x5abi::address_in_image(*reinterpret_cast<void **>(owned.get()), base))
      throw std::runtime_error(
          "local message does not belong to the active GameCore");
    if (execute)
      owned->Execute();
    return 1;
  } catch (const std::exception &e) {
    std::snprintf(f->text, sizeof(f->text), "%s", e.what());
  } catch (...) {
    std::snprintf(f->text, sizeof(f->text), "local SDK message failed");
  }
  return 0;
}

extern "C" int x5_sp_complete(void *mod, void *base, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    auto &game =
        s.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(s.gc);
    auto active = s.get<PlayerTypes (*)(const CvGame *)>(
        "_ZNK6CvGame15getActivePlayerEv")(&game);
    if (active == NO_PLAYER || s.get<bool (*)(const CvGame *)>(
                                   "_ZNK6CvGame17isGameMultiPlayerEv")(&game))
      throw std::runtime_error(
          "turn completion requires the local single-player seat");
    auto &player = s.get<CvPlayerAI &(*)(PlayerTypes)>(
        "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(active);
    if (!s.get<bool (*)(const CvPlayer *)>("_ZNK8CvPlayer12isTurnActiveEv")(
            &player))
      throw std::runtime_error("local seat does not own an active turn");


    s.get<void (*)(CvGame *, ControlTypes)>(
        "_ZN6CvGame9doControlE12ControlTypes")(&game, CONTROL_FORCEENDTURN);
  });
}



extern "C" int x5_receive_diplomacy_processed_v1(void *mod, void *base,
                                                int32_t player, x5_failure *f) {
  return x5world::run(mod, base, f, [&](const x5world::Session &s) {
    if (player < 0 || player >= s.playerCount())
      throw std::runtime_error("invalid diplomacy message player");
    auto &recipient = s.get<CvPlayerAI &(*)(PlayerTypes)>(
        "_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(player));
    std::unique_ptr<CvDiploParameters> front(
        s.get<CvDiploParameters *(*)(CvPlayer *)>(
            "_ZN8CvPlayer17popFrontDiplomacyEv")(&recipient));
  });
}
