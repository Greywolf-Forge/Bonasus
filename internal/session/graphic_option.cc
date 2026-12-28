//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "graphic_option.h"
#include "CvGameAI.h"


extern "C" int x5_option_update_glow(void *module, void *base, x5_failure *failure) {
    return x5world::run(module, base, failure, [](const x5world::Session &sdk) {
        auto &game = sdk.get<CvGameAI &(*)(CvGlobals *)>("_ZN9CvGlobals7getGameEv")(sdk.gc);
        sdk.get<void (*)(CvGame *)>("_ZN6CvGame19updateUnitEnemyGlowEv")(&game);
    });
}
