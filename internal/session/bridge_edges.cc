//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "bridge_edges.h"
#include "CvMap.h"
#include "CvPlot.h"
#include "CvGameAI.h"
#include <memory>
#include <vector>

using EdgeRows=std::vector<x5_bridge_edge>;
extern "C" void x5_bridge_scan_drop(void *p) { delete static_cast<EdgeRows*>(p); }



extern "C" int x5_bridge_scan(void *m,void *base,x5_bridge_edges *out,x5_failure *f) {
    return x5world::run(m,base,f,[&](const x5world::Session &s){
        auto rows=std::make_unique<EdgeRows>();
        auto &map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto player=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        const int w=s.get<int(*)(const CvMap*)>("_ZNK5CvMap12getGridWidthEv")(&map);
        const int h=s.get<int(*)(const CvMap*)>("_ZNK5CvMap13getGridHeightEv")(&map);
        if(w<=0||h<=0||player<0||player>=s.playerCount()) throw std::runtime_error("bridge scan without active map or observer");
        auto plot=s.get<CvPlot*(*)(const CvMap*,int,int)>("_ZNK5CvMap4plotEii");
        auto route=s.get<CvRoute*(*)(const CvPlot*)>("_ZNK6CvPlot14getRouteSymbolEv");
        auto south=s.get<bool(*)(const CvPlot*)>("_ZNK6CvPlot10isNOfRiverEv");
        auto east=s.get<bool(*)(const CvPlot*)>("_ZNK6CvPlot10isWOfRiverEv");
        auto display=s.get<bool(*)(const CvPlot*,CvPlot*,PlayerTypes)>("_ZNK6CvPlot19shouldDisplayBridgeEPS_11PlayerTypes");
        const auto xy = s.plots();
        const auto endpoint=[&](CvPlot* p)->x5_bridge_endpoint {
            if(!p)return {nullptr,-1,-1};
            return {route(p),xy.x(p),xy.y(p)};
        };
        const int* dx=s.get<int*(*)(CvGlobals*)>("_ZN9CvGlobals17getPlotDirectionXEv")(s.gc);
        const int* dy=s.get<int*(*)(CvGlobals*)>("_ZN9CvGlobals17getPlotDirectionYEv")(s.gc);
        if(!dx || !dy)throw std::runtime_error("missing SDK cardinal directions for bridge scan");
        for(int x=0;x<w;++x)for(int y=0;y<h;++y){
           auto *p=plot(&map,x,y);
           if(!p)throw std::runtime_error("bridge scan missing SDK plot");
           auto own=endpoint(p);
           const auto edge=[&](CvPlot *other,bool ns){
              auto neighbor=endpoint(other);
              if(own.route||neighbor.route)rows->push_back({own,neighbor,ns,display(p,other,player)});
           };
           if(south(p))edge(plot(&map,x+dx[DIRECTION_SOUTH],y+dy[DIRECTION_SOUTH]),true);
           if(east(p))edge(plot(&map,x+dx[DIRECTION_EAST],y+dy[DIRECTION_EAST]),false);
        }
        *out={rows.get(),rows->data(),rows->size()};rows.release();
    });
}
