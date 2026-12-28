//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "city_selection.h"
#include "CvCity.h"
#include "CvMap.h"
#include "CvPlot.h"
#include "CvGameAI.h"
#include "CvDLLUtilityIFaceBase.h"
#include "CvDLLInterfaceIFaceBase.h"

extern "C" int x5_city_sdk_v1(void *mod,void *base,int op,x5_city_ref *ref,int flag,x5_failure *err) {
    return x5world::run(mod,base,err,[&](const x5world::Session &s) {
        auto *city=static_cast<CvCity*>(ref->ptr);
        switch(op){
        case X5_CS_LOOKUP:
            ref->ptr=s.get<CvCity*(*)(IDInfo)>("_Z7getCity6IDInfo")(IDInfo(PlayerTypes(ref->owner),ref->id));
            return;
        case X5_CS_IDENTIFY:{
            if(!city)throw std::runtime_error("missing city in selection");
            auto id=s.get<IDInfo(*)(const CvCity*)>("_ZNK6CvCity9getIDInfoEv")(city);
            ref->owner=id.eOwner;
            ref->id=id.iID;
            return;}
        case X5_CS_MARK:
            if(city)s.get<void(*)(CvCity*,bool)>("_ZN6CvCity12setInfoDirtyEb")(city,true);
            return;
        case X5_CS_UPDATE:
            if(city)s.get<void(*)(CvCity*,bool)>("_ZN6CvCity18updateSelectedCityEb")(city,flag!=0);
            return;
        case X5_CS_SYMBOLS:{
            auto &map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
            s.get<void(*)(CvMap*)>("_ZN5CvMap22updateSymbolVisibilityEv")(&map);
            return;}
        case X5_CS_LOOK:{
            auto *utility=s.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
            auto *iface=utility->getInterfaceIFace();
            const bool release=!iface->isCityScreenUp() && iface->isDiploOrPopupWaiting();
            iface->lookAtSelectionPlot(release);
            return;}
        default:throw std::runtime_error("unknown city selection operation");
        }
    });
}
extern "C" int x5_camera_city_settings_v1(void *mod,void *base,x5_camera_city_settings *out,x5_failure *err) {
    return x5world::run(mod,base,err,[&](const x5world::Session &s) {
        auto define=s.floatDefines();
        out->no_pitch=s.get<int(*)(const CvGlobals*,const char*)>("_ZNK9CvGlobals12getDefineINTEPKc")(s.gc,"CAMERA_CITY_NO_PITCH")!=0;
        out->distance=define("CAMERA_CITY_ZOOM_IN_DISTANCE");
        out->turn=std::clamp(define("CAMERA_CITY_TURN"),-1.0f,1.0f);
    });
}



extern "C" int x5_city_look_at_v1(void *mod,void *base,float x,float y,
                                  x5_city_ref *out,x5_failure *err) {
    return x5world::run(mod,base,err,[&](const x5world::Session &s) {
        out->ptr=nullptr;
        auto &map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
        auto *plot=s.get<CvPlot*(*)(CvMap*,float,float)>("_ZN5CvMap11pointToPlotEff")(&map,x,y);
        if(!plot)return;
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        const auto active=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        const auto coords=s.plots();
        const int plotY=coords.y(plot);
        const int plotX=coords.x(plot);
        auto &currentMap=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
        using FindCity=CvCity*(*)(CvMap*,int,int,PlayerTypes,TeamTypes,bool,bool,TeamTypes,DirectionTypes,CvCity*);
        out->ptr=s.get<FindCity>("_ZN5CvMap8findCityEii11PlayerTypes9TeamTypesbbS1_14DirectionTypesP6CvCity")(
            &currentMap,plotX,plotY,active,NO_TEAM,false,false,NO_TEAM,NO_DIRECTION,nullptr);
    });
}
