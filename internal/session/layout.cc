//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "layout.h"
#include "CvMap.h"
#include "CvPlot.h"
#include "CvArea.h"
#include "finders.h"
using namespace x5world;

extern "C" int x5_layout_source_v1(void *module,void *base,x5_layout *out,x5_failure *f){
    return run(module,base,f,[&](const Session& s){
        auto &worlds=s.infos<CvWorldInfo>("_ZN9CvGlobals12getWorldInfoEv");
        const int world=s.core().getWorldSize();
        if(world<0 || size_t(world)>=worlds.size() || !worlds[world]) throw std::runtime_error("map needs an active SDK world size");
        auto &lands=s.infos<CvLandscapeInfo>("_ZN9CvGlobals16getLandscapeInfoEv");
        out->world_width=s.get<int(*)(const CvWorldInfo*)>("_ZNK11CvWorldInfo12getGridWidthEv")(worlds[world]);
        out->world_height=s.get<int(*)(const CvWorldInfo*)>("_ZNK11CvWorldInfo13getGridHeightEv")(worlds[world]);
        out->cell_width=out->cell_height=1;
        if(lands.empty())return;
        int id=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals20getActiveLandscapeIDEv")(s.gc);
        if(id<0 || size_t(id)>=lands.size() || !lands[id])throw std::runtime_error("no active SDK landscape for map");
        out->cell_width=s.get<int(*)(const CvLandscapeInfo*)>("_ZNK15CvLandscapeInfo16getPlotsPerCellXEv")(lands[id]);
        out->cell_height=s.get<int(*)(const CvLandscapeInfo*)>("_ZNK15CvLandscapeInfo16getPlotsPerCellYEv")(lands[id]);
    });
}
namespace {
CvMap& currentMap(const Session& sdk) {
    return sdk.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(sdk.gc);
}
void observeDimensions(const Session& s,CvMap& map,x5_layout *out) {
    out->grid_width=s.get<int(*)(const CvMap*)>("_ZNK5CvMap12getGridWidthEv")(&map);
    out->grid_height=s.get<int(*)(const CvMap*)>("_ZNK5CvMap13getGridHeightEv")(&map);
    out->wrap_x=s.wrapsX(map);
    out->wrap_y=s.wrapsY(map);
    out->latitude_top=s.get<int(*)(CvMap*)>("_ZN5CvMap14getTopLatitudeEv")(&map);
    out->latitude_bottom=s.get<int(*)(CvMap*)>("_ZN5CvMap17getBottomLatitudeEv")(&map);
}
void observePlots(const Session& s,CvMap& map,x5_layout *out) {
    out->plots=s.get<int(*)(const CvMap*)>("_ZNK5CvMap8numPlotsEv")(&map);
    out->areas=s.get<int(*)(CvMap*)>("_ZN5CvMap11getNumAreasEv")(&map);
    out->land=s.get<int(*)(CvMap*)>("_ZN5CvMap12getLandPlotsEv")(&map);
    auto plot=s.get<CvPlot*(*)(const CvMap*,int)>("_ZNK5CvMap11plotByIndexEi");
    auto id=s.get<int(*)(const CvPlot*)>("_ZNK6CvPlot7getAreaEv");
    auto area=s.get<CvArea*(*)(CvMap*,int)>("_ZN5CvMap7getAreaEi");
    auto isWater=s.get<bool(*)(const CvArea*)>("_ZNK6CvArea7isWaterEv");
    auto plotWater=s.get<bool(*)(const CvPlot*)>("_ZNK6CvPlot7isWaterEv");
    for(int i=0;i<out->plots;++i){
        auto *p=plot(&map,i);
        if(!p || id(p)<0)throw std::runtime_error("unassigned SDK plot");
        auto *a=area(&map,id(p));
        if(!a)throw std::runtime_error("invalid SDK area membership");


        if(isWater(a)!=plotWater(p))++out->stale;
        ++out->assigned;
    }
}
}

extern "C" int x5_layout_observe_v1(void *module,void *base,x5_layout *out,x5_failure *f) {
    return run(module,base,f,[&](const Session& sdk) {
        auto &map=currentMap(sdk);
        observeDimensions(sdk,map,out);
        observePlots(sdk,map,out);
    });
}

extern "C" int x5_layout_start_v1(void *module,void *base,int allocate,x5_layout *out,x5_failure *f) {
    return run(module,base,f,[&](const Session& sdk) {
        auto &map=currentMap(sdk);
        if (allocate) {
            auto *utility=sdk.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(sdk.gc);
            x5_finders_attach(utility->getFAStarIFace(),module,base);
            sdk.get<void(*)(CvMap*,CvMapInitData*)>("_ZN5CvMap4initEP13CvMapInitData")(&map,nullptr);
            observePlots(sdk,map,out);
        } else {
            sdk.get<void(*)(CvMap*,CvMapInitData*)>("_ZN5CvMap5resetEP13CvMapInitData")(&map,nullptr);
        }
        observeDimensions(sdk,map,out);
    });
}
