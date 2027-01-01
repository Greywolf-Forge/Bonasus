//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "opening.h"
#include "CvGameAI.h"
#include "CvTeamAI.h"
#include "CvPlayerAI.h"
#include "CvPlot.h"
#include "CvUnit.h"
#include <cstdlib>
#include <memory>
#include <type_traits>
#include <utility>

namespace {
template<class Game, class = void> struct ScriptFinalizer : std::false_type {};
template<class Game> struct ScriptFinalizer<Game, std::void_t<decltype(
    std::declval<Game&>().onFinalInitialized(true))>> : std::true_type {};
}

extern "C" int x5_init_diplomacy_v1(void *module,void *base,x5_relations *out,x5_failure *failure) {
    return x5world::run(module,base,failure,[&](const x5world::Session& s){
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        int n=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals12getMAX_TEAMSEv")(s.gc);
        if(n<=0 || size_t(n)>SIZE_MAX/size_t(n))throw std::runtime_error("invalid SDK team dimensions");
        auto team=s.get<CvTeamAI&(*)(TeamTypes)>("_ZN8CvTeamAI13getTeamNonInlE9TeamTypes");
        auto met=s.get<bool(*)(const CvTeam*,TeamTypes)>("_ZNK6CvTeam8isHasMetE9TeamTypes");
        auto war=s.get<bool(*)(const CvTeam*,TeamTypes)>("_ZNK6CvTeam7isAtWarE9TeamTypes");
        std::unique_ptr<uint8_t,decltype(&std::free)> edges(static_cast<uint8_t*>(std::malloc(size_t(n)*n)),std::free);
        if(!edges)throw std::bad_alloc();
        s.get<void(*)(CvGame*)>("_ZN6CvGame13initDiplomacyEv")(&game);
        for(int a=0;a<n;a++){
            auto &source=team(static_cast<TeamTypes>(a));
            for(int b=0;b<n;b++){
                auto target=static_cast<TeamTypes>(b);
                edges.get()[size_t(a)*n+b]=uint8_t(met(&source,target))|uint8_t(war(&source,target))<<1;
            }
        }
        *out={n,edges.release()};
    });
}

namespace {
struct Starts {
    std::vector<x5_start_player> players;
    std::vector<x5_start_unit> units;
};
}
extern "C" int x5_init_items_v1(void *module,void *base,int free_units,x5_starts *out,x5_failure *failure) {
    return x5world::run(module,base,failure,[&](const x5world::Session& s){
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        auto initial=s.get<void(*)(CvGame*)>(free_units ? "_ZN6CvGame13initFreeUnitsEv" : "_ZN6CvGame15setInitialItemsEv");
        auto player=s.get<CvPlayerAI&(*)(PlayerTypes)>("_ZN10CvPlayerAI15getPlayerNonInlE11PlayerTypes");
        auto alive=s.get<bool(*)(const CvPlayer*)>("_ZNK8CvPlayer7isAliveEv");
        auto start=s.get<CvPlot*(*)(const CvPlayer*)>("_ZNK8CvPlayer15getStartingPlotEv");
        auto plotX=s.plots().x;
        auto plotY=s.plots().y;
        auto cities=s.get<int(*)(const CvPlayer*)>("_ZNK8CvPlayer12getNumCitiesEv");
        auto units=s.get<int(*)(const CvPlayer*)>("_ZNK8CvPlayer11getNumUnitsEv");
        using Iterate=CvUnit*(*)(const CvPlayer*,int*,bool);
        auto first=s.get<Iterate>("_ZNK8CvPlayer9firstUnitEPib");
        auto next=s.get<Iterate>("_ZNK8CvPlayer8nextUnitEPib");
        auto unitId=s.get<int(*)(const CvUnit*)>("_ZNK6CvUnit5getIDEv");
        auto unitX=s.units().x;
        auto unitY=s.units().y;
        auto owner=s.get<PlayerTypes(*)(const CvUnit*)>("_ZNK6CvUnit8getOwnerEv");
        auto kind=s.get<UnitTypes(*)(const CvUnit*)>("_ZNK6CvUnit11getUnitTypeEv");
        auto type=s.get<const char*(*)(const CvInfoBase*)>("_ZNK10CvInfoBase7getTypeEv");
        const auto &infos=s.infos<CvUnitInfo>("_ZN9CvGlobals11getUnitInfoEv");
        int slots=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals14getMAX_PLAYERSEv")(s.gc);
        auto rows=std::make_unique<Starts>();
        initial(&game);
#ifdef X5_SDK_RANGE
        if (!free_units) {
            auto handicap=s.get<HandicapTypes(*)(const CvGame*)>("_ZNK6CvGame15getHandicapTypeEv")(&game);
            int count=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals19getNumHandicapInfosEv")(s.gc);
            if (handicap<0 || handicap>=count)
                throw std::runtime_error("SDK did not select a valid global difficulty in setInitialItems");
        }
#endif
        for(int id=0;id<slots;id++){
            auto &p=player(static_cast<PlayerTypes>(id));
            if(!alive(&p))continue;
            auto *plot=start(&p);
            rows->players.push_back({id,plot?plotX(plot):-1,plot?plotY(plot):-1,cities(&p)});
            size_t begin=rows->units.size();int iter=0;
            for(auto *u=first(&p,&iter,false);u;u=next(&p,&iter,false)){
                if(owner(u)!=id)throw std::runtime_error("SDK unit outside its owner's collection");
                auto tag=type(infos.at(kind(u)));
                if(!tag)throw std::runtime_error("SDK starting unit with no XML type");
                rows->units.push_back({id,unitId(u),unitX(u),unitY(u),tag});
            }
            if(rows->units.size()-begin!=static_cast<size_t>(units(&p)))throw std::runtime_error("inconsistent SDK unit collection");
        }
        *out={rows.get(),rows->players.size(),rows->units.size(),rows->players.data(),rows->units.data()};
        rows.release();
    });
}
extern "C" void x5_starts_free_v1(void *owner){delete static_cast<Starts*>(owner);}

extern "C" int x5_finish_world_v1(void *module,void *base,int32_t phase,x5_final_world *out,x5_failure *failure){
    return x5world::run(module,base,failure,[&](const x5world::Session& s){
        auto &game=s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
        switch(phase){
        case X5_SCORE:
            s.get<void(*)(CvGame*)>("_ZN6CvGame20initScoreCalculationEv")(&game);
            out->population=s.get<int(*)(const CvGame*)>("_ZNK6CvGame16getMaxPopulationEv")(&game);
            out->land=s.get<int(*)(const CvGame*)>("_ZNK6CvGame10getMaxLandEv")(&game);
            out->tech=s.get<int(*)(const CvGame*)>("_ZNK6CvGame10getMaxTechEv")(&game);
            out->wonders=s.get<int(*)(const CvGame*)>("_ZNK6CvGame13getMaxWondersEv")(&game);
            return;
        case X5_EVENTS:{
            s.get<void(*)(CvGame*)>("_ZN6CvGame10initEventsEv")(&game);
            int n=s.get<int(*)(CvGlobals*)>("_ZN9CvGlobals23getNumEventTriggerInfosEv")(s.gc);
            auto active=s.get<bool(*)(const CvGame*,EventTriggerTypes)>("_ZNK6CvGame13isEventActiveE17EventTriggerTypes");
            int count=0;
            for(int i=0;i<n;i++)if(active(&game,static_cast<EventTriggerTypes>(i)))++count;
            out->events=n;out->active_events=count;
            return;}
        case X5_FINALIZE:
            s.get<void(*)(CvGame*,bool)>("_ZN6CvGame19setFinalInitializedEb")(&game,true);
            [[fallthrough]];
        case X5_VERIFY_FINAL:
            out->finalized=s.get<bool(*)(const CvGame*)>("_ZNK6CvGame18isFinalInitializedEv")(&game);
            if (phase==X5_FINALIZE && !out->finalized && ScriptFinalizer<CvGame>::value)
                out->finalized=X5_FINAL_PENDING_EVENT;
            out->turn=s.get<int(*)(CvGame*)>("_ZN6CvGame11getGameTurnEv")(&game);
            return;
        default:throw std::runtime_error("unknown world finalization phase");}
    });
}
