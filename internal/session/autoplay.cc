//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "world_bridge.hpp"
#include "autoplay.h"
#include "CvGameAI.h"



extern "C" int x5_autoplay_v1(void *module, void *base, int32_t seat, int32_t turns,
                              int32_t *remaining, x5_failure *error) {
    return x5world::run(module,base,error,[&](const x5world::Session &s){
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        const auto active=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        if(seat<0||int32_t(active)!=seat)
            throw std::runtime_error("autoplay requires the active single-player seat");
#ifdef X5_HOST_TAG_AND
        if(turns>0)
            s.get<void(*)(CvGame*,PlayerTypes,int,bool)>("_ZN6CvGame13setAIAutoPlayE11PlayerTypesib")(&game,active,turns,false);
        *remaining=s.get<int(*)(CvGame*,PlayerTypes)>("_ZN6CvGame13getAIAutoPlayE11PlayerTypes")(&game,active);
#else
        const auto left=[&]{return s.get<int(*)(CvGame*)>("_ZN6CvGame13getAIAutoPlayEv")(&game);};
        const auto set=s.get<void(*)(CvGame*,int)>("_ZN6CvGame13setAIAutoPlayEi");
        if(turns>0){


            if(left()==turns)set(&game,turns+1);
            set(&game,turns);
        }
        *remaining=left();
#endif
    });
}
