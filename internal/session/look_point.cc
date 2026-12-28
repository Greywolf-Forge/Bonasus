//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "camera.h"
#include "CvMap.h"
#include "CvPlot.h"
#include "CvDLLUtilityIFaceBase.h"
#include "CvDLLInterfaceIFaceBase.h"


CvPlot* x5_current_look_at_plot(uintptr_t owner,void *mod,void *base) {
    {
        x5world::Session prefix(mod,base);
        (void)prefix.get<CvInterface &(*)(CvGlobals*)>("_ZN9CvGlobals12getInterfaceEv")(prefix.gc);
    }
    float x=0,y=0;
    int ready;
    {
        x5abi::HostCallback host;
        ready=x5_current_camera_xy(owner,&x,&y);
    }
    if(ready<0) throw std::runtime_error("unavailable physical Main target");
    if(!ready) return nullptr;
    x5world::Session s(mod,base);
    auto &map=s.get<CvMap &(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
    return s.get<CvPlot *(*)(CvMap*,float,float)>("_ZN5CvMap11pointToPlotEff")(&map,x,y);
}



void x5_look_at_point(uintptr_t owner,void *mod,void *base,NiPoint3 point,bool immediate,const NiPoint3 *direction,bool zoom) {
    x5world::Session s(mod,base);
    auto &map=s.get<CvMap &(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
    auto *plot=s.get<CvPlot *(*)(CvMap*,float,float)>("_ZN5CvMap11pointToPlotEff")(&map,point.x,point.y);
    const auto xy = s.plots();
    const int x=plot?xy.x(plot):-1,y=plot?xy.y(plot):-1;
    const float scale=s.get<float(*)(CvGlobals*)>("_ZN9CvGlobals12getPLOT_SIZEEv")(s.gc);
    const float travel=immediate?0.0f:s.floatDefine("CAMERA_MAX_TRAVEL_DISTANCE");
    x5abi::HostCallback host;
    if(direction)
        x5_camera_battle_target(owner,x,y,point.x,point.y,point.z,scale,travel,const_cast<NiPoint3*>(direction),zoom);
    else
        x5_camera_target(owner,1,immediate?CAMERALOOKAT_IMMEDIATE:CAMERALOOKAT_NORMAL,0,x,y,point.x,point.y,point.z,scale,travel);
}

extern "C" int x5_minimap_look_at(uintptr_t owner,void *mod,void *base,float x,float y,float z,int immediate,x5_failure *err) {
    return x5world::run(mod,base,err,[&](const x5world::Session&s){
        auto *dll=s.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
        auto *iface=dll->getInterfaceIFace();
        if (iface->isCombatFocus()) iface->setCombatFocus(false);
        if (iface->isCityScreenUp()) iface->clearSelectedCities();
        NiPoint3 point;
        point.x=x; point.y=y; point.z=z;
        x5_look_at_point(owner,mod,base,point,immediate!=0);
    });
}

extern "C" int x5_camera_direction_fields_v1(void *borrowed, x5_camera_direction *out) {
    if (!borrowed || !out) return 0;
    const auto *direction = static_cast<const NiPoint3 *>(borrowed);
    out->x = direction->x;
    out->y = direction->y;
    out->z = direction->z;
    return 1;
}

extern "C" int x5_camera_num_directions_v1(void *mod, void *base, int *out, x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &s) {
        if (!out) throw std::runtime_error("missing camera direction count output");
        *out = s.get<int (*)(const CvGlobals *)>("_ZNK9CvGlobals16getNumDirectionsEv")(s.gc);
    });
}
