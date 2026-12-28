//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "world_bridge.hpp"
#include "city_layout.h"
#include "CvCity.h"
#include "CvGameAI.h"
#include "CvMap.h"
#include "CvPlot.h"
#include <algorithm>
#include <cmath>
#include <memory>
#include <vector>

namespace {
using Plots = std::vector<x5_aqueduct_plot>;
using PlotAt = CvPlot*(*)(const CvMap*,int,int);




bool reaches(const x5world::Session& s, const CvCity* city, const CvPlot* plot,
             int x, int y, const CvMap& map, PlotAt at) {
    auto* home=s.get<CvArea*(*)(const CvCity*)>("_ZNK6CvCity4areaEv")(city);
    auto area=s.get<CvArea*(*)(const CvPlot*)>("_ZNK6CvPlot4areaEv");
    if (area(plot)==home) return true;
    if (!s.get<bool(*)(const CvPlot*)>("_ZNK6CvPlot6isLakeEv")(plot)) return false;
    auto* dx=s.get<int*(*)(CvGlobals*)>("_ZN9CvGlobals17getPlotDirectionXEv")(s.gc);
    auto* dy=s.get<int*(*)(CvGlobals*)>("_ZN9CvGlobals17getPlotDirectionYEv")(s.gc);
    if (!dx || !dy) throw std::runtime_error("missing SDK direction offsets");
    for (int d=0;d<NUM_DIRECTION_TYPES;++d) {
        auto* n=at(&map,x+dx[d],y+dy[d]);
        if (n && area(n)==home) return true;
    }
    return false;
}
}

extern "C" int x5_city_aqueduct_v1(void* mod,void* base,uintptr_t address,int32_t radius,
        int same_area,x5_aqueduct_sources* out,x5_failure* error) {
    return x5world::run(mod,base,error,[&](const x5world::Session& s){
        const auto* city=reinterpret_cast<const CvCity*>(address);
        if (!city || !out || radius<0) throw std::runtime_error("invalid aqueduct request");
        auto* own=s.get<CvPlot*(*)(const CvCity*)>("_ZNK6CvCity4plotEv")(city);
        if (!own) throw std::runtime_error("missing aqueduct city plot");
        auto xy=s.plots();
        const int x=xy.x(own),y=xy.y(own);
        auto& game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        (void)s.get<TeamTypes(*)(const CvGame*)>("_ZNK6CvGame13getActiveTeamEv")(&game);
        auto& map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
        const int w=s.get<int(*)(const CvMap*)>("_ZNK5CvMap12getGridWidthEv")(&map);
        const int h=s.get<int(*)(const CvMap*)>("_ZNK5CvMap13getGridHeightEv")(&map);
        if (x<0 || x>=w || y<0 || y>=h) throw std::runtime_error("aqueduct city outside map");
        auto at=s.get<PlotAt>("_ZNK5CvMap4plotEii");
        auto weight=s.get<float(*)(const CvPlot*)>("_ZNK6CvPlot23getAqueductSourceWeightEv");
        auto worldX=s.get<float(*)(CvMap*,int)>("_ZN5CvMap13plotXToPointXEi");
        auto worldY=s.get<float(*)(CvMap*,int)>("_ZN5CvMap13plotYToPointYEi");
        auto candidates=std::make_unique<Plots>();
        const int right=x+std::min(w-1-x,radius);
        const int top=y+std::min(h-1-y,radius);
        for (int i=std::max(0,x-radius);i<=right;++i) {
            for (int j=std::max(0,y-radius);j<=top;++j) {
                if (i==x && j==y) continue;
                auto* tile=at(&map,i,j);
                if (!tile) throw std::runtime_error("missing aqueduct plot inside map");
                const float v=weight(tile);
                if (!std::isfinite(v)) throw std::runtime_error("nonfinite SDK aqueduct weight");
                if (v<=0 || (same_area && !reaches(s,city,tile,i,j,map,at))) continue;
                const float a=worldX(&map,i), b=worldY(&map,j);
                if (!std::isfinite(a) || !std::isfinite(b))
                    throw std::runtime_error("nonfinite SDK aqueduct plot location");
                candidates->push_back({i,j,a,b,v});
            }
        }
        *out={x,y,candidates->data(),candidates->size(),candidates.get()};
        candidates.release();
    });
}

extern "C" void x5_city_aqueduct_drop(void* owner) { delete static_cast<Plots*>(owner); }
