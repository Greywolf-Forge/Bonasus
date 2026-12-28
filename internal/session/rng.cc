//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "rng.h"
#include "CvGameAI.h"
#include "CvRandom.h"

extern "C" int x5_read_rng_v1(void *module,void *base,uint32_t *map,uint32_t *sync,x5_failure *error) {
    return x5world::run(module,base,error,[&](const x5world::Session &s){
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto seed=s.get<decltype(std::declval<CvRandom&>().getSeed())(*)(CvRandom*)>("_ZN8CvRandom7getSeedEv");
        *map=seed(&s.get<CvRandom&(*)(CvGame*)>("_ZN6CvGame10getMapRandEv")(&game));
        *sync=seed(&s.get<CvRandom&(*)(CvGame*)>("_ZN6CvGame12getSorenRandEv")(&game));
    });
}
