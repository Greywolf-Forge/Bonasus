//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "CvGameAI.h"
#include "cadence.h"
extern "C" uint32_t x5_game_milliseconds(void){return timeGetTime();}
extern "C" int x5_can_advance(void* mod,void* base,int* allowed,x5_failure* e){
    return x5world::run(mod,base,e,[&](const x5world::Session& s){
       auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
       auto paused=s.get<bool(*)(const CvGame*)>("_ZNK6CvGame8isPausedEv")(&game);
       auto state=s.get<GameStateTypes(*)(const CvGame*)>("_ZNK6CvGame12getGameStateEv")(&game);
       *allowed=!paused&&state!=GAMESTATE_OVER;
    });
}
