//go:build bts319 && linux && amd64 && cgo

#include "signs.h"
#include "world_bridge.hpp"
#include "CvMap.h"
#include "CvGameAI.h"
#include "CvPlayerAI.h"
#include <cwchar>

extern "C" int x5_sign_plot_v1(void* mod,void* base,int32_t x,int32_t y,
                               int32_t* canonicalX,int32_t* canonicalY,x5_failure* f) {
    return x5world::run(mod,base,f,[&](const x5world::Session& s) {
        auto& map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
        auto* plot=s.get<CvPlot*(*)(const CvMap*,int,int)>("_ZNK5CvMap4plotEii")(&map,x,y);
        if(!plot)throw std::runtime_error("Sign has no plot in the current SDK map");
        const auto coordinates=s.plots();
        *canonicalX=coordinates.x(plot);*canonicalY=coordinates.y(plot);
    });
}

extern "C" int x5_sign_teams_v1(void* mod,void* base,int32_t owner,
                               int32_t* ownerTeam,int32_t* activeTeam,x5_failure* f) {
    return x5world::run(mod,base,f,[&](const x5world::Session& s) {
        auto& game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto active=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        const int count=s.playerCount();
        if(owner<0 || owner>=count || active<0 || active>=count)
            throw std::runtime_error("Landmark blocker requires valid SDK players");
        const auto player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes");
        const auto team=s.get<TeamTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer7getTeamEv");
        *ownerTeam=team(&player(PlayerTypes(owner)));*activeTeam=team(&player(active));
    });
}

void x5_sign_landmark(uintptr_t token,void* mod,void* base,CvPlot* plot,const wchar_t* caption) {
    if(!plot)throw std::runtime_error("SDK Landmark has an empty plot");
    const auto coordinates=x5world::Session(mod,base).plots();
    const auto x=coordinates.x(plot),y=coordinates.y(plot);
    const auto count=caption?std::wcslen(caption):0;
    x5abi::HostCallback host;
    if(!x5_engine_sign_landmark(token,x,y,reinterpret_cast<x5_wide*>(const_cast<wchar_t*>(caption)),count))
        throw std::runtime_error("SDK Landmark submission failed");
}
