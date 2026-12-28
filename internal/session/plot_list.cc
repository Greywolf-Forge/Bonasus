//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "plot_list.h"
#include "CvDLLInterfaceIFaceBase.h"
#include "CvDLLUtilityIFaceBase.h"
#include "CvGameAI.h"
#include "CvPlayerAI.h"
#include "CvUnit.h"
#include "CvMap.h"
#include "CvPlot.h"
#include <cstdlib>
namespace {
CvPlot* selectedPlot(const x5world::Session& s){
    auto *utility=s.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
    return utility->getInterfaceIFace()->getSelectionPlot();
}
auto layoutSize(const x5world::Session& s,int layout){
    x5_plot_metrics result{};
    result.buttons=layout>0?layout:s.get<int(*)(const CvGlobals*,const char*)>("_ZNK9CvGlobals12getDefineINTEPKc")(s.gc,"MAX_PLOT_LIST_SIZE");
    result.rows=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals21getMAX_PLOT_LIST_ROWSEv")(s.gc);
    return result;
}
std::vector<CvUnit*> plotUnits(const x5world::Session& s,CvPlot* plot){
    auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
    std::vector<CvUnit*> units;
    s.get<void(*)(const CvGame*,const CvPlot*,std::vector<CvUnit*>&)>(
      "_ZNK6CvGame12getPlotUnitsEPK6CvPlotRSt6vectorIP6CvUnitSaIS5_EE")(&game,plot,units);
    return units;
}
}
extern "C" int x5_selected_plot_xy_v1(void *mod, void *base, int32_t *x,
                                      int32_t *y, x5_failure *err) {
    return x5world::run(mod, base, err, [&](const x5world::Session &s) {
        auto *plot = selectedPlot(s);
        auto xy = s.plots();
        *x = plot ? xy.x(plot) : -1;
        *y = plot ? xy.y(plot) : -1;
    });
}
extern "C" int x5_cycle_selected_plot(void* mod,void* base,int forward,int* has_plot,int* changed,x5_failure* err) {
    return x5world::run(mod,base,err,[&](const x5world::Session& s) {
        auto* plot=selectedPlot(s);
        *has_plot=plot!=nullptr;
        *changed=0;
        if (!plot) return;
        auto* dll=s.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
        auto* iface=dll->getInterfaceIFace();
        auto* before=iface->getHeadSelectedUnit();
        auto& game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        s.get<bool(*)(const CvGame*,CvPlot*,bool,bool,int)>("_ZNK6CvGame14cyclePlotUnitsEP6CvPlotbbi")(&game,plot,forward!=0,false,-1);
        *changed=before!=iface->getHeadSelectedUnit();
    });
}
extern "C" int x5_plot_list_metrics(void* mod,void* base,int layout,x5_plot_metrics* out,x5_failure* err){
    return x5world::run(mod,base,err,[&](const x5world::Session& s){
        *out=layoutSize(s,layout);
        auto *plot=selectedPlot(s);
        if(!plot)return;
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto player=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        out->visible=player==NO_PLAYER?0:s.get<int(*)(const CvPlot*,PlayerTypes)>("_ZNK6CvPlot18getNumVisibleUnitsE11PlayerTypes")(plot,player);
    });
}
extern "C" int x5_plot_list_cache(void* mod,void* base,int x,int y,x5_plot_unit_id** ids,size_t* count,x5_failure* err){
    return x5world::run(mod,base,err,[&](const x5world::Session& s){
        CvPlot *plot=nullptr;
        if(x>=0 && y>=0){
            auto &map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
            plot=s.get<CvPlot*(*)(const CvMap*,int,int)>("_ZNK5CvMap4plotEii")(&map,x,y);
            if(!plot)throw std::runtime_error("plot cache coordinate outside the current map");
        }
        auto units=plotUnits(s,plot);
        auto id=s.get<IDInfo(*)(const CvUnit*)>("_ZNK6CvUnit9getIDInfoEv");
        auto *rows=static_cast<x5_plot_unit_id*>(std::calloc(units.size(),sizeof(x5_plot_unit_id)));
        std::unique_ptr<x5_plot_unit_id,decltype(&std::free)> hold(rows,std::free);
        if(!rows&&!units.empty())throw std::bad_alloc();
        for(size_t i=0;i<units.size();++i){
            if(!units[i])throw std::runtime_error("empty unit in SDK plot cache");
            auto ref=id(units[i]);rows[i]={int32_t(ref.eOwner),ref.iID};
        }
        *ids=hold.release();*count=units.size();
    });
}
extern "C" int x5_plot_dirty_bit(void){return PlotListButtons_DIRTY_BIT;}
extern "C" int x5_plot_list_read(void* mod,void* base,int layout,x5_plot_list *out,x5_failure *err){
    return x5world::run(mod,base,err,[&](const x5world::Session &s) {
        auto units=plotUnits(s,selectedPlot(s));
        auto dims=layoutSize(s,layout);
        out->buttons=dims.buttons;
        out->rows=dims.rows;
        auto selected=s.get<bool(*)(const CvDLLEntity*)>("_ZNK11CvDLLEntity10IsSelectedEv");
        std::unique_ptr<uint8_t,decltype(&std::free)> rows(static_cast<uint8_t*>(std::malloc(units.size())),&std::free);
        if(!rows&&!units.empty())throw std::bad_alloc();
        for(size_t i=0;i<units.size();++i){
            if(!units[i])throw std::runtime_error("empty unit in SDK plot list");
            rows.get()[i]=selected(units[i]);
        }
        out->count=units.size();out->selected=rows.release();
    });
}




extern "C" int x5_founding_area(void *mod,void *base,x5_founding_cells *out,x5_failure *err) {
    return x5world::run(mod,base,err,[&](const x5world::Session& s) {
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        const auto team=s.get<TeamTypes(*)(const CvGame*)>("_ZNK6CvGame13getActiveTeamEv")(&game);
        const auto player=s.get<PlayerTypes(*)(const CvGame*)>("_ZNK6CvGame15getActivePlayerEv")(&game);
        auto *dll=s.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
        auto *iface=dll->getInterfaceIFace();
        if(!iface->canSelectionListFound() || iface->getHeadSelectedCity())return;
        auto *plot=iface->getGotoPlot();
        if(!plot)plot=iface->getSelectionPlot();
        if(!plot || !s.get<bool(*)(const CvPlot*,TeamTypes,bool)>("_ZNK6CvPlot10isRevealedE9TeamTypesb")(plot,team,true))return;
        auto &pl=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes")(player);
        const auto xy = s.plots();
        const int x=xy.x(plot),y=xy.y(plot);
        if(!s.get<bool(*)(const CvPlayer*,int,int,bool)>("_ZNK8CvPlayer8canFoundEiib")(&pl,x,y,false))return;
        auto &map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
        auto at=s.get<CvPlot*(*)(const CvMap*,int,int)>("_ZNK5CvMap4plotEii");
        auto palette=s.get<PlayerColorTypes(*)(const CvPlayer*)>("_ZNK8CvPlayer14getPlayerColorEv")(&pl);
        auto &row=s.get<CvPlayerColorInfo&(*)(CvGlobals*,PlayerColorTypes)>("_ZN9CvGlobals18getPlayerColorInfoE16PlayerColorTypes")(s.gc,palette);
        auto primary=s.get<ColorTypes(*)(const CvPlayerColorInfo*)>("_ZNK17CvPlayerColorInfo19getColorTypePrimaryEv")(&row);
        auto &info=s.get<CvColorInfo&(*)(CvGlobals*,ColorTypes)>("_ZN9CvGlobals12getColorInfoE10ColorTypes")(s.gc,primary);
        const auto &c=s.get<const NiColorA&(*)(const CvColorInfo*)>("_ZNK11CvColorInfo8getColorEv")(&info);
        out->rgba[0]=c.r;out->rgba[1]=c.g;out->rgba[2]=c.b;out->rgba[3]=c.a;


        for(int dx=-1;dx<=1;++dx)for(int dy=-1;dy<=1;++dy){
            auto *cell=at(&map,x+dx,y+dy);
            if(cell){out->cells[out->count++]={xy.x(cell),xy.y(cell)};}
        }
    });
}
extern "C" int x5_founding_layer(void) {return AREA_BORDER_LAYER_FOUNDING_BORDER;}
