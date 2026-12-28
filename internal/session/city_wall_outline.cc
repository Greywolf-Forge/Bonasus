//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "world_bridge.hpp"
#include "city_layout.h"
#include "CvPlot.h"
#include "CvCity.h"
#include "CvMap.h"
#include <memory>
#include <vector>
#include <cmath>
#include <array>
#include <iterator>
#if __has_include("WallRouteFootprints.h")
#include "WallRouteFootprints.h"
#endif




extern "C" int x5_wall_outline_v1(void* mod,void* base,x5_wall_outline* out,x5_failure* err) {
    return x5world::run(mod,base,err,[&](const x5world::Session& s){
        const auto f=s.floatDefines();
        const auto i=s.get<int(*)(const CvGlobals*,const char*,int)>("_ZNK9CvGlobals12getDefineINTEPKci");
        const auto text=s.get<const char*(*)(const CvGlobals*,const char*)>("_ZNK9CvGlobals15getDefineSTRINGEPKc");
        *out={};
        out->wonder=-1;
        out->cell=f("WALL_CELL_SIZE");
        out->leaf_size=i(s.gc,"WALL_LARGE_LEAF_MIN_SIZE",4);
        out->leaf_margin=i(s.gc,"WALL_LARGE_LEAF_MARGIN",0);
        out->tolerance=f("WALL_SMOOTH_TOLERANCE");
        if (out->tolerance<=0) return;
        out->angle=f("WALL_SMOOTH_MIN_ANGLE");
        out->edge=f("WALL_SMOOTH_MIN_EDGE");
        out->indent_angle=f("WALL_SMOOTH_MIN_INDENT_ANGLE");
        out->indent_depth=f("WALL_SMOOTH_MAX_INDENT_DEPTH");
        out->dip=f("WALL_SMOOTH_MAX_DIP");
        out->corner=f("WALL_SMOOTH_MIN_CORNER_ANGLE");
        out->width=f("WALL_GATE_WIDTH");
        if (out->width<=0) return;
        out->outset=f("WALL_GATE_OUTSET");
        out->max_outset=f("WALL_GATE_MAX_OUTSET");
        out->clearance=f("WALL_GATE_RIVER_CLEARANCE");
        out->skew=f("WALL_GATE_MAX_SKEW");
        out->compensate=f("WALL_GATE_OFFSET_COMP");
        out->gate_art=text(s.gc,"WALL_GATE_ART");
        out->empty_art=text(s.gc,"WALL_GATE_WONDER_EMPTY_ART");
        out->turn=f("WALL_GATE_WONDER_ROTATION");
        auto key=text(s.gc,"WALL_GATE_WONDER");
        if (key && *key) {
            out->wonder=s.get<int(*)(const CvGlobals*,const char*,bool)>(
                "_ZNK9CvGlobals20getInfoTypeForStringEPKcb")(s.gc,key,false);
        }
#if __has_include("WallRouteFootprints.h")
        static const auto table=[]{
            std::array<x5_wall_route,std::size(g_aWallRouteShapes)> rows{};
            size_t k=0;
            for (const auto& r:g_aWallRouteShapes) rows[k++]={r.szPath,r.iFirst,r.iNumLines};
            return rows;
        }();
        out->routes=table.data();
        out->route_count=table.size();
        out->coordinates=g_afWallRouteLines;
        out->coordinate_count=std::size(g_afWallRouteLines);
#else
        throw std::runtime_error("wall gates require the active SDK route footprints");
#endif
    });
}

namespace { using RoadRows = std::vector<x5_wall_road>; }
extern "C" int x5_wall_nearby_v1(void* mod,void* base,uintptr_t id,int32_t wonder,
        x5_wall_nearby* out,x5_failure* err) {
    return x5world::run(mod,base,err,[&](const x5world::Session& s){
        const auto* city=reinterpret_cast<const CvCity*>(id);
        if (!city || !out) throw std::runtime_error("missing walled city");
        auto* home=s.get<CvPlot*(*)(const CvCity*)>("_ZNK6CvCity4plotEv")(city);
        auto& map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
        auto at=s.get<CvPlot*(*)(const CvMap*,int,int)>("_ZNK5CvMap4plotEii");
        const auto* dx=s.get<int*(*)(CvGlobals*)>("_ZN9CvGlobals17getPlotDirectionXEv")(s.gc);
        const auto* dy=s.get<int*(*)(CvGlobals*)>("_ZN9CvGlobals17getPlotDirectionYEv")(s.gc);
        if (!home || !dx || !dy ||
            s.get<int(*)(const CvGlobals*)>("_ZNK9CvGlobals16getNumDirectionsEv")(s.gc)!=NUM_DIRECTION_TYPES)
            throw std::runtime_error("missing SDK wall directions");
        auto xy=s.plots();
        auto isRoute=s.get<bool(*)(const CvPlot*)>("_ZNK6CvPlot7isRouteEv");
        auto symbol=s.get<CvRoute*(*)(const CvPlot*)>("_ZNK6CvPlot14getRouteSymbolEv");
        auto px=s.get<float(*)(const CvPlot*)>("_ZNK6CvPlot9getPointXEv");
        auto py=s.get<float(*)(const CvPlot*)>("_ZNK6CvPlot9getPointYEv");
        bool built=false;
        if (wonder>=0) {
            if (size_t(wonder)>=s.infos<CvBuildingInfo>("_ZN9CvGlobals15getBuildingInfoEv").size())
                throw std::runtime_error("gate wonder outside SDK building table");
            built=s.get<int(*)(const CvCity*,BuildingTypes)>("_ZNK6CvCity14getNumBuildingE13BuildingTypes")(city,BuildingTypes(wonder))>0;
        }
        auto rows=std::make_unique<RoadRows>();
        for (int d=-1;d<NUM_DIRECTION_TYPES;++d) {
            auto* p=d<0 ? home : at(&map,xy.x(home)+dx[d],xy.y(home)+dy[d]);
            if (!p || !isRoute(p)) continue;
            const float a=px(p),b=py(p);
            if (!std::isfinite(a) || !std::isfinite(b)) throw std::runtime_error("nonfinite wall route point");
            rows->push_back({xy.x(p),xy.y(p),d<0,a,b,symbol(p)});
        }
        *out={rows.get(),rows->data(),rows->size(),built};
        rows.release();
    });
}
extern "C" void x5_wall_nearby_drop(void* data) { delete static_cast<RoadRows*>(data); }
