//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "movement.h"
#include "CvGameAI.h"
#include "CvMap.h"
#include "CvPlayerAI.h"
#include "CvSelectionGroup.h"
#include "CvUnit.h"

extern "C" int x5_selection_move_v1(void *mod,void *base,int op,int32_t owner,int32_t id,int32_t x,int32_t y,
                                    int modifiers,x5_move_observation *out,x5_failure *f){
    return x5world::run(mod,base,f,[&](const x5world::Session& s){
        if(owner<0 || owner>=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc) || id<0)
            throw std::runtime_error("invalid selected unit identity");
        auto *unit=s.get<CvUnit*(*)(IDInfo)>("_Z7getUnit6IDInfo")(IDInfo(PlayerTypes(owner),id));
        if(!unit){if(op==X5_MOVE_READ)return;throw std::runtime_error("selected unit has retired");}
        out->present=1;
        out->x=s.units().x(unit);
        out->y=s.units().y(unit);
        out->remaining=s.get<int(*)(const CvUnit*)>("_ZNK6CvUnit9movesLeftEv")(unit);
        if(op==X5_MOVE_READ)return;
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        if(s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game)!=owner)
            throw std::runtime_error("selection is outside the active perspective");
        auto &map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
        if(x<0 || y<0 || x>=s.get<int(*)(const CvMap*)>("_ZNK5CvMap12getGridWidthEv")(&map) ||
           y>=s.get<int(*)(const CvMap*)>("_ZNK5CvMap13getGridHeightEv")(&map))
            throw std::runtime_error("selected plot is outside the active map");
        auto *dst=s.get<CvPlot*(*)(const CvMap*,int,int)>("_ZNK5CvMap4plotEii")(&map,x,y);
        if(!dst)throw std::runtime_error("invalid move destination");
        if(op==X5_MOVE_PATH){
            auto *group=s.get<CvSelectionGroup*(*)(const CvUnit*)>("_ZNK6CvUnit8getGroupEv")(unit);
            auto *src=s.get<CvPlot*(*)(const CvUnit*)>("_ZNK6CvUnit4plotEv")(unit);
            if(!group || !src)throw std::runtime_error("selected unit has no group or plot");
#ifdef X5_AND1091

            out->found=s.get<bool(*)(const CvSelectionGroup*,const CvPlot*,const CvPlot*,int,bool,int*,int,int)>(
                 "_ZNK16CvSelectionGroup12generatePathEPK6CvPlotS2_ibPiii")(group,src,dst,0,false,&out->turns,MAX_INT,-1);
#else
            out->found=s.get<bool(*)(const CvSelectionGroup*,const CvPlot*,const CvPlot*,int,bool,int*)>(
                 "_ZNK16CvSelectionGroup12generatePathEPK6CvPlotS2_ibPi")(group,src,dst,0,false,&out->turns);
#endif
            return;
        }
        if(op!=X5_MOVE_ORDER)throw std::runtime_error("invalid selection operation");
        const auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(PlayerTypes(owner));
        if(!s.get<bool(*)(const CvPlayer*)>("_ZNK8CvPlayer12isTurnActiveEv")(&player))
            throw std::runtime_error("local player does not own an active turn");
        s.get<void(*)(const CvGame*,CvPlot*,bool,bool,bool)>("_ZNK6CvGame17selectionListMoveEP6CvPlotbbb")(
            &game,dst,(modifiers&1)!=0,(modifiers&2)!=0,(modifiers&4)!=0);
    });
}
