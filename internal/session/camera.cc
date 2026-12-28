//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "camera.h"
#include "turn_entry.h"
#include "CvPlot.h"
#include "CvInfoWater.h"
#include "CvCity.h"
#include "CvUnit.h"
#include "CvGameAI.h"
#include "CvPlayerAI.h"
#include "CvMap.h"
#include "CvDLLUtilityIFaceBase.h"
#include "CvDLLInterfaceIFaceBase.h"

extern "C" int x5_camera_overlay_v1(void *mod,void *base,int index,x5_camera_overlay *out,x5_failure *err) {
    return x5world::run(mod,base,err,[&](const x5world::Session &s) {
        out->count=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals24getNumCameraOverlayInfosEv")(s.gc);
        if(index==-1)return;
        if(index<0 || index>=out->count)throw std::runtime_error("camera overlay index outside SDK catalog");
        auto &row=s.get<CvCameraOverlayInfo&(*)(CvGlobals*,int)>("_ZN9CvGlobals20getCameraOverlayInfoEi")(s.gc,index);
        out->visible=s.get<bool(*)(const CvCameraOverlayInfo*)>("_ZNK19CvCameraOverlayInfo9isVisibleEv")(&row);
        if(!out->visible)return;
        out->texture=s.get<const char*(*)(const CvCameraOverlayInfo*)>("_ZNK19CvCameraOverlayInfo14getBaseTextureEv")(&row);
        out->blend=s.get<CameraOverlayTypes(*)(const CvCameraOverlayInfo*)>("_ZNK19CvCameraOverlayInfo20getCameraOverlayTypeEv")(&row);
    });
}

extern "C" int x5_camera_map_v1(void *mod, void *base, int team, x5_camera_map_settings *out, x5_failure *err) {
    return x5world::run(mod,base,err,[&](const x5world::Session &s) {
        if (team < 0) throw std::runtime_error("ordinary camera requires an observing team");
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        bool stars=false, round=false;
        s.get<void(*)(CvGame*,TeamTypes,bool&,bool&)>("_ZN6CvGame35getGlobeviewConfigurationParametersE9TeamTypesRbS1_")(&game,static_cast<TeamTypes>(team),stars,round);
        out->round=round;
        out->plot_size=s.get<float(*)(CvGlobals*)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc);
        out->force_smallest=s.get<int(*)(const CvGlobals*,const char*)>("_ZNK9CvGlobals12getDefineINTEPKc")(s.gc,"CAMERA_FORCE_TO_SMALLEST_MAX_DISTANCE");
    });
}



void x5_look_at_selection(uintptr_t owner,void *mod,void *base,CvPlot *plot,bool release) {
    if (!plot || release) {
        x5abi::HostCallback host;
        x5_camera_target(owner,0,0,0,0,0,0,0,0,0,0);
        return;
    }
    x5world::Session s(mod,base);
    const int x=s.plots().x(plot);
    const int y=s.plots().y(plot);
    const auto p=s.get<NiPoint3(*)(const CvPlot*)>("_ZNK6CvPlot8getPointEv")(plot);
    const float scale=s.get<float(*)(CvGlobals*)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc);
    const float maximum=s.floatDefine("CAMERA_MAX_TRAVEL_DISTANCE");
    auto *utility=s.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
    auto *iface=utility->getInterfaceIFace();
    if(iface->isCombatFocus())iface->setCombatFocus(false);
    const bool cityMode=iface->isCityScreenUp();
    x5abi::HostCallback host;
    x5_camera_target(owner,1,cityMode,1,x,y,p.x,p.y,p.z,scale,maximum);
}

namespace {
bool selectionAllowed(CvDLLUtilityIFaceBase *dll, CvDLLInterfaceIFaceBase *iface,PlayerTypes active) {
    return active!=NO_PLAYER && !iface->isFocused() && !iface->isCitySelection() &&
           !iface->isDiploOrPopupWaiting() && !dll->GetWorldBuilderMode();
}
}



extern "C" int x5_selection_cycle_v1(void *mod,void *base,int *admitted,x5_failure *err) {
    return x5world::run(mod,base,err,[&](const x5world::Session &s) {
        auto *dll=s.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
        auto *iface=dll->getInterfaceIFace();
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto activePlayer=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv");
        *admitted=selectionAllowed(dll,iface,activePlayer(&game));
        if(!*admitted)return;
        if(iface->getCycleSelectionCounter()<=0) {
            s.get<void(*)(CvGame*)>("_ZN6CvGame17updateTestEndTurnEv")(&game);
            return;
        }
        iface->changeCycleSelectionCounter(-1);
        if(iface->getCycleSelectionCounter()!=0)return;
        s.get<void(*)(CvGame*)>("_ZN6CvGame19updateSelectionListEv")(&game);
        if(iface->getHeadSelectedUnit())return;
        const auto active=activePlayer(&game);
        if(active==NO_PLAYER)return;
        auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(active);
        if(s.get<bool(*)(const CvPlayer*)>("_ZNK8CvPlayer11hasBusyUnitEv")(&player))
            iface->setCycleSelectionCounter(1);
    });
}




extern "C" int x5_selection_camera_dirty_v1(void *mod,void *base,x5_failure *err) {
    return x5world::run(mod,base,err,[&](const x5world::Session &s) {
        auto *dll=s.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
        auto *iface=dll->getInterfaceIFace();
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto active=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        if(active==NO_PLAYER)return;
        auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(active);
        if(!s.get<bool(*)(const CvPlayer*)>("_ZNK8CvPlayer12isTurnActiveEv")(&player)) return;
        iface->lookAtSelectionPlot(false);
        iface->setDirty(SelectionCamera_DIRTY_BIT,false);
    });
}



bool x5_city_offset(void *mod,void *base,int id,NiPoint3 &point) {
    x5world::Session s(mod,base);
    auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
    auto active=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
    if(active==NO_PLAYER)return false;
    auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(active);
    auto *city=s.get<CvCity*(*)(const CvPlayer*,int)>("_ZNK8CvPlayer7getCityEi")(&player,id);
    if(!city)return false;
    const int y=s.get<int(*)(const CvCity*)>("_ZNK6CvCity4getYEv")(city);
    const int x=s.get<int(*)(const CvCity*)>("_ZNK6CvCity4getXEv")(city);
    const int dy=s.get<int*(*)(CvGlobals*)>("_ZN9CvGlobals17getPlotDirectionYEv")(s.gc)[DIRECTION_EAST];
    const int dx=s.get<int*(*)(CvGlobals*)>("_ZN9CvGlobals17getPlotDirectionXEv")(s.gc)[DIRECTION_EAST];
    auto &map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
    auto *plot=s.get<CvPlot*(*)(const CvMap*,int,int)>("_ZNK5CvMap4plotEii")(&map,x+dx,y+dy);
    if(!plot)plot=s.get<CvPlot*(*)(const CvCity*)>("_ZNK6CvCity4plotEv")(city);
    if(!plot)throw std::runtime_error("live city has no camera plot");
    point=s.get<NiPoint3(*)(const CvPlot*)>("_ZNK6CvPlot8getPointEv")(plot);
    return true;
}



void x5_center_unit_camera(uintptr_t owner,void *mod,void *base,CvUnit *unit) {
    if (!unit) throw std::runtime_error("centerCamera requires a live unit");
    x5world::Session s(mod,base);
    auto *plot=s.get<CvPlot*(*)(const CvUnit*)>("_ZNK6CvUnit4plotEv")(unit);
    if (!plot) throw std::runtime_error("centerCamera unit has no plot");
    const auto point=s.get<NiPoint3(*)(const CvPlot*)>("_ZNK6CvPlot8getPointEv")(plot);
    x5_look_at_point(owner,mod,base,point,false);
}



extern "C" int x5_focus_starting_capital_v1(uintptr_t owner,void *mod,void *base,x5_failure *failure) {
    return x5world::run(mod,base,failure,[&](const x5world::Session &s) {
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        const auto active=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        if(active==NO_PLAYER)return;
        auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(active);
        auto *city=s.get<CvCity*(*)(const CvPlayer*)>("_ZNK8CvPlayer14getCapitalCityEv")(&player);
        if(!city)return;
        auto *plot=s.get<CvPlot*(*)(const CvCity*)>("_ZNK6CvCity4plotEv")(city);
        const auto point=s.get<NiPoint3(*)(const CvPlot*)>("_ZNK6CvPlot8getPointEv")(plot);
        x5_look_at_point(owner,mod,base,point,false);
    });
}




extern "C" int x5_city_focus_v1(void *mod,void *base,int id,x5_city_focus *out,x5_failure *err) {
    return x5world::run(mod,base,err,[&](const x5world::Session &prefix) {


        (void)prefix.get<CvInterface&(*)(CvGlobals*)>("_ZN9CvGlobals12getInterfaceEv")(prefix.gc);
        const x5world::Session s(mod,base);
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto owner=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        if (owner==NO_PLAYER) throw std::runtime_error("city camera lookup requires an active player");
        auto &player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(owner);
        auto *city=s.get<CvCity*(*)(const CvPlayer*,int)>("_ZNK8CvPlayer7getCityEi")(&player,id);
        if (!city || !city->getEntity()) return;
        *out={city->getEntity(),owner,id,CAMERALOOKAT_SHRINE_ZOOM_IN};
    });
}
