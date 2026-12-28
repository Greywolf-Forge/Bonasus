//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "plot_scene.h"
#include "CvMap.h"
#include "CvPlot.h"

extern "C" int x5_map_update_flags(void *mod, void *base, x5_failure *failure) {
    return x5world::run(mod, base, failure, [&](const x5world::Session &s) {
        auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
        s.get<void (*)(CvMap *)>("_ZN5CvMap17updateFlagSymbolsEv")(&map);
    });
}

extern "C" int x5_map_update_center_unit(void *mod, void *base, x5_failure *failure) {
    return x5world::run(mod, base, failure, [&](const x5world::Session &s) {
        auto &map = s.get<CvMap &(*)(CvGlobals *)>("_ZN9CvGlobals6getMapEv")(s.gc);
        s.get<void (*)(CvMap *)>("_ZN5CvMap16updateCenterUnitEv")(&map);
    });
}

extern "C" int x5_graphics_flag(void *mod,void *base,int enabled,x5_failure *failure) {
    return x5world::run(mod,base,failure,[&](const x5world::Session& s){
        s.get<void(*)(CvGlobals*,bool)>("_ZN9CvGlobals22SetGraphicsInitializedEb")(s.gc,enabled!=0);
        if(s.get<bool(*)(const CvGlobals*)>("_ZNK9CvGlobals21IsGraphicsInitializedEv")(s.gc)!=(enabled!=0))
            throw std::runtime_error("original SDK graphics state did not change");
    });
}

extern "C" int x5_plot_position_source(void *mod,void *base,int x,int y,int offset,int yield,
                                       x5_plot_point *out,x5_failure *failure) {
    return x5world::run(mod,base,failure,[&](const x5world::Session& s){
        auto &map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
        auto *p=s.get<CvPlot*(*)(const CvMap*,int,int)>("_ZNK5CvMap4plotEii")(&map,x,y);
        if(!p)throw std::runtime_error("plot visual no longer belongs to SDK map");
        out->x=s.get<float(*)(const CvPlot*)>("_ZNK6CvPlot9getPointXEv")(p);
        out->y=s.get<float(*)(const CvPlot*)>("_ZNK6CvPlot9getPointYEv")(p);
        out->query_x=out->x;
        out->query_y=out->y;
        if(yield) {
            auto *dy=s.get<float(*)(const CvPlot*,int)>("_ZNK6CvPlot16getSymbolOffsetYEi");
            out->offset_y=dy(p,offset);
            out->query_y+=dy(p,0);
            out->query_x+=s.get<float(*)(const CvPlot*,int)>("_ZNK6CvPlot16getSymbolOffsetXEi")(p,0);
        }
    });
}
