//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "selection.h"
#include "CvSelectionGroupAI.h"
#include "CvUnit.h"
#include "CvMessageControl.h"
#include "CvGameAI.h"
#include "CvMap.h"
#include "CvPlot.h"
#include "CvEventReporter.h"
#include "CvDLLUtilityIFaceBase.h"
#include "CvDLLFAStarIFaceBase.h"
#include <cstdlib>

extern "C" int x5_native_selection_v1(void *mod,void *base,void *list,int op,void *arg,int extra,
                                     x5_sel_result *out,x5_failure *err){
 return x5world::run(mod,base,err,[&](const x5world::Session& s){
    using Group=CvSelectionGroup;
    using UI=CvSelectionGroupAI;
    using Node=CLLNode<IDInfo>;
    auto *g=static_cast<UI*>(list);
    auto *u=static_cast<CvUnit*>(arg);


    switch(op){
    case X5_N_CREATE:{
        auto ctor=s.get<void(*)(UI*)>("_ZN18CvSelectionGroupAIC1Ev");
        auto storage=std::make_unique<unsigned char[]>(sizeof(UI));
        ctor(reinterpret_cast<UI*>(storage.get()));
        out->ptr=storage.release();return;}
    case X5_N_DESTROY:
        if(!g)throw std::runtime_error("selection terminal requires its existing owner");
        s.get<void(*)(UI*)>("_ZN18CvSelectionGroupAID1Ev")(g);
        delete[] static_cast<unsigned char*>(list);return;
    case X5_N_RESET:
        if(!g)throw std::runtime_error("interface reset requires its existing selection group");
        s.get<void(*)(Group*,int,PlayerTypes,bool)>(
            "_ZN16CvSelectionGroup5resetEi11PlayerTypesb")(g,0,NO_PLAYER,false);
        return;
    default:break;
    }
    auto head=s.get<Node*(*)(const Group*)>("_ZNK16CvSelectionGroup12headUnitNodeEv");
    auto next=s.get<Node*(*)(const Group*,Node*)>("_ZNK16CvSelectionGroup12nextUnitNodeEP7CLLNodeI6IDInfoE");
    auto resolve=s.get<CvUnit*(*)(IDInfo)>("_Z7getUnit6IDInfo");
    auto group=s.get<Group*(*)(const CvUnit*)>("_ZNK6CvUnit8getGroupEv");
    auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
    auto showsFoundBorders=[&]{
        const auto check=s.get<bool(*)(const CvUnit*)>("_ZNK6CvUnit22shouldShowFoundBordersEv");


        for(auto *node=head(g);node;){
            auto *unit=resolve(node->m_data);
            node=next(g,node);
            if(unit && check(unit))return true;
        }
        return false;
    };
    switch(op){
    case X5_N_UNIT_ID:{
        const auto id=s.get<IDInfo(*)(const CvUnit*)>("_ZNK6CvUnit9getIDInfoEv")(u);
        if(resolve(id)!=u)throw std::runtime_error("last-selected unit belongs to a different world");
        out->identity={static_cast<int32_t>(id.eOwner),id.iID};return;}
    case X5_N_RESOLVE_ID:{
        const auto& id=*static_cast<const x5_sel_id*>(arg);
        out->ptr=resolve(IDInfo(static_cast<PlayerTypes>(id.owner),id.id));return;}
    case X5_N_ENTITY:out->ptr=u->getEntity();return;
    case X5_N_HEAD:out->ptr=head(g);return;
    case X5_N_NEXT:out->ptr=next(g,static_cast<Node*>(arg));return;
    case X5_N_AT:
        if(extra>=0 && extra<s.get<int(*)(const Group*)>("_ZNK16CvSelectionGroup11getNumUnitsEv")(g))
            out->ptr=s.get<CvUnit*(*)(const Group*,int)>("_ZNK16CvSelectionGroup9getUnitAtEi")(g,extra);
        return;
    case X5_N_CLEAR:s.get<void(*)(Group*)>("_ZN16CvSelectionGroup10clearUnitsEv")(g);return;
    case X5_N_BUSY:{
        auto *army=group(u);out->value=army && s.get<bool(*)(Group*)>("_ZN16CvSelectionGroup6isBusyEv")(army);return;}
    case X5_N_FIND_NODE:
        for(auto *n=head(g);n;n=next(g,n))if(resolve(n->m_data)==u){out->ptr=n;break;}
        return;
    case X5_N_DELETE_NODE:{
        auto *selected=static_cast<Node*>(arg);


        bool found=false;
        for(auto *n=head(g);n;n=next(g,n))if(n==selected){found=true;break;}
        if(!selected || !found)throw std::runtime_error("selection node changed before source deletion");
        s.get<Node*(*)(Group*,Node*)>("_ZN16CvSelectionGroup14deleteUnitNodeEP7CLLNodeI6IDInfoE")(g,selected);
        out->value=1;return;}
    case X5_N_ADD:out->value=s.get<bool(*)(Group*,CvUnit*,bool)>("_ZN16CvSelectionGroup7addUnitEP6CvUnitb")(g,u,extra!=0);return;
    case X5_N_JOIN_GROUP:{
        auto *incoming=group(u);
        for(auto *node=head(g);node;node=next(g,node)){
            auto *other=resolve(node->m_data);
            if(!other)throw std::runtime_error("retired unit in selection group join");
            if(group(other)==incoming)continue;
            auto &control=s.get<CvMessageControl&(*)()>("_ZN16CvMessageControl11getInstanceEv")();
            auto id=s.get<int(*)(const CvUnit*)>("_ZNK6CvUnit5getIDEv");
            s.get<void(*)(CvMessageControl*,int,int)>("_ZN16CvMessageControl13sendJoinGroupEii")(&control,id(u),id(other));
            break;
        }
        return;}
    case X5_N_SOUND_ID:
        out->value=s.get<int(*)(const CvUnit*)>("_ZNK6CvUnit23getSelectionSoundScriptEv")(u);return;
    case X5_N_NOTIFY:s.get<void(*)(Group*,MissionTypes)>("_ZN16CvSelectionGroup12NotifyEntityE12MissionTypes")(g,MISSION_MULTI_SELECT);return;
    case X5_N_EVENT:{
        auto &r=s.get<CvEventReporter&(*)()>("_ZN15CvEventReporter11getInstanceEv")();
        s.get<void(*)(CvEventReporter*,CvUnit*)>("_ZN15CvEventReporter12unitSelectedEP6CvUnit")(&r,u);return;}
    case X5_N_READ:{
        auto count=s.get<int(*)(const Group*)>("_ZNK16CvSelectionGroup11getNumUnitsEv")(g);
        if(count<0)throw std::runtime_error("invalid native selection count");
        auto *rows=static_cast<x5_sel_unit*>(std::calloc(count,sizeof(x5_sel_unit)));
        std::unique_ptr<x5_sel_unit,decltype(&std::free)> lifetime(rows,std::free);
        if(count&&!rows)throw std::bad_alloc();
        int i=0;
        for(auto *n=head(g);n;n=next(g,n)){
            if(i>=count)throw std::runtime_error("inconsistent native selection list");
            auto *unit=resolve(n->m_data);
            if(!unit)throw std::runtime_error("retired unit in native selection list");
            rows[i++]={int32_t(n->m_data.eOwner),n->m_data.iID,unit->getEntity()};
        }
        if(i!=count)throw std::runtime_error("inconsistent native selection count");
        out->units=lifetime.release();out->count=i;return;}
    case X5_N_COUNT_TYPE:{
        if(!g)return;
        auto type=s.get<UnitTypes(*)(const CvUnit*)>("_ZNK6CvUnit11getUnitTypeEv");
        for(auto *node=head(g);node;node=next(g,node)){
            auto *unit=resolve(node->m_data);
            if(unit && type(unit)==extra)++out->value;
        }
        return;}
    case X5_N_MIRRORS:{
        auto *h=head(g);if(!h)return;
        auto *army=group(resolve(h->m_data));
        auto count=s.get<int(*)(const Group*)>("_ZNK16CvSelectionGroup11getNumUnitsEv");
        if(!army||count(army)!=count(g))return;
        for(auto *a=head(army);a;a=next(army,a)){
            bool found=false;
            for(auto *b=head(g);b;b=next(g,b))if(a->m_data.eOwner==b->m_data.eOwner && a->m_data.iID==b->m_data.iID){found=true;break;}
            if(!found)return;
        }
        out->value=1;return;}
    case X5_N_SELECT:
        s.get<void(*)(const CvGame*,CvUnit*,bool,bool,bool)>("_ZNK6CvGame10selectUnitEP6CvUnitbbb")(&game,u,extra&X5_SF_CLEAR,extra&X5_SF_TOGGLE,extra&X5_SF_SOUND);return;
    case X5_N_DEFENSE:
        out->value=s.get<bool(*)(const CvGame*)>("_ZNK6CvGame34selectionListIgnoreBuildingDefenseEv")(&game);return;
    case X5_N_DELTA:{
        if(s.get<bool(*)(const CvGame*)>("_ZNK6CvGame34selectionListIgnoreBuildingDefenseEv")(&game))out->value|=1;
        if(showsFoundBorders())out->value|=2;
        return;}
    case X5_N_ORIGINAL:{
        out->value=-1;
        auto *first=head(g);
        auto *unit=first?resolve(first->m_data):nullptr;
        if(!unit)return;
        auto *plot=s.get<CvPlot*(*)(const CvUnit*)>("_ZNK6CvUnit4plotEv")(unit);
        if(!plot)throw std::runtime_error("selected unit has no original SDK plot");
        auto at=s.get<Node*(*)(const CvPlot*)>("_ZNK6CvPlot12headUnitNodeEv")(plot);
        auto advance=s.get<Node*(*)(const CvPlot*,Node*)>("_ZNK6CvPlot12nextUnitNodeEP7CLLNodeI6IDInfoE");
        out->ptr=plot;
        out->value=0;
        while(at){
            auto *member=resolve(at->m_data);
            at=advance(plot,at);
            if(member==unit)break;
            ++out->value;
        }
        return;}
    case X5_N_FOUND:out->value=showsFoundBorders();return;
    case X5_N_UPDATE_SYMBOLS:{
        auto &map=s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
        s.get<void(*)(CvMap*)>("_ZN5CvMap22updateSymbolVisibilityEv")(&map);return;}
    case X5_N_RESET_PATH:{
        auto *dll=s.get<CvDLLUtilityIFaceBase*(*)(CvGlobals*)>("_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
        if(auto *finder=s.get<FAStar*(*)(CvGlobals*)>("_ZN9CvGlobals22getInterfacePathFinderEv")(s.gc))
            dll->getFAStarIFace()->ForceReset(finder);
        return;}
    default:throw std::runtime_error("unknown SDK selection operation");
    }
 });
}

extern "C" int x5_interface_dirty(uintptr_t,int32_t,int32_t,int32_t);
extern "C" void x5_selection_dirty(uintptr_t owner,int mask){
    if(mask&1)for(auto bit:{Waypoints_DIRTY_BIT,MiscButtons_DIRTY_BIT,PlotListButtons_DIRTY_BIT,SelectionButtons_DIRTY_BIT,InfoPane_DIRTY_BIT,UnitInfo_DIRTY_BIT,ColoredPlots_DIRTY_BIT})
                  x5_interface_dirty(owner,bit,1,1);
    if(mask&2)x5_interface_dirty(owner,CityInfo_DIRTY_BIT,1,1);
    if(mask&4)x5_interface_dirty(owner,GlobeLayer_DIRTY_BIT,1,1);
}
