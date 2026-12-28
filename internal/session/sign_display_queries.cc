//go:build bts319 && linux && amd64 && cgo
#include "sign_display_queries.h"
#include "world_bridge.hpp"
#include "CvGameAI.h"
#include "CvPlayerAI.h"

extern "C" int x5_sign_active_player_v1(void* mod,void* base,int32_t* out,x5_failure* failure) {
    return x5world::run(mod,base,failure,[&](const x5world::Session& s) {
        auto& game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        *out=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
    });
}
extern "C" int x5_sign_player_team_v1(void* mod,void* base,int32_t id,int32_t* out,x5_failure* failure) {
    return x5world::run(mod,base,failure,[&](const x5world::Session& s) {
        if(id<0 || id>=s.playerCount()) throw std::runtime_error("Sign team getter requires an actual SDK player");
        auto& player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(id));
        *out=s.get<TeamTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer7getTeamEv")(&player);
    });
}
