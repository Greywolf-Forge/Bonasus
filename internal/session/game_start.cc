//go:build bts319 && linux && amd64 && cgo

#include "game_start.h"
#include "info_bridge.hpp"
#include "xml_reset.hpp"
#include "CvGameAI.h"
#include "CvInitCore.h"
#include "CvMap.h"
#include "CvRandom.h"
#include "../gamecore/environment.hpp"
#include <cstdio>
using x5info::symbol;

extern "C" int x5_game_init_v1(void *mod,void *base,x5_game_state *out,x5_failure *err){
    *out={};
    try{
        x5abi::SDKScope scope;
        auto *gc=symbol<CvGlobals*>(mod,base,"gGlobals");
        auto &core=symbol<CvInitCore&(*)(CvGlobals*)>(mod,base,"_ZN9CvGlobals11getInitCoreEv")(gc);
        auto &g=symbol<CvGameAI&(*)(CvGlobals*)>(mod,base,"_ZN9CvGlobals7getGameEv")(gc);
        auto &map=symbol<CvMap&(*)(CvGlobals*)>(mod,base,"_ZN9CvGlobals6getMapEv")(gc);
        using Read=int(*)(const CvGame*);
        auto alive=symbol<Read>(mod,base,"_ZNK6CvGame20countCivPlayersAliveEv");
        auto plots=symbol<int(*)(const CvMap*)>(mod,base,"_ZNK5CvMap8numPlotsEv");
        auto finalized=symbol<bool(*)(const CvGame*)>(mod,base,"_ZNK6CvGame18isFinalInitializedEv");
        if((core.getType()!=GAME_SP_NEW && core.getType()!=GAME_SP_SCENARIO) || alive(&g) || plots(&map) || finalized(&g))
            throw std::runtime_error("SDK Game.init requires a fresh single-player setup");
        int handicap=core.getActivePlayer()!=NO_PLAYER
            ? symbol<HandicapTypes(*)(const CvInitCore*,PlayerTypes)>(mod,base,"_ZNK10CvInitCore11getHandicapE11PlayerTypes")(&core,core.getActivePlayer())
            : symbol<int(*)(const CvGlobals*,const char*)>(mod,base,"_ZNK9CvGlobals12getDefineINTEPKc")(gc,"STANDARD_HANDICAP");
        int hc=symbol<int(*)(CvGlobals*)>(mod,base,"_ZN9CvGlobals19getNumHandicapInfosEv")(gc);
        if(handicap<0 || handicap>=hc) throw std::runtime_error("invalid active-player handicap");
        auto readHandicap=symbol<HandicapTypes(*)(const CvGame*)>(mod,base,"_ZNK6CvGame15getHandicapTypeEv");
        auto turn=symbol<int(*)(CvGame*)>(mod,base,"_ZN6CvGame11getGameTurnEv");
        auto start=symbol<Read>(mod,base,"_ZNK6CvGame12getStartTurnEv");
        auto year=symbol<Read>(mod,base,"_ZNK6CvGame12getStartYearEv");
        auto max=symbol<Read>(mod,base,"_ZNK6CvGame11getMaxTurnsEv");
        auto end=symbol<Read>(mod,base,"_ZNK6CvGame18getEstimateEndTurnEv");
        auto maprand=symbol<CvRandom&(*)(CvGame*)>(mod,base,"_ZN6CvGame10getMapRandEv");
        auto sync=symbol<CvRandom&(*)(CvGame*)>(mod,base,"_ZN6CvGame12getSorenRandEv");
        auto seed=symbol<uint32_t(*)(CvRandom*)>(mod,base,"_ZN8CvRandom7getSeedEv");


        auto &loaded=symbol<CvInitCore&(*)(CvGlobals*)>(mod,base,"_ZN9CvGlobals17getLoadedInitCoreEv")(gc);
        if(loaded.getType()==GAME_NONE)
            symbol<void(*)(CvInitCore*,GameType)>(mod,base,"_ZN10CvInitCore7setTypeE8GameType")(&loaded,core.getType());
        if(loaded.getType()!=core.getType())
            throw std::runtime_error("loaded InitCore does not match the new game type");
        x5xml::gameReset([&]{
            symbol<void(*)(CvGame*,HandicapTypes)>(mod,base,"_ZN6CvGame4initE13HandicapTypes")(&g,static_cast<HandicapTypes>(handicap));
        });
        out->handicap=readHandicap(&g);
        out->turn=turn(&g);out->start_turn=start(&g);out->year=year(&g);out->max_turns=max(&g);out->end_turn=end(&g);
        out->map_seed=seed(&maprand(&g));out->sync_seed=seed(&sync(&g));
        out->alive=alive(&g);out->plots=plots(&map);out->finalized=finalized(&g);


#ifdef X5_SDK_RANGE
        const int expected=NO_HANDICAP;
#else
        const int expected=handicap;
#endif
        if(out->handicap!=expected || out->alive || out->plots || out->finalized) {
            char detail[220];
            std::snprintf(detail,sizeof(detail),
                "unexpected CvGame::init state: handicap %d (expected %d), civilizations %d, plots %d, finalized %d",
                out->handicap,expected,out->alive,out->plots,out->finalized);
            throw std::runtime_error(detail);
        }
        return 1;
    }catch(const std::exception &e){std::snprintf(err->text,sizeof(err->text),"%s",e.what());}
     catch(...){std::snprintf(err->text,sizeof(err->text),"unknown SDK game initialization error");}
    return 0;
}
